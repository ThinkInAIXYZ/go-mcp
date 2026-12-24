package transport

import (
	"context"
	"io"
	"os"
	"testing"
)

// maxStdinReads ends the input, so that a server that keeps reading after an error fails the test instead of hanging it.
const maxStdinReads = 100

type countingStdin struct {
	*os.File
	reads int
}

func (c *countingStdin) Read(p []byte) (int, error) {
	c.reads++
	if c.reads > maxStdinReads {
		return 0, io.EOF
	}
	return c.File.Read(p)
}

// A null device opened for writing only cannot be read. nohup hands such a file to a server started from a terminal.
func TestStdioServerTransport_StopsOnReadError(t *testing.T) {
	unreadable, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
	if err != nil {
		t.Fatalf("open %s: %v", os.DevNull, err)
	}
	defer unreadable.Close()

	stdin := &countingStdin{File: unreadable}
	received := 0

	server := NewStdioServerTransport().(*stdioServerTransport)
	server.reader = stdin
	server.SetSessionManager(newMockSessionManager())
	server.SetReceiver(ServerReceiverF(func(context.Context, string, []byte) (<-chan []byte, error) {
		received++
		return nil, nil
	}))

	if err = server.Run(); err != nil {
		t.Fatalf("Run() error = %v", err)
	}

	if stdin.reads != 1 {
		t.Errorf("stdin was read %d times after a read error, want 1", stdin.reads)
	}
	if received != 0 {
		t.Errorf("the receiver got %d messages from an unreadable stdin, want 0", received)
	}
}
