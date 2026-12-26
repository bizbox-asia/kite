package cdp

import (
	"bufio"
	"bytes"
	"testing"
)

type memPipe struct {
	r *bytes.Reader
}

func (m *memPipe) Read(p []byte) (int, error)  { return m.r.Read(p) }
func (m *memPipe) Write(p []byte) (int, error) { return len(p), nil }
func (m *memPipe) Close() error                { return nil }

func TestConnDecodeErrorsAndPipeLimit(t *testing.T) {
	// 1. DecodeErrors counts invalid JSON frames in readLoop
	c := NewPipe(&memPipe{r: bytes.NewReader([]byte("{bad-json\x00"))})
	<-c.Done()
	if got := c.DecodeErrors(); got != 1 {
		t.Fatalf("DecodeErrors() = %d, want 1", got)
	}

	// 2. pipeTransport rejects frames exceeding maxBytes
	pt := &pipeTransport{
		r:        bufio.NewReader(bytes.NewReader([]byte("1234567890\x00"))),
		rw:       &memPipe{r: bytes.NewReader(nil)},
		maxBytes: 5,
	}
	if _, err := pt.Read(); err == nil {
		t.Fatal("expected oversized pipe frame error, got nil")
	}
}
