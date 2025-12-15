package stotypes

import (
	"testing"

	"github.com/function61/gokit/testing/assert"
)

func TestEqual(t *testing.T) {
	a, _ := BlobRefFromHex("aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa")
	b, _ := BlobRefFromHex("bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb")

	assert.Equal(t, a.Equal(*a), true)
	assert.Equal(t, a.Equal(*b), false)
}
