package editor

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"kakuzo/internal/term"
	"kakuzo/internal/ui"
)

// press feeds a single ASCII character as a key event.
func press(e *Editor, r rune) { e.HandleKey(term.Key{Type: term.KeyRune, Rune: r}) }

// typeKeys feeds plain characters in a string.
func typeKeys(e *Editor, s string) {
	for _, r := range s {
		press(e, r)
	}
}

func esc(e *Editor)    { e.HandleKey(term.Key{Type: term.KeyEsc}) }
func enter(e *Editor)  { e.HandleKey(term.Key{Type: term.KeyEnter}) }
func backsp(e *Editor) { e.HandleKey(term.Key{Type: term.KeyBackspace}) }

func TestViewCursorStyleFollowsMode(t *testing.T) {
	e := NewBuffer("hello")
	size := term.Size{Cols: 40, Rows: 10}
	if got := e.View(size).Cursor; got != ui.CursorBlock {
		t.Fatalf("normal cursor = %d, want block", got)
	}
	press(e, 'v')
	if got := e.View(size).Cursor; got != ui.CursorSelect {
		t.Fatalf("visual cursor = %d, want select", got)
	}
	esc(e)
	press(e, 'i')
	if got := e.View(size).Cursor; got != ui.CursorBar {
		t.Fatalf("insert cursor = %d, want bar", got)
	}
}

func TestSelectionFirstDelete(t *testing.T) {
	e := NewBuffer("hello world")
	typeKeys(e, "vlll") // visual mode extends; normal hjkl is plain movement
	if got := e.Buffer().Slice(e.Selections().Main().Start(), e.Selections().Main().End()); got != "hel" {
		t.Fatalf("selection = %q", got)
	}
	press(e, 'd')
	if e.Buffer().String() != "lo world" {
		t.Fatalf("after d = %q", e.Buffer().String())
	}
}

func TestNormalHJKLIsPlainMovement(t *testing.T) {
	e := NewBuffer("hello\nworld")
	typeKeys(e, "ll")
	if s := e.Selections().Main(); !s.Empty() || s.Head != 2 {
		t.Fatalf("after ll: selection = %#v, want collapsed cursor at 2", s)
	}
	typeKeys(e, "j")
	if s := e.Selections().Main(); !s.Empty() {
		t.Fatalf("after j: selection = %#v, want collapsed cursor", s)
	} else if line, col := e.Buffer().LineCol(s.Head); line != 1 || col != 2 {
		t.Fatalf("after j: line/col = %d/%d, want 1/2", line, col)
	}
	e.HandleKey(term.Key{Type: term.KeyRight})
	if s := e.Selections().Main(); !s.Empty() || s.Head != 9 {
		t.Fatalf("after Right: selection = %#v, want collapsed cursor at 9", s)
	}

	// Visual mode still extends selections with the same keys.
	press(e, 'v')
	typeKeys(e, "ll")
	if s := e.Selections().Main(); s.Empty() {
		t.Fatal("visual mode hjkl did not extend the selection")
	}
}

func TestInsertAndChange(t *testing.T) {
	e := NewBuffer("hello world")
	typeKeys(e, "vlllc")
	if e.Mode() != ModeInsert {
		t.Fatalf("mode = %v", e.Mode())
	}
	typeKeys(e, "XYZ")
	esc(e)
	if e.Buffer().String() != "XYZlo world" {
		t.Fatalf("after c = %q", e.Buffer().String())
	}
}

func TestMultiCursorSplit(t *testing.T) {
	e := NewBuffer("abc")
	typeKeys(e, "x") // select line "abc"
	if e.Selections().Len() != 1 {
		t.Fatalf("selections = %d", e.Selections().Len())
	}
	typeKeys(e, "gs") // split into per-character selections
	if e.Selections().Len() != 3 {
		t.Fatalf("split selections = %d", e.Selections().Len())
	}
	press(e, 'c')
	typeKeys(e, "Z")
	esc(e)
	if e.Buffer().String() != "ZZZ" {
		t.Fatalf("after multi-cursor change = %q", e.Buffer().String())
	}
}

func TestSelectAllMatchesAndReplace(t *testing.T) {
	e := NewBuffer("one two one three one")
	press(e, '*')
	if e.Selections().Len() != 3 {
		t.Fatalf("matches = %d", e.Selections().Len())
	}
	press(e, 'c')
	typeKeys(e, "ONE")
	esc(e)
	if e.Buffer().String() != "ONE two ONE three ONE" {
		t.Fatalf("got %q", e.Buffer().String())
	}
}

