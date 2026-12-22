package editor

import (
	"testing"

	"kakuzo/internal/config"
	"kakuzo/internal/term"
)

func TestHighlightConfigWiring(t *testing.T) {
	size := term.Size{Cols: 40, Rows: 10}
	if got := NewWithConfig("x", config.Default()).View(size).NoHighlight; got {
		t.Fatal("default config should enable syntax highlighting")
	}
	cfg := config.Default()
	cfg.Highlight = false
	if got := NewWithConfig("x", cfg).View(size).NoHighlight; !got {
		t.Fatal("highlight = false should disable syntax highlighting")
	}
}
