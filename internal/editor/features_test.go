package editor

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"kakuzo/internal/config"
	"kakuzo/internal/term"
)

func TestOpenCommand(t *testing.T) {
	dir := t.TempDir()
	first := filepath.Join(dir, "first.txt")
	second := filepath.Join(dir, "second.txt")
	if err := os.WriteFile(first, []byte("first\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(second, []byte("second\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	e, err := New(first)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	typeKeys(e, "iX")
	esc(e)
	if !e.Buffer().Dirty() {
		t.Fatal("expected dirty buffer")
	}
	// Dirty check protects unsaved changes.
	typeKeys(e, ":o "+second)
	enter(e)
	if e.Buffer().Path() != first || e.Buffer().String() != "Xfirst\n" {
		t.Fatalf("dirty buffer was replaced: %q (%q)", e.Buffer().String(), e.Buffer().Path())
	}
	// :o! discards changes and loads the new file.
	typeKeys(e, ":o! "+second)
	enter(e)
	if e.Buffer().Path() != second || e.Buffer().String() != "second\n" || e.Buffer().Dirty() {
		t.Fatalf("open failed: %q (%q), dirty=%v", e.Buffer().String(), e.Buffer().Path(), e.Buffer().Dirty())
	}
	if e.Mode() != ModeNormal || e.Selections().Len() != 1 || !e.Selections().Main().Empty() {
		t.Fatalf("state not reset: mode=%v, sels=%v", e.Mode(), e.Selections())
	}
	// Long form :open, plus opening a not-yet-existing path.
	typeKeys(e, ":open "+first)
	enter(e)
	if e.Buffer().String() != "first\n" {
		t.Fatalf(":open = %q", e.Buffer().String())
	}
	missing := filepath.Join(dir, "new.txt")
	typeKeys(e, ":o "+missing)
	enter(e)
	if e.Buffer().Path() != missing || e.Buffer().String() != "" || e.Buffer().Dirty() {
		t.Fatalf("new file = %q (%q), dirty=%v", e.Buffer().String(), e.Buffer().Path(), e.Buffer().Dirty())
	}
	// Usage error when no path is given.
	typeKeys(e, ":o")
	enter(e)
	if got := e.View(term.Size{Cols: 40, Rows: 10}).Message; got != "usage: :o <path>" {
		t.Fatalf("message = %q", got)
	}
}

func TestVisualMode(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	e := NewBuffer("hello world")
	press(e, 'v')
	if e.Mode() != ModeVisual {
		t.Fatalf("mode = %v, want VISUAL", e.Mode())
	}
	typeKeys(e, "lll")
	if got := e.Buffer().Slice(e.Selections().Main().Start(), e.Selections().Main().End()); got != "hel" {
		t.Fatalf("visual selection = %q", got)
	}
	press(e, 'd')
	if e.Buffer().String() != "lo world" {
		t.Fatalf("after delete in visual = %q", e.Buffer().String())
	}
	// Editing commands return to normal mode immediately.
	if e.Mode() != ModeNormal {
		t.Fatalf("mode after d = %v, want NORMAL", e.Mode())
	}
	// v toggles visual mode on/off while keeping the selection.
	press(e, 'v')
	if e.Mode() != ModeVisual {
		t.Fatalf("mode after v = %v, want VISUAL", e.Mode())
	}
	press(e, 'v')
	if e.Mode() != ModeNormal {
		t.Fatalf("mode after second v = %v, want NORMAL", e.Mode())
	}
	// Esc from visual collapses the selection and returns to normal.
	press(e, 'v')
	typeKeys(e, "ll")
	if e.Selections().Main().Empty() {
		t.Fatal("expected non-empty selection")
	}
	esc(e)
	if e.Mode() != ModeNormal || !e.Selections().Main().Empty() {
		t.Fatalf("after Esc: mode=%v, selection empty=%v", e.Mode(), e.Selections().Main().Empty())
	}
}

func TestTextObjectsStillWorkViaVisual(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	e := NewBuffer("say (hello) now")
	typeKeys(e, "llll")
	typeKeys(e, "vi(")
	if got := e.Buffer().Slice(e.Selections().Main().Start(), e.Selections().Main().End()); got != "hello" {
		t.Fatalf("vi( = %q", got)
	}
	if e.Mode() != ModeVisual {
		t.Fatalf("mode after vi( = %v, want VISUAL", e.Mode())
	}
	press(e, 'y')
	typeKeys(e, "Glo")
	press(e, 'p')
	if !strings.Contains(e.Buffer().String(), "hello") {
		t.Fatalf("buffer after paste = %q", e.Buffer().String())
	}
}

func TestVisualModeBindings(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg := config.Config{Keys: map[string]map[string]string{
		"visual": {"d": "normal"},
	}}
	e := NewWithConfig("abc", cfg)
	press(e, 'v')
	typeKeys(e, "l")
	if e.Mode() != ModeVisual {
		t.Fatalf("mode = %v", e.Mode())
	}
	press(e, 'd')
	if e.Mode() != ModeNormal || e.Buffer().String() != "abc" {
		t.Fatalf("custom visual binding: mode=%v, buf=%q", e.Mode(), e.Buffer().String())
	}
}