func TestTextObjectAndYankPaste(t *testing.T) {
	e := NewBuffer("say (hello) now")
	typeKeys(e, "llll") // inside parens
	typeKeys(e, "vi(")
	if got := e.Buffer().Slice(e.Selections().Main().Start(), e.Selections().Main().End()); got != "hello" {
		t.Fatalf("i( = %q", got)
	}
	press(e, 'y')
	typeKeys(e, "Glo") // go to end, open line below
	// Position is at end of file; paste yanked text.
	press(e, 'p')
	if !strings.Contains(e.Buffer().String(), "hello") {
		t.Fatalf("buffer after paste = %q", e.Buffer().String())
	}
}

func TestUndoRedo(t *testing.T) {
	e := NewBuffer("abc")
	press(e, 'i')
	typeKeys(e, "XY")
	esc(e)
	if e.Buffer().String() != "XYabc" {
		t.Fatalf("got %q", e.Buffer().String())
	}
	press(e, 'u')
	if e.Buffer().String() != "abc" {
		t.Fatalf("after undo = %q", e.Buffer().String())
	}
	press(e, 'U')
	if e.Buffer().String() != "XYabc" {
		t.Fatalf("after redo = %q", e.Buffer().String())
	}
}

func TestSearchAndCommand(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "test.txt")
	if err := os.WriteFile(path, []byte("alpha\nbeta\ngamma\n"), 0644); err != nil {
		t.Fatal(err)
	}
	e, err := New(path)
	if err != nil {
		t.Fatal(err)
	}
	press(e, '/')
	typeKeys(e, "gam")
	enter(e)
	if got := e.Buffer().Slice(e.Selections().Main().Start(), e.Selections().Main().End()); got != "gam" {
		t.Fatalf("search selection = %q", got)
	}
	press(e, 'd')
	if e.Buffer().String() != "alpha\nbeta\nma\n" {
		t.Fatalf("after search delete = %q", e.Buffer().String())
	}
	press(e, ':')
	typeKeys(e, "w")
	enter(e)
	if e.Buffer().Dirty() {
		t.Fatal("buffer still dirty after :w")
	}
	data, err := os.ReadFile(path)
	if err != nil || string(data) != "alpha\nbeta\nma\n" {
		t.Fatalf("saved = %q, err = %v", data, err)
	}
	press(e, ':')
	typeKeys(e, "q")
	enter(e)
	if !e.Quit() {
		t.Fatal(":q did not quit")
	}
}

func TestCountPrefixMotions(t *testing.T) {
	e := NewBuffer("one two three four five six")
	typeKeys(e, "2w")
	if got := e.Selections().Main().Head; got != 8 {
		t.Fatalf("2w head = %d, want 8", got)
	}
	esc(e)
	typeKeys(e, "3e")
	if got := e.Selections().Main().Head; got != 23 {
		t.Fatalf("3e head = %d, want 23", got)
	}
	e = NewBuffer(strings.Repeat("x", 20))
	typeKeys(e, "12l")
	if got := e.Selections().Main().Head; got != 12 {
		t.Fatalf("12l head = %d, want 12", got)
	}
	// Standalone 0 stays the line-start motion.
	typeKeys(e, "0")
	if got := e.Selections().Main().Head; got != 0 {
		t.Fatalf("0 head = %d, want 0", got)
	}
	// A count is discarded by Esc.
	typeKeys(e, "3")
	esc(e)
	press(e, 'l')
	if got := e.Selections().Main().Head; got != 1 {
		t.Fatalf("count not reset by Esc: head = %d, want 1", got)
	}
}

func TestCountPrefixVerticalAndLine(t *testing.T) {
	lines := make([]string, 15)
	for i := range lines {
		lines[i] = "line"
	}
	e := NewBuffer(strings.Join(lines, "\n"))
	typeKeys(e, "12j")
	line, _ := e.Buffer().LineCol(e.Selections().Main().Head)
	if line != 12 {
		t.Fatalf("12j line = %d, want 12", line)
	}
	// 2x selects two full lines.
	typeKeys(e, "2x")
	if got := e.Buffer().Slice(e.Selections().Main().Start(), e.Selections().Main().End()); got != "line\nline\n" {
		t.Fatalf("2x selection = %q", got)
	}
}

func TestHelpToggle(t *testing.T) {
	e := NewBuffer("hi")
	e.HandleKey(term.Key{Type: term.KeyF1})
	if e.Mode() != ModeHelp {
		t.Fatalf("mode = %v", e.Mode())
	}
	esc(e)
	if e.Mode() != ModeNormal {
		t.Fatalf("mode after esc = %v", e.Mode())
	}
}

