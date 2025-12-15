package stodiskaccess

import (
	"io"
	"strings"
	"testing"

	"github.com/function61/gokit/testing/assert"
)

func TestWriteCounter(t *testing.T) {
	counter := &writeCounter{}

	msg, err := io.ReadAll(counter.Tee(strings.NewReader("The quick brown fox jumps over the lazy dog")))
	assert.Ok(t, err)

	assert.Equal(t, string(msg), "The quick brown fox jumps over the lazy dog")
	assert.Equal(t, counter.BytesWritten(), 43)
}
