package editor

import (
	"os"
	"path/filepath"
	"testing"

	"kakuzo/internal/term"
)

func TestWindowSplitAndClose(t *testing.T) {
	e := NewBuffer("a\nb")
	e.HandleKey(ctrl('w'))
	typeKeys(e, "ns")
	if len(e.wins) != 2 {
		t.Fatalf("windows = %d, want 2", len(e.wins))
	}
	if e.activeWin.buf.String() != "" {
		t.Fatalf("new window buffer = %q", e.activeWin.buf.String())
	}
	if got := len(e.View(term.Size{Cols: 80, Rows: 24}).Panes); got != 2 {
		t.Fatalf("panes = %d, want 2", got)
	}
	e.HandleKey(ctrl('w'))
	press(e, 'q')
	if len(e.wins) != 1 {
		t.Fatalf("windows after close = %d", len(e.wins))
	}

	e.HandleKey(ctrl('w'))
	press(e, 'v')
	if len(e.wins) != 2 || e.activeWin.buf.String() != "a\nb" {
		t.Fatalf("split current: wins=%d buf=%q", len(e.wins), e.activeWin.buf.String())
	}
	e.HandleKey(ctrl('w'))
	press(e, 'w')
	e.HandleKey(ctrl('w'))
	press(e, 'h')
}

func TestSplitOpenCommandsAndTranspose(t *testing.T) {
	dir := t.TempDir()
	first := filepath.Join(dir, "a.txt")
	second := filepath.Join(dir, "b.txt")
	third := filepath.Join(dir, "c.txt")
	for p, s := range map[string]string{first: "one", second: "two", third: "three"} {
		if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	e, err := New(first)
	if err != nil {
		t.Fatal(err)
	}
	typeKeys(e, ":vs "+second)
	enter(e)
	if len(e.wins) != 2 || e.activeWin.buf.String() != "two" {
		t.Fatalf("vs: wins=%d buf=%q", len(e.wins), e.activeWin.buf.String())
	}
	if e.root.split != 'v' {
		t.Fatalf("root split = %q", e.root.split)
	}
	typeKeys(e, ":hs "+third)
	enter(e)
	if len(e.wins) != 3 || e.activeWin.buf.String() != "three" {
		t.Fatalf("hs: wins=%d buf=%q", len(e.wins), e.activeWin.buf.String())
	}
	e.HandleKey(ctrl('w'))
	press(e, 't')
	parent, _ := findParent(e.root, e.activeWin)
	if parent == nil || parent.split != 'v' {
		t.Fatalf("transpose split = %v", parent)
	}
}

func TestFuzzyFilePicker(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "apple.txt"), []byte("apple content"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "banana.txt"), []byte("banana content"), 0o644); err != nil {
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
	typeKeys(e, " f")
	if !e.pickerActive {
		t.Fatal("Space f did not open the picker")
	}
	typeKeys(e, "app")
	if e.pickerQuery != "app" {
		t.Fatalf("picker query = %q", e.pickerQuery)
	}
	if len(e.popupLines) == 0 {
		t.Fatal("picker popup is empty")
	}
	enter(e)
	if e.pickerActive {
		t.Fatal("picker did not close after Enter")
	}
	if e.Buffer().String() != "apple content" {
		t.Fatalf("opened buffer = %q", e.Buffer().String())
	}
}

func TestShellPopupAndOutputCommands(t *testing.T) {
	e := NewBuffer("x")
	typeKeys(e, ":sh echo hello")
	enter(e)
	if e.popupTitle != ":sh echo hello" || len(e.popupLines) == 0 || e.popupLines[0] != "hello" {
		t.Fatalf("popup = %q / %v", e.popupTitle, e.popupLines)
	}
	esc(e)
	if len(e.popupLines) != 0 {
		t.Fatal("Esc did not close popup")
	}

	e = NewBuffer("foo bar")
	typeKeys(e, "viw")
	typeKeys(e, ":insert-output echo hi")
	enter(e)
	if e.Buffer().String() != "hifoo bar" {
		t.Fatalf("insert-output = %q", e.Buffer().String())
	}

	e = NewBuffer("foo")
	press(e, '!')
	typeKeys(e, "echo hi")
	enter(e)
	if e.Buffer().String() != "hifoo" {
		t.Fatalf("! = %q", e.Buffer().String())
	}
}

func TestPipeFilter(t *testing.T) {
	e := NewBuffer("banana\napple\ncherry\n")
	typeKeys(e, "2x")
	typeKeys(e, ":pipe sort")
	enter(e)
	if got := e.Buffer().String(); got != "apple\nbanana\ncherry\n" {
		t.Fatalf("pipe sort = %q", got)
	}
	press(e, 'u')
	if got := e.Buffer().String(); got != "banana\napple\ncherry\n" {
		t.Fatalf("undo pipe = %q", got)
	}
}
