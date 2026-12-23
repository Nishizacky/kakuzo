package editor

import (
	"os"
	"path/filepath"
	"testing"

	"kakuzo/internal/selection"
)

func TestKeepAndRemoveSelections(t *testing.T) {
	e := NewBuffer("cat dog bird cow")
	e.sels = selection.FromRanges([]selection.Selection{
		{Anchor: 0, Head: 3},   // cat
		{Anchor: 4, Head: 7},   // dog
		{Anchor: 8, Head: 12},  // bird
		{Anchor: 13, Head: 16}, // cow
	}, 2)
	e.runAction("keep_selections")
	if !e.pickerActive && e.Mode() != ModeCommand {
		t.Fatal("keep_selections did not open the command prompt")
	}
	typeKeys(e, "c.t|b.rd")
	enter(e)
	if got := e.Selections().Len(); got != 2 {
		t.Fatalf("kept selections = %d, want 2", got)
	}
	if got := e.Buffer().Slice(e.Selections().Main().Start(), e.Selections().Main().End()); got != "bird" {
		t.Fatalf("main kept selection = %q, want bird", got)
	}

	e = NewBuffer("cat dog bird cow")
	e.sels = selection.FromRanges([]selection.Selection{
		{Anchor: 0, Head: 3}, {Anchor: 4, Head: 7}, {Anchor: 8, Head: 12}, {Anchor: 13, Head: 16},
	}, 0)
	e.runAction("remove_selections")
	typeKeys(e, "^cat$")
	enter(e)
	if got := e.Selections().Len(); got != 3 {
		t.Fatalf("remaining selections = %d, want 3", got)
	}
}

func TestMergeSelectionCommands(t *testing.T) {
	e := NewBuffer("a b X c\nd")
	e.sels = selection.FromRanges([]selection.Selection{
		{Anchor: 0, Head: 1}, // a
		{Anchor: 2, Head: 3}, // b
		{Anchor: 6, Head: 7}, // c
		{Anchor: 8, Head: 9}, // d
	}, 1)
	e.runAction("merge_consecutive_selections")
	if got := e.Selections().Len(); got != 3 {
		t.Fatalf("merged consecutive = %d, want 3 (a+b, c, d)", got)
	}
	if got := e.Buffer().Slice(e.Selections().Main().Start(), e.Selections().Main().End()); got != "a b" {
		t.Fatalf("main merged = %q, want %q", got, "a b")
	}
	e.runAction("merge_selections")
	if got := e.Selections().Len(); got != 3 {
		t.Fatalf("merge_selections = %d, want 3", got)
	}
}

func TestGlobalSearchPicker(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "one.txt"), []byte("hello world\nfoo hello\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "two.txt"), []byte("nothing here\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	old, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.Chdir(old) }()

	e := NewBuffer("")
	e.runAction("global_search")
	if e.Mode() != ModeCommand || e.cmdline != "global-search " {
		t.Fatalf("global_search prompt = %v %q", e.Mode(), e.cmdline)
	}
	typeKeys(e, "hello")
	enter(e)
	if !e.pickerActive || len(e.popupLines) < 2 {
		t.Fatalf("global search picker not shown: active=%v lines=%v", e.pickerActive, e.popupLines)
	}
	enter(e)
	if len(e.popupLines) != 0 || e.pickerActive {
		t.Fatal("picker did not close after selecting a match")
	}
	if got := e.Buffer().String(); got != "hello world\nfoo hello\n" {
		t.Fatalf("opened file = %q", got)
	}
	if got := e.Selections().Main().Head; got != 0 {
		t.Fatalf("cursor head = %d, want 0 (start of first hello)", got)
	}
}
