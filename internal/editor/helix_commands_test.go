package editor

import (
	"testing"

	"kz/internal/selection"
	"kz/internal/term"
)

func TestCommandPaletteRunsStaticCommands(t *testing.T) {
	e := NewBuffer("hello world")
	e.runAction("command_palette")
	if !e.pickerActive || e.pickerKind != "command palette" {
		t.Fatalf("palette = %v %v", e.pickerActive, e.pickerKind)
	}
	typeKeys(e, "move_char_right")
	enter(e)
	if got := e.Selections().Main().Head; got != 1 {
		t.Fatalf("after palette move_char_right: head = %d, want 1", got)
	}
}

func TestScrollPageSplitRotateAndRegisters(t *testing.T) {
	e := NewBuffer("one\ntwo\nthree\nfour\nfive\nsix")
	e.SetSize(term.Size{Cols: 40, Rows: 6}) // 4 content lines, page = 2
	e.runAction("scroll_down")
	line, _ := e.Buffer().LineCol(e.Selections().Main().Head)
	if line != 2 {
		t.Fatalf("scroll_down line = %d, want 2", line)
	}
	e.runAction("scroll_up")
	line, _ = e.Buffer().LineCol(e.Selections().Main().Head)
	if line != 0 {
		t.Fatalf("scroll_up line = %d, want 0", line)
	}

	e.runAction("vsplit")
	if len(e.wins) != 2 {
		t.Fatalf("vsplit windows = %d, want 2", len(e.wins))
	}
	before := e.activeWin
	e.runAction("rotate_view")
	if e.activeWin == before || e.activeWin != e.wins[0] {
		t.Fatalf("rotate_view did not switch to the other window")
	}
	e.runAction("rotate_view")
	if e.activeWin != before {
		t.Fatal("rotate_view did not cycle back to the first window")
	}
	e.runAction("transpose_view")
	parent, _ := findParent(e.root, e.activeWin)
	if parent == nil || parent.split != 'h' {
		t.Fatalf("transpose_view split = %v, want h", parent)
	}
	e.runAction("hsplit")
	if len(e.wins) != 3 {
		t.Fatalf("hsplit windows = %d, want 3", len(e.wins))
	}

	e = NewBuffer("hello")
	e.runAction("select_register")
	press(e, 'a')
	typeKeys(e, "viwy")
	e.sels = selection.New(0, 0)
	e.runAction("insert_register")
	press(e, 'a')
	if got := e.Buffer().String(); got != "hellohello" {
		t.Fatalf("insert_register = %q, want hellohello", got)
	}
}