func TestNamedRegisters(t *testing.T) {
	e := NewBuffer("alpha beta gamma")
	typeKeys(e, "viw")
	typeKeys(e, `"ay`)
	if got := e.registerValues('a'); !reflect.DeepEqual(got, []string{"alpha"}) {
		t.Fatalf("register a = %#v", got)
	}
	// Editing commands return visual mode to normal (T08).
	typeKeys(e, "2wviw")
	typeKeys(e, `"by`)
	if got := e.registerValues('b'); !reflect.DeepEqual(got, []string{"gamma"}) {
		t.Fatalf("register b = %#v", got)
	}
	// Pasting from a register uses its own yank, not the other register's.
	typeKeys(e, `;"ap`)
	if !strings.HasSuffix(e.Buffer().String(), "alpha") {
		t.Fatalf("paste from a = %q", e.Buffer().String())
	}
	// The search register stays in sync with the last search.
	typeKeys(e, "/beta")
	enter(e)
	if got := e.registerValues('/'); !reflect.DeepEqual(got, []string{"beta"}) {
		t.Fatalf("search register = %#v", got)
	}
}

func TestDeleteAndChangeOnEmptySelection(t *testing.T) {
	e := NewBuffer("abc")
	typeKeys(e, "l;d") // ; collapses to a cursor at offset 1 before d
	if e.Buffer().String() != "ac" {
		t.Fatalf("l;d = %q", e.Buffer().String())
	}
	if got := e.View(term.Size{Cols: 40, Rows: 10}).Message; got == "empty selection" {
		t.Fatal("stale empty-selection message")
	}
	e = NewBuffer("abc")
	typeKeys(e, "l;cX")
	esc(e)
	if e.Buffer().String() != "aXc" {
		t.Fatalf("l;cX = %q", e.Buffer().String())
	}
	// Deleting at EOF is a no-op.
	e = NewBuffer("abc")
	typeKeys(e, "G;d")
	if e.Buffer().String() != "abc" {
		t.Fatalf("d at EOF = %q", e.Buffer().String())
	}
}

