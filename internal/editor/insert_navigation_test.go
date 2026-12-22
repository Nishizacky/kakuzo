package editor

import (
	"testing"

	"kakuzo/internal/lsp"
	"kakuzo/internal/term"
)

func key(e *Editor, k term.Key) { e.HandleKey(k) }

func TestInsertArrowKeysMoveCaret(t *testing.T) {
	e := NewBuffer("hello\nworld")
	press(e, 'i')
	key(e, term.Key{Type: term.KeyRight})
	key(e, term.Key{Type: term.KeyRight})
	press(e, 'X')
	key(e, term.Key{Type: term.KeyDown})
	press(e, 'Y')
	key(e, term.Key{Type: term.KeyLeft})
	press(e, 'Z')
	if got := e.Buffer().String(); got != "heXllo\nworZYld" {
		t.Fatalf("buffer = %q, want %q", got, "heXllo\nworZYld")
	}
	if e.Mode() != ModeInsert {
		t.Fatalf("mode = %v, want INSERT", e.Mode())
	}
	s := e.Selections().Main()
	if !s.Empty() {
		t.Fatalf("caret is not collapsed: %#v", s)
	}
	esc(e)
}

func TestInsertHomeEndAndNanoCtrlAE(t *testing.T) {
	e := NewBuffer("hello world")
	press(e, 'i')
	key(e, term.Key{Type: term.KeyEnd})
	press(e, '!')
	key(e, term.Key{Type: term.KeyHome})
	press(e, 'X')
	key(e, term.Key{Type: term.KeyRune, Rune: 'e', Mod: term.ModCtrl})
	press(e, 'Y')
	key(e, term.Key{Type: term.KeyRune, Rune: 'a', Mod: term.ModCtrl})
	press(e, 'Z')
	if got := e.Buffer().String(); got != "ZXhello world!Y" {
		t.Fatalf("buffer = %q, want %q", got, "ZXhello world!Y")
	}
	esc(e)
}

func TestInsertPageKeysMoveByScreen(t *testing.T) {
	buf := ""
	for i := 0; i < 30; i++ {
		if i > 0 {
			buf += "\n"
		}
		buf += "line"
	}
	e := NewBuffer(buf)
	e.SetSize(term.Size{Cols: 80, Rows: 12}) // 10 visible lines
	press(e, 'i')
	key(e, term.Key{Type: term.KeyPgDn})
	key(e, term.Key{Type: term.KeyPgDn})
	line, _ := e.Buffer().LineCol(e.Selections().Main().Head)
	if line != 20 {
		t.Fatalf("after two PgDn: line = %d, want 20", line)
	}
	key(e, term.Key{Type: term.KeyPgUp})
	line, _ = e.Buffer().LineCol(e.Selections().Main().Head)
	if line != 10 {
		t.Fatalf("after PgUp: line = %d, want 10", line)
	}
	if e.Mode() != ModeInsert {
		t.Fatalf("mode = %v, want INSERT", e.Mode())
	}
	esc(e)
}

func TestInsertModifiedArrowsMoveByWordAndFile(t *testing.T) {
	e := NewBuffer("one two three")
	press(e, 'i')
	key(e, term.Key{Type: term.KeyRight, Mod: term.ModCtrl})
	if s := e.Selections().Main(); s.Head != 4 {
		t.Fatalf("after Ctrl-Right: head = %d, want 4", s.Head)
	}
	key(e, term.Key{Type: term.KeyLeft, Mod: term.ModAlt})
	if s := e.Selections().Main(); s.Head != 0 {
		t.Fatalf("after Alt-Left: head = %d, want 0", s.Head)
	}
	key(e, term.Key{Type: term.KeyEnd, Mod: term.ModCtrl})
	if s := e.Selections().Main(); s.Head != e.Buffer().Len() {
		t.Fatalf("after Ctrl-End: head = %d, want %d", s.Head, e.Buffer().Len())
	}
	key(e, term.Key{Type: term.KeyHome, Mod: term.ModCtrl})
	if s := e.Selections().Main(); s.Head != 0 {
		t.Fatalf("after Ctrl-Home: head = %d, want 0", s.Head)
	}
	esc(e)
}

func TestInsertCompletionArrowsKeepCaret(t *testing.T) {
	e := NewBuffer("")
	press(e, 'i')
	e.completions = []lsp.CompletionItem{{Label: "alpha"}, {Label: "beta"}}
	e.compSel = 0
	key(e, term.Key{Type: term.KeyDown})
	if e.compSel != 1 {
		t.Fatalf("compSel = %d, want 1", e.compSel)
	}
	key(e, term.Key{Type: term.KeyDown})
	if e.compSel != 1 || e.Selections().Main().Head != 0 {
		t.Fatalf("Down past last item moved caret/compSel: head=%d compSel=%d", e.Selections().Main().Head, e.compSel)
	}
	key(e, term.Key{Type: term.KeyUp})
	if e.compSel != 0 || e.Selections().Main().Head != 0 {
		t.Fatalf("Up in completion moved caret/compSel: head=%d compSel=%d", e.Selections().Main().Head, e.compSel)
	}
	key(e, term.Key{Type: term.KeyLeft}) // navigation dismisses the popup
	if len(e.completions) != 0 {
		t.Fatal("navigation did not dismiss completions")
	}
	esc(e)
}
