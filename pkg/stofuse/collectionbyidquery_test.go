package stofuse

import (
	"testing"

	"github.com/function61/gokit/testing/assert"
)

func TestEncodeAndParseDirRef(t *testing.T) {
	combined := encodeDirRef("r-iZ5J_lXUI", "Dankest memes")

	assert.Equal(t, combined, "Dankest memes - r-iZ5J_lXUI")

	assert.Equal(t, parseDirRef(combined), "r-iZ5J_lXUI")

	assert.Equal(t, parseDirRef("r-iZ5J_lXUI"), "r-iZ5J_lXUI")
}
