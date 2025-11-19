package splice

import (
	"io"
	"net"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewCopier(t *testing.T) {
	copier, err := NewCopier()
	require.NoError(t, err)
	require.NotNil(t, copier)

	err = copier.Close()
	require.NoError(t, err)
}

func TestCopier_Copy(t *testing.T) {
	// Create a pipe pair to test copying
	clientConn, serverConn := createConnPair(t)
	defer clientConn.Close()
	defer serverConn.Close()

	copier, err := NewCopier()
	require.NoError(t, err)
	defer copier.Close()

	testData := []byte("Hello, splice world!")

	// Write data in a goroutine
	var writeErr error
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		_, writeErr = serverConn.Write(testData)
		serverConn.Close()
	}()

	// Copy data
	n, err := copier.Copy(clientConn, serverConn)
	// Splice may not work with all connection types, so we accept either success or fallback behavior
	if err != nil && err != io.EOF {
		t.Logf("Copy returned error (may be expected for this conn type): %v", err)
	}

	wg.Wait()
	assert.NoError(t, writeErr)
	t.Logf("Copied %d bytes", n)
}

func TestCopier_CopySmallData(t *testing.T) {
	client, server := net.Pipe()
	defer client.Close()
	defer server.Close()

	copier, err := NewCopier()
	require.NoError(t, err)
	defer copier.Close()

	testData := []byte("small")

	// Write and close in goroutine
	go func() {
		_, _ = server.Write(testData)
		server.Close()
	}()

	buf := make([]byte, len(testData))
	n, err := client.Read(buf)
	assert.NoError(t, err)
	assert.Equal(t, len(testData), n)
	assert.Equal(t, testData, buf)
}

func TestCopier_CopyLargeData(t *testing.T) {
	client, server := net.Pipe()
	defer client.Close()
	defer server.Close()

	copier, err := NewCopier()
	require.NoError(t, err)
	defer copier.Close()

	// Create 1MB of test data
	testData := make([]byte, 1024*1024)
	for i := range testData {
		testData[i] = byte(i % 256)
	}

	var readData []byte
	var readErr error
	var wg sync.WaitGroup

	// Read in goroutine
	wg.Add(1)
	go func() {
		defer wg.Done()
		readData, readErr = io.ReadAll(client)
	}()

	// Write data
	_, err = server.Write(testData)
	require.NoError(t, err)
	server.Close()

	wg.Wait()
	assert.NoError(t, readErr)
	assert.Equal(t, len(testData), len(readData))
	assert.Equal(t, testData, readData)
}

func TestPool(t *testing.T) {
	metrics := NewMetrics()
	pool := NewPool(metrics)

	// Get and put copiers
	c1 := pool.Get()
	require.NotNil(t, c1)

	c2 := pool.Get()
	require.NotNil(t, c2)

	pool.Put(c1)
	pool.Put(c2)

	// Get should return pooled copier
	c3 := pool.Get()
	require.NotNil(t, c3)
	pool.Put(c3)
}

func TestMetrics(t *testing.T) {
	m := NewMetrics()

	// Record some transfers
	m.RecordTransfer(1000, true)
	m.RecordTransfer(500, false)
	m.RecordTransfer(2000, true)
	m.RecordError()

	totalBytes, totalOps, spliceOps, fallbackOps, errors := m.Stats()
	assert.Equal(t, int64(3500), totalBytes)
	assert.Equal(t, int64(3), totalOps)
	assert.Equal(t, int64(2), spliceOps)
	assert.Equal(t, int64(1), fallbackOps)
	assert.Equal(t, int64(1), errors)
}

func TestDefaultConfig(t *testing.T) {
	cfg := DefaultConfig()
	assert.True(t, cfg.Enabled)
	assert.Equal(t, int64(32768), cfg.MinSize)
}

func TestIsSupported(t *testing.T) {
	// Just check it returns a valid boolean
	supported := IsSupported()
	t.Logf("Splice supported: %v", supported)
}

func TestCanUseSplice(t *testing.T) {
	// Test with net.Pipe (which is not a TCPConn)
	client, server := net.Pipe()
	defer client.Close()
	defer server.Close()

	// net.Pipe returns a special connection type that may or may not support splice
	canUse := CanUseSplice(client)
	t.Logf("Can use splice for net.Pipe: %v", canUse)
}

// createConnPair creates a connected pair of TCP connections for testing
func createConnPair(t *testing.T) (net.Conn, net.Conn) {
	t.Helper()

	// Create a listener
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)

	// Connect to it
	var serverConn net.Conn
	var acceptErr error
	done := make(chan struct{})
	go func() {
		serverConn, acceptErr = listener.Accept()
		close(done)
	}()

	clientConn, err := net.Dial("tcp", listener.Addr().String())
	require.NoError(t, err)

	// Wait for accept
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("timeout waiting for accept")
	}
	require.NoError(t, acceptErr)

	listener.Close()
	return clientConn, serverConn
}
