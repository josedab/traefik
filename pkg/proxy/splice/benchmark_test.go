package splice

import (
	"io"
	"net"
	"sync"
	"testing"
)

// BenchmarkCopier benchmarks the splice copier vs standard io.Copy
func BenchmarkCopier(b *testing.B) {
	sizes := []struct {
		name string
		size int
	}{
		{"1KB", 1024},
		{"32KB", 32 * 1024},
		{"100KB", 100 * 1024},
		{"1MB", 1024 * 1024},
	}

	for _, size := range sizes {
		b.Run("Splice/"+size.name, func(b *testing.B) {
			benchmarkSpliceCopier(b, size.size)
		})

		b.Run("IOCopy/"+size.name, func(b *testing.B) {
			benchmarkIOCopy(b, size.size)
		})
	}
}

func benchmarkSpliceCopier(b *testing.B, size int) {
	data := make([]byte, size)
	for i := range data {
		data[i] = byte(i % 256)
	}

	b.ResetTimer()
	b.SetBytes(int64(size))

	for i := 0; i < b.N; i++ {
		client, server := createBenchConnPair(b)

		copier, err := NewCopier()
		if err != nil {
			b.Fatal(err)
		}

		var wg sync.WaitGroup
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, _ = server.Write(data)
			server.Close()
		}()

		_, _ = copier.Copy(client, server)
		client.Close()
		copier.Close()
		wg.Wait()
	}
}

func benchmarkIOCopy(b *testing.B, size int) {
	data := make([]byte, size)
	for i := range data {
		data[i] = byte(i % 256)
	}

	b.ResetTimer()
	b.SetBytes(int64(size))

	for i := 0; i < b.N; i++ {
		client, server := createBenchConnPair(b)

		var wg sync.WaitGroup
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, _ = server.Write(data)
			server.Close()
		}()

		_, _ = io.Copy(client, server)
		client.Close()
		wg.Wait()
	}
}

// BenchmarkPool benchmarks the splice copier pool
func BenchmarkPool(b *testing.B) {
	metrics := NewMetrics()
	pool := NewPool(metrics)

	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		copier := pool.Get()
		pool.Put(copier)
	}
}

// BenchmarkBidirectionalCopy benchmarks bidirectional copying (like TCP proxy)
func BenchmarkBidirectionalCopy(b *testing.B) {
	sizes := []struct {
		name string
		size int
	}{
		{"1KB", 1024},
		{"32KB", 32 * 1024},
		{"100KB", 100 * 1024},
	}

	for _, size := range sizes {
		b.Run("Splice/"+size.name, func(b *testing.B) {
			benchmarkBidirectionalSplice(b, size.size)
		})

		b.Run("IOCopy/"+size.name, func(b *testing.B) {
			benchmarkBidirectionalIOCopy(b, size.size)
		})
	}
}

func benchmarkBidirectionalSplice(b *testing.B, size int) {
	data := make([]byte, size)
	for i := range data {
		data[i] = byte(i % 256)
	}

	b.ResetTimer()
	b.SetBytes(int64(size * 2)) // Bidirectional

	for i := 0; i < b.N; i++ {
		client, server := createBenchConnPair(b)

		copier1, _ := NewCopier()
		copier2, _ := NewCopier()

		var wg sync.WaitGroup
		wg.Add(2)

		// Client to server
		go func() {
			defer wg.Done()
			_, _ = server.Write(data)
			server.(*net.TCPConn).CloseWrite()
		}()

		// Server to client
		go func() {
			defer wg.Done()
			_, _ = client.Write(data)
			client.(*net.TCPConn).CloseWrite()
		}()

		var copyWg sync.WaitGroup
		copyWg.Add(2)
		go func() {
			defer copyWg.Done()
			_, _ = copier1.Copy(client, server)
		}()
		go func() {
			defer copyWg.Done()
			_, _ = copier2.Copy(server, client)
		}()

		wg.Wait()
		copyWg.Wait()

		client.Close()
		server.Close()
		copier1.Close()
		copier2.Close()
	}
}

func benchmarkBidirectionalIOCopy(b *testing.B, size int) {
	data := make([]byte, size)
	for i := range data {
		data[i] = byte(i % 256)
	}

	b.ResetTimer()
	b.SetBytes(int64(size * 2)) // Bidirectional

	for i := 0; i < b.N; i++ {
		client, server := createBenchConnPair(b)

		var wg sync.WaitGroup
		wg.Add(2)

		// Client to server
		go func() {
			defer wg.Done()
			_, _ = server.Write(data)
			server.(*net.TCPConn).CloseWrite()
		}()

		// Server to client
		go func() {
			defer wg.Done()
			_, _ = client.Write(data)
			client.(*net.TCPConn).CloseWrite()
		}()

		var copyWg sync.WaitGroup
		copyWg.Add(2)
		go func() {
			defer copyWg.Done()
			_, _ = io.Copy(client, server)
		}()
		go func() {
			defer copyWg.Done()
			_, _ = io.Copy(server, client)
		}()

		wg.Wait()
		copyWg.Wait()

		client.Close()
		server.Close()
	}
}

func createBenchConnPair(b *testing.B) (net.Conn, net.Conn) {
	b.Helper()

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		b.Fatal(err)
	}
	defer listener.Close()

	var serverConn net.Conn
	done := make(chan struct{})
	go func() {
		serverConn, _ = listener.Accept()
		close(done)
	}()

	clientConn, err := net.Dial("tcp", listener.Addr().String())
	if err != nil {
		b.Fatal(err)
	}

	<-done
	return clientConn, serverConn
}
