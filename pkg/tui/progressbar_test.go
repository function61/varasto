package tui

import (
	"testing"

	"github.com/function61/gokit/testing/assert"
)

func TestProgressBar(t *testing.T) {
	assert.Equal(t, ProgressBar(0, 20, ProgressBarDefaultTheme()), "░░░░░░░░░░░░░░░░░░░░")
	assert.Equal(t, ProgressBar(50, 20, ProgressBarDefaultTheme()), "██████████░░░░░░░░░░")
	assert.Equal(t, ProgressBar(100, 20, ProgressBarDefaultTheme()), "████████████████████")
}

func TestProgressBarThemes(t *testing.T) {
	assert.Equal(t, ProgressBar(13, 20, ProgressBarDefaultTheme()), "██░░░░░░░░░░░░░░░░░░")
	assert.Equal(t, ProgressBar(13, 20, ProgressBarCirclesTheme()), "⬤⬤○○○○○○○○○○○○○○○○○○")
}
