package editor

import (
	"testing"

	"kakuzo/internal/term"
)

func helpTestEditor(t *testing.T) (*Editor, term.Size) {
	t.Helper()
	e := NewBuffer("hi")
	size := term.Size{Cols: 80, Rows: 8} // 6 content rows
	e.SetSize(size)
	e.HandleKey(term.Key{Type: term.KeyF1})
	if e.Mode() != ModeHelp {
		t.Fatalf("mode = %v, want HELP", e.Mode())
	}
	return e, size
}

func helpViewTop(t *testing.T, e *Editor, size term.Size) int {
	t.Helper()
	v := e.View(size)
	if len(v.Lines) == 0 {
		t.Fatal("help view has no lines")
	}
	if v.TopLine >= len(helpLines) || v.Lines[0] != helpLines[v.TopLine] {
		t.Fatalf("view lines do not start at TopLine %d: first line %q", v.TopLine, v.Lines[0])
	}
	return v.TopLine
}

func TestHelpScroll(t *testing.T) {
	e, size := helpTestEditor(t)
	if top := helpViewTop(t, e, size); top != 0 {
		t.Fatalf("initial help top = %d, want 0", top)
	}

	// Line scrolling with j/k and arrows; scrolling must not leave help mode.
	press(e, 'j')
	if top := helpViewTop(t, e, size); top != 1 {
		t.Fatalf("after j top = %d, want 1", top)
	}
	e.HandleKey(term.Key{Type: term.KeyDown})
	if top := helpViewTop(t, e, size); top != 2 {
		t.Fatalf("after Down top = %d, want 2", top)
	}
	e.HandleKey(term.Key{Type: term.KeyUp})
	if top := helpViewTop(t, e, size); top != 1 {
		t.Fatalf("after Up top = %d, want 1", top)
	}
	press(e, 'k')
	if top := helpViewTop(t, e, size); top != 0 {
		t.Fatalf("after k top = %d, want 0", top)
	}
	if e.Mode() != ModeHelp {
		t.Fatalf("scrolling left help mode: %v", e.Mode())
	}

	// Page scrolling with PgUp/PgDn, Space and Ctrl-d/u.
	page := size.Rows - 2
	e.HandleKey(term.Key{Type: term.KeyPgDn})
	if top := helpViewTop(t, e, size); top != page {
		t.Fatalf("after PgDn top = %d, want %d", top, page)
	}
	press(e, ' ')
	if top := helpViewTop(t, e, size); top != 2*page {
		t.Fatalf("after Space top = %d, want %d", top, 2*page)
	}
	e.HandleKey(term.Key{Type: term.KeyPgUp})
	if top := helpViewTop(t, e, size); top != page {
		t.Fatalf("after PgUp top = %d, want %d", top, page)
	}
	e.HandleKey(term.Key{Type: term.KeyRune, Rune: 'd', Mod: term.ModCtrl})
	if top := helpViewTop(t, e, size); top != 2*page {
		t.Fatalf("after Ctrl-d top = %d, want %d", top, 2*page)
	}
	e.HandleKey(term.Key{Type: term.KeyRune, Rune: 'u', Mod: term.ModCtrl})
	if top := helpViewTop(t, e, size); top != page {
		t.Fatalf("after Ctrl-u top = %d, want %d", top, page)
	}

	// Vim-style and Home/End jumps, clamped to the last full page.
	maxTop := len(helpLines) - page
	press(e, 'G')
	if top := helpViewTop(t, e, size); top != maxTop {
		t.Fatalf("after G top = %d, want %d", top, maxTop)
	}
	typeKeys(e, "gg")
	if top := helpViewTop(t, e, size); top != 0 {
		t.Fatalf("after gg top = %d, want 0", top)
	}
	e.HandleKey(term.Key{Type: term.KeyEnd})
	if top := helpViewTop(t, e, size); top != maxTop {
		t.Fatalf("after End top = %d, want %d", top, maxTop)
	}
	e.HandleKey(term.Key{Type: term.KeyHome})
	if top := helpViewTop(t, e, size); top != 0 {
		t.Fatalf("after Home top = %d, want 0", top)
	}

	// Clamp at both ends and still allow closing from a scrolled position.
	for i := 0; i < 3; i++ {
		press(e, 'k')
	}
	if top := helpViewTop(t, e, size); top != 0 {
		t.Fatalf("after extra k top = %d, want 0", top)
	}
	for i := 0; i < len(helpLines)+5; i++ {
		press(e, 'j')
	}
	if top := helpViewTop(t, e, size); top != maxTop {
		t.Fatalf("after extra j top = %d, want %d", top, maxTop)
	}
	enter(e)
	if e.Mode() != ModeNormal {
		t.Fatalf("mode after Enter in help = %v, want NORMAL", e.Mode())
	}
}

func TestHelpReopenStartsAtTop(t *testing.T) {
	e, size := helpTestEditor(t)
	typeKeys(e, "jjj")
	if top := helpViewTop(t, e, size); top != 3 {
		t.Fatalf("scrolled top = %d, want 3", top)
	}
	esc(e)
	e.HandleKey(term.Key{Type: term.KeyF1})
	if top := helpViewTop(t, e, size); top != 0 {
		t.Fatalf("F1 reopen top = %d, want 0", top)
	}
	typeKeys(e, "jj")
	esc(e)
	typeKeys(e, ":help")
	enter(e)
	if e.Mode() != ModeHelp {
		t.Fatalf("mode after :help = %v, want HELP", e.Mode())
	}
	if top := helpViewTop(t, e, size); top != 0 {
		t.Fatalf(":help reopen top = %d, want 0", top)
	}
}
