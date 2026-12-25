package editor

import (
	"strings"
	"testing"

	"kakuzo/internal/config"
	"kakuzo/internal/selection"
	"kakuzo/internal/term"
)

func TestHelixActionNamesInBindings(t *testing.T) {
	cfg := config.Config{Keys: map[string]map[string]string{
		"normal": {
			"<c-h>": "move_char_left",
			"<c-j>": "move_line_down",
			"<c-w>": "move_next_word_start",
			"<c-d>": "delete_selection",
			"<c-y>": "yank",
			"<c-p>": "paste_after",
			"<c-g>": "goto_file_start",
			"<c-z>": "collapse_selection",
		},
	}}
	e := customEditor(t, "alpha beta\ngamma delta", cfg)
	e.sels = selection.New(6, 6) // start of "beta"
	e.HandleKey(ctrl('h'))
	if got := e.Selections().Main().Head; got != 5 {
		t.Fatalf("move_char_left head = %d, want 5", got)
	}
	e.HandleKey(ctrl('w'))
	if s := e.Selections().Main(); !s.Empty() || s.Head != 6 {
		t.Fatalf("move_next_word_start selection = %#v, want collapsed cursor at 6", s)
	}
	e.sels = selection.New(6, 10) // "beta"
	e.HandleKey(ctrl('d'))
	if got := e.Buffer().String(); got != "alpha \ngamma delta" {
		t.Fatalf("delete_selection = %q", got)
	}
	e.HandleKey(ctrl('p'))
	if got := e.Buffer().String(); got != "alpha beta\ngamma delta" {
		t.Fatalf("paste_after = %q", got)
	}
	e.HandleKey(ctrl('y'))
	e.HandleKey(ctrl('g'))
	if got := e.Selections().Main().Head; got != 0 {
		t.Fatalf("goto_file_start head = %d, want 0", got)
	}
	e.HandleKey(ctrl('j'))
	if s := e.Selections().Main(); !s.Empty() {
		t.Fatalf("move_line_down should be plain movement, got %#v", s)
	}
	e.HandleKey(ctrl('z'))
	if s := e.Selections().Main(); !s.Empty() {
		t.Fatalf("collapse_selection = %#v", s)
	}
}

func TestCountsWorkWithNamedActions(t *testing.T) {
	cfg := config.Config{Keys: map[string]map[string]string{
		"normal": {"<a-l>": "move_char_right"},
	}}
	e := customEditor(t, "abcdefghij", cfg)
	typeKeys(e, "3")
	e.HandleKey(term.Key{Type: term.KeyRune, Rune: 'l', Mod: term.ModAlt})
	if got := e.Selections().Main().Head; got != 3 {
		t.Fatalf("3<A-l> head = %d, want 3", got)
	}
	typeKeys(e, "4l")
	if got := e.Selections().Main().Head; got != 7 {
		t.Fatalf("4l head = %d, want 7", got)
	}
}

func TestStaticCommandInColonPrompt(t *testing.T) {
	e := NewBuffer("one two three")
	press(e, ':')
	typeKeys(e, "move_next_word_start")
	enter(e)
	if s := e.Selections().Main(); !s.Empty() || s.Head != 4 {
		t.Fatalf(":move_next_word_start selection = %#v, want collapsed cursor at 4", s)
	}
	if e.Mode() != ModeNormal {
		t.Fatalf("mode = %v, want NORMAL", e.Mode())
	}
	// Static commands appear as candidates.
	press(e, ':')
	typeKeys(e, "delete_sel")
	if got := e.cmdCandidates; len(got) == 0 || got[0] != "delete_selection" {
		t.Fatalf("candidates = %v", got)
	}
	esc(e)
}

func TestEnsureSelectionsForwardAndWindowCenter(t *testing.T) {
	e := NewBuffer("alpha\nbeta\ngamma\ndelta\nepsilon")
	e.SetSize(term.Size{Cols: 40, Rows: 5}) // 3 content lines
	e.sels = selection.FromRanges([]selection.Selection{
		{Anchor: 9, Head: 4},
		{Anchor: 20, Head: 15},
	}, 1)
	e.runAction("ensure_selections_forward")
	for _, s := range e.Selections().All() {
		if s.Dir() < 0 {
			t.Fatalf("selection still backward: %#v", s)
		}
	}
	e.sels = selection.New(0, 0)
	e.runAction("goto_window_center")
	line, _ := e.Buffer().LineCol(e.Selections().Main().Head)
	if line != 1 {
		t.Fatalf("window centre line = %d, want 1", line)
	}
	e.runAction("goto_window_bottom")
	line, _ = e.Buffer().LineCol(e.Selections().Main().Head)
	if line != 3 {
		t.Fatalf("window bottom line = %d, want 3", line)
	}
}

func TestHelpGeneratedFromRegistry(t *testing.T) {
	for _, name := range []string{"move_char_left", "delete_selection", "select_regex", "goto_window_center"} {
		d, ok := lookupAction(name)
		if !ok || d.doc == "" {
			t.Fatalf("missing commandDef for %q", name)
		}
		found := false
		for _, line := range helpLines {
			if strings.Contains(line, name) && strings.Contains(line, d.doc) {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("helpLines missing %q with doc %q", name, d.doc)
		}
	}
}
