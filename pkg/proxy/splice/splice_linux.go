//go:build linux

package splice

import (
	"io"
	"net"
	"syscall"

	"golang.org/x/sys/unix"
)

const (
	// maxSpliceSize is the maximum size for a single splice operation.
	// 64KB is a good balance between throughput and latency.
	maxSpliceSize = 65536

	// pipeSize is the size to set for the pipe buffer.
	// Larger pipes can improve throughput but use more memory.
	pipeSize = 65536
)

// spliceCopier implements Copier using the Linux splice() system call.
type spliceCopier struct {
	pipeR, pipeW int // Pipe file descriptors
}

// NewCopier creates a new splice-based Copier for Linux.
func NewCopier() (Copier, error) {
	var pipeFDs [2]int
	err := unix.Pipe2(pipeFDs[:], unix.O_NONBLOCK|unix.O_CLOEXEC)
	if err != nil {
		return nil, err
	}

	// Try to increase pipe size for better throughput
	// Errors are ignored since the default pipe size still works
	_, _, _ = unix.Syscall(unix.SYS_FCNTL, uintptr(pipeFDs[0]), unix.F_SETPIPE_SZ, uintptr(pipeSize))

	return &spliceCopier{
		pipeR: pipeFDs[0],
		pipeW: pipeFDs[1],
	}, nil
}

// Copy transfers data from src to dst using splice for zero-copy transfer.
func (s *spliceCopier) Copy(dst, src net.Conn) (int64, error) {
	srcFD, err := getFD(src)
	if err != nil {
		// Fall back to standard copy if we can't get the FD
		return io.Copy(dst, src)
	}

	dstFD, err := getFD(dst)
	if err != nil {
		// Fall back to standard copy if we can't get the FD
		return io.Copy(dst, src)
	}

	var total int64
	for {
		// Splice from source to pipe
		n, err := unix.Splice(srcFD, nil, s.pipeW, nil, maxSpliceSize,
			unix.SPLICE_F_MOVE|unix.SPLICE_F_MORE)
		if err != nil {
			if err == unix.EAGAIN {
				// Would block, wait for data
				if waitErr := waitForRead(src); waitErr != nil {
					return total, waitErr
				}
				continue
			}
			if err == unix.EINVAL {
				// Splice not supported for this fd type, fall back
				return s.fallbackCopy(dst, src, total)
			}
			if total > 0 && (err == unix.ECONNRESET || err == unix.EPIPE) {
				// Connection closed, return what we transferred
				return total, nil
			}
			return total, err
		}
		if n == 0 {
			// EOF
			return total, nil
		}

		// Splice from pipe to destination
		written := int64(0)
		for written < n {
			m, err := unix.Splice(s.pipeR, nil, dstFD, nil, int(n-written),
				unix.SPLICE_F_MOVE|unix.SPLICE_F_MORE)
			if err != nil {
				if err == unix.EAGAIN {
					// Would block, wait for write readiness
					if waitErr := waitForWrite(dst); waitErr != nil {
						return total, waitErr
					}
					continue
				}
				if err == unix.EINVAL {
					// Drain pipe and fall back
					s.drainPipe(int(n - written))
					return s.fallbackCopy(dst, src, total)
				}
				return total, err
			}
			written += m
		}

		total += n
	}
}

// Close releases the pipe file descriptors.
func (s *spliceCopier) Close() error {
	var err error
	if closeErr := unix.Close(s.pipeR); closeErr != nil && err == nil {
		err = closeErr
	}
	if closeErr := unix.Close(s.pipeW); closeErr != nil && err == nil {
		err = closeErr
	}
	return err
}

// fallbackCopy continues the transfer using standard io.Copy.
func (s *spliceCopier) fallbackCopy(dst, src net.Conn, alreadyTransferred int64) (int64, error) {
	n, err := io.Copy(dst, src)
	return alreadyTransferred + n, err
}

// drainPipe discards data from the pipe.
func (s *spliceCopier) drainPipe(size int) {
	buf := make([]byte, size)
	_, _ = unix.Read(s.pipeR, buf)
}

// getFD extracts the file descriptor from a net.Conn.
func getFD(conn net.Conn) (int, error) {
	// Unwrap if wrapped
	for {
		if unwrapper, ok := conn.(interface{ NetConn() net.Conn }); ok {
			conn = unwrapper.NetConn()
		} else {
			break
		}
	}

	// Get the syscall.Conn interface
	sc, ok := conn.(syscall.Conn)
	if !ok {
		return -1, unix.EINVAL
	}

	// Get the raw connection
	rawConn, err := sc.SyscallConn()
	if err != nil {
		return -1, err
	}

	var fd int
	var fdErr error
	err = rawConn.Control(func(fdPtr uintptr) {
		fd = int(fdPtr)
	})
	if err != nil {
		return -1, err
	}
	if fdErr != nil {
		return -1, fdErr
	}

	return fd, nil
}

// waitForRead waits for the connection to be readable.
func waitForRead(conn net.Conn) error {
	fd, err := getFD(conn)
	if err != nil {
		return err
	}

	var fds unix.FdSet
	fds.Set(fd)

	// Use select with a timeout to avoid blocking forever
	tv := unix.Timeval{Sec: 30, Usec: 0}
	_, err = unix.Select(fd+1, &fds, nil, nil, &tv)
	return err
}

// waitForWrite waits for the connection to be writable.
func waitForWrite(conn net.Conn) error {
	fd, err := getFD(conn)
	if err != nil {
		return err
	}

	var fds unix.FdSet
	fds.Set(fd)

	// Use select with a timeout to avoid blocking forever
	tv := unix.Timeval{Sec: 30, Usec: 0}
	_, err = unix.Select(fd+1, nil, &fds, nil, &tv)
	return err
}

// isSpliceSupported returns true on Linux.
func isSpliceSupported() bool {
	return true
}

// canSpliceConn checks if the connection supports splice.
func canSpliceConn(conn net.Conn) bool {
	// Unwrap if wrapped
	for {
		if unwrapper, ok := conn.(interface{ NetConn() net.Conn }); ok {
			conn = unwrapper.NetConn()
		} else {
			break
		}
	}

	// Must be a TCP connection
	switch conn.(type) {
	case *net.TCPConn:
		return true
	case *net.UnixConn:
		return true
	default:
		return false
	}
}
