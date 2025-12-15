package stoutils

import (
	"testing"

	"github.com/function61/gokit/testing/assert"
)

func TestParseDomainSocketPath(t *testing.T) {
	assert.Equal(t, parseDomainSocketPath("unix:///var/run/docker.sock"), "/var/run/docker.sock")
	assert.Equal(t, parseDomainSocketPath("unix:/var/run/docker.sock"), "")
	assert.Equal(t, parseDomainSocketPath(":80"), "")
}
