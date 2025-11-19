//go:build !linux

package splice

import (
	"io"
	"net"
)

// spliceCopier provides a fallback implementation using io.Copy for non-Linux platforms.
type spliceCopier struct{}

// NewCopier creates a new Copier that falls back to io.Copy on non-Linux platforms.
func NewCopier() (Copier, error) {
	return &spliceCopier{}, nil
}

// Copy transfers data from src to dst using standard io.Copy.
func (s *spliceCopier) Copy(dst, src net.Conn) (int64, error) {
	return io.Copy(dst, src)
}

// Close is a no-op for the fallback copier.
func (s *spliceCopier) Close() error {
	return nil
}

// isSpliceSupported returns false on non-Linux platforms.
func isSpliceSupported() bool {
	return false
}

// canSpliceConn always returns false on non-Linux platforms.
func canSpliceConn(conn net.Conn) bool {
	return false
}
