package stoserver

import (
	"testing"

	"github.com/function61/gokit/testing/assert"
	"github.com/function61/varasto/pkg/themoviedbapi"
)

func TestEncodeTmdbRef(t *testing.T) {
	assert.Equal(t, encodeTmdbRef(themoviedbapi.MediaTypeMovie, "tt7207398"), "tmdb:movie:tt7207398")
	assert.Equal(t, encodeTmdbRef(themoviedbapi.MediaTypeTv, "tt0904208"), "tmdb:tv:tt0904208")
}

func TestDecodeInvalidTmdbRef(t *testing.T) {
	typ, _, err := decodeTmdbRef("foo")
	assert.Ok(t, err)
	assert.Equal(t, typ, "")

	_, _, err = decodeTmdbRef("tmdb:invalidtype:123")
	assert.Equal(t, err.Error(), "unsupported tmdb type: 123")
}

func TestDecodeTmdbMovieRef(t *testing.T) {
	typ, id, err := decodeTmdbRef(encodeTmdbRef(themoviedbapi.MediaTypeMovie, "tt7207398"))
	assert.Ok(t, err)
	assert.Equal(t, typ, themoviedbapi.MediaTypeMovie)
	assert.Equal(t, id, "tt7207398")
}

func TestDecodeTmdbTvRef(t *testing.T) {
	typ, id, err := decodeTmdbRef(encodeTmdbRef(themoviedbapi.MediaTypeTv, "tt0904208"))
	assert.Ok(t, err)
	assert.Equal(t, typ, themoviedbapi.MediaTypeTv)
	assert.Equal(t, id, "tt0904208")
}