func TestWriteQuitAliasAndBackwardSearch(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "note.txt")
	if err := os.WriteFile(path, []byte("hi\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	e, err := New(path)
	if err != nil {
		t.Fatal(err)
	}
	typeKeys(e, "iX")
	esc(e)
	typeKeys(e, ":write-quit")
	enter(e)
	if !e.Quit() {
		t.Fatal(":write-quit did not quit")
	}
	data, _ := os.ReadFile(path)
	if string(data) != "Xhi\n" {
		t.Fatalf("saved = %q", data)
	}

	e = NewBuffer("bat\nman\nbat\n")
	typeKeys(e, "2j") // head at second "bat"
	typeKeys(e, "?bat")
	enter(e)
	if got := e.Buffer().Slice(e.Selections().Main().Start(), e.Selections().Main().End()); got != "bat" {
		t.Fatalf("?bat = %q at %d", got, e.Selections().Main().Start())
	}
	if e.Selections().Main().Start() != 0 {
		t.Fatalf("?bat start = %d, want 0", e.Selections().Main().Start())
	}
	press(e, 'n')
	if got := e.Selections().Main().Start(); got != 8 {
		t.Fatalf("n start = %d, want 8", got)
	}
	press(e, 'N')
	if got := e.Selections().Main().Start(); got != 0 {
		t.Fatalf("N start = %d, want 0", got)
	}
}

func TestInsertLineStartFirstNonSpace(t *testing.T) {
	e := NewBuffer("  hello")
	typeKeys(e, "IX")
	esc(e)
	if e.Buffer().String() != "  Xhello" {
		t.Fatalf("I = %q", e.Buffer().String())
	}
}

func TestVisualReturnsToNormalAndLineSelection(t *testing.T) {
	e := NewBuffer("a\nb\nc")
	typeKeys(e, "2x")
	if got := e.Buffer().Slice(e.Selections().Main().Start(), e.Selections().Main().End()); got != "a\nb\n" {
		t.Fatalf("2x = %q", got)
	}
	press(e, 'd')
	if e.Buffer().String() != "c" {
		t.Fatalf("2x d = %q", e.Buffer().String())
	}
	e = NewBuffer("a\nb\nc")
	press(e, 'X')
	first := e.Selections().Main()
	press(e, 'X')
	second := e.Selections().Main()
	if first != second {
		t.Fatalf("X X changed selection: %v -> %v", first, second)
	}
}

func TestAutoYankAndNoYankAltCommands(t *testing.T) {
	e := NewBuffer("hello world")
	typeKeys(e, "viwd")
	if e.Buffer().String() != " world" {
		t.Fatalf("auto-yank delete = %q", e.Buffer().String())
	}
	press(e, 'p')
	if e.Buffer().String() != "hello world" {
		t.Fatalf("paste after auto-yank = %q", e.Buffer().String())
	}

	e = NewBuffer("one two")
	typeKeys(e, `viw"ay`) // a = "one", back to normal
	typeKeys(e, "wviwy")  // @ = "two"
	if got := e.registerValues('@'); !reflect.DeepEqual(got, []string{"two"}) {
		t.Fatalf("@ before Alt-d = %#v", got)
	}
	typeKeys(e, "ggviw")
	e.HandleKey(term.Key{Type: term.KeyRune, Rune: 'd', Mod: term.ModAlt})
	if got := e.registerValues('@'); !reflect.DeepEqual(got, []string{"two"}) {
		t.Fatalf("Alt-d changed @ register: %#v", got)
	}
}

func TestClipboardYankAndPaste(t *testing.T) {
	oldCopy, oldPaste := clipboardCopy, clipboardPaste
	defer func() { clipboardCopy, clipboardPaste = oldCopy, oldPaste }()
	var copied string
	clipboardCopy = func(s string) error { copied = s; return nil }
	clipboardPaste = func() (string, error) { return copied, nil }

	e := NewBuffer("abc")
	typeKeys(e, "xy y")
	if copied != "abc" {
		t.Fatalf("clipboard copy = %q", copied)
	}
	typeKeys(e, " p")
	if e.Buffer().String() != "abcabc" {
		t.Fatalf("clipboard paste = %q", e.Buffer().String())
	}
}

func TestSearchRegisterAndVisualFindAdd(t *testing.T) {
	e := NewBuffer("one two one")
	press(e, '*')
	if e.search != "one" {
		t.Fatalf("search register = %q", e.search)
	}
	if got := e.registerValues('/'); !reflect.DeepEqual(got, []string{"one"}) {
		t.Fatalf("/ register = %#v", got)
	}
	press(e, ';')
	press(e, 'n')
	if got := e.Selections().Main().Start(); got != 8 {
		t.Fatalf("n start = %d, want 8", got)
	}

	e = NewBuffer("one two one")
	typeKeys(e, "/one")
	enter(e)
	press(e, 'v')
	press(e, 'n')
	if e.Selections().Len() != 2 {
		t.Fatalf("visual n selections = %d, want 2", e.Selections().Len())
	}
}

func TestHelpKeyFlow(t *testing.T) {
	e := NewBuffer("hi")
	e.HandleKey(term.Key{Type: term.KeyF1})
	if e.Mode() != ModeHelp {
		t.Fatalf("F1 mode = %v", e.Mode())
	}
	esc(e)
	if e.Mode() != ModeNormal {
		t.Fatalf("mode after help Esc = %v", e.Mode())
	}
	typeKeys(e, ":q")
	enter(e)
	if !e.Quit() {
		t.Fatal(":q after help did not quit")
	}
}

func TestKeyConflictMigration(t *testing.T) {
	e := NewBuffer("one two one")
	// ? opens the backward search prompt, not help.
	press(e, '?')
	if e.Mode() != ModeSearch || e.View(term.Size{Cols: 40, Rows: 10}).Prompt != "?" {
		t.Fatalf("? mode/prompt = %v / %q", e.Mode(), e.View(term.Size{Cols: 40, Rows: 10}).Prompt)
	}
	esc(e)
	// gs keeps the old split behavior (now behind the g prefix).
	typeKeys(e, "vlllgs")
	if e.Selections().Len() != 3 {
		t.Fatalf("gs selections = %d", e.Selections().Len())
	}
	esc(e)
	// gC keeps the old copy-to-next-match behavior.
	e = NewBuffer("one two one")
	typeKeys(e, "gC")
	if e.Selections().Len() != 2 {
		t.Fatalf("gC selections = %d", e.Selections().Len())
	}
	// Alt-; flips direction; Ctrl+c never quits; Ctrl+q does.
	e.HandleKey(term.Key{Type: term.KeyRune, Rune: ';', Mod: term.ModAlt})
	if e.Selections().Main().Dir() != -1 {
		t.Fatalf("Alt-; dir = %d", e.Selections().Main().Dir())
	}
	e.HandleKey(term.Key{Type: term.KeyRune, Rune: 'c', Mod: term.ModCtrl})
	if e.Quit() {
		t.Fatal("Ctrl+c quit the editor")
	}
	e.HandleKey(term.Key{Type: term.KeyRune, Rune: 'q', Mod: term.ModCtrl})
	if !e.Quit() {
		t.Fatal("Ctrl+q did not quit the editor")
	}
}
