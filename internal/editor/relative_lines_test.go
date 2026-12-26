package editor

import (
	"testing"

	"kz/internal/config"
	"kz/internal/term"
)

func TestRelativeLinesConfigWiring(t *testing.T) {
	size := term.Size{Cols: 40, Rows: 10}
	if got := NewWithConfig("x", config.Default()).View(size).RelativeLines; got {
		t.Fatal("default config should use absolute line numbers")
	}
	cfg := config.Default()
	cfg.RelativeLines = true
	if got := NewWithConfig("x", cfg).View(size).RelativeLines; !got {
		t.Fatal("relative_lines = true should reach the renderer")
	}
}
