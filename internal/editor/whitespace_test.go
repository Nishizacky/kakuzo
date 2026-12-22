package editor

import (
	"encoding/json"
	"testing"

	"kakuzo/internal/config"
	"kakuzo/internal/term"
	"kakuzo/internal/ui"
)

func TestWhitespaceConfigWiring(t *testing.T) {
	cfg := config.Default()
	cfg.Whitespace = config.WhitespaceConfig{Tab: "→", Space: "·", EOL: "↵", Trailing: true}
	e := NewWithConfig("a\tb", cfg)
	want := ui.Whitespace{Tab: "→", Space: "·", EOL: "↵", Trailing: true}
	if got := e.View(term.Size{Cols: 40, Rows: 10}).Whitespace; got != want {
		t.Fatalf("view whitespace = %#v, want %#v", got, want)
	}

	// Default config leaves whitespace rendering untouched.
	d := NewWithConfig("a\tb", config.Default())
	if got := d.View(term.Size{Cols: 40, Rows: 10}).Whitespace; got != (ui.Whitespace{}) {
		t.Fatalf("default view whitespace = %#v, want zero value", got)
	}
}

func TestWhitespaceConfigFromJSON(t *testing.T) {
	var cfg config.Config
	if err := json.Unmarshal([]byte(`{"whitespace":{"tab":"→","eol":"↵","trailing":true}}`), &cfg); err != nil {
		t.Fatal(err)
	}
	want := config.WhitespaceConfig{Tab: "→", EOL: "↵", Trailing: true}
	if cfg.Whitespace != want {
		t.Fatalf("whitespace = %#v, want %#v", cfg.Whitespace, want)
	}
}
