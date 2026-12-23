package editor

import (
	"reflect"
	"testing"

	"kakuzo/internal/term"
	"kakuzo/internal/ui"
)

func cmdView(e *Editor) ui.View { return e.View(term.Size{Cols: 80, Rows: 24}) }

func hasItem(items []string, want string) bool {
	for _, it := range items {
		if it == want {
			return true
		}
	}
	return false
}

func TestCommandCandidateMenu(t *testing.T) {
	e := NewBuffer("hi")
	press(e, ':')
	if e.Mode() != ModeCommand {
		t.Fatalf("mode after : = %v", e.Mode())
	}
	v := cmdView(e)
	if len(v.Completion) == 0 {
		t.Fatal("':' prompt shows no command candidates")
	}
	for _, want := range []string{"q", "w", "wq", "help", "vs", "pipe"} {
		if !hasItem(v.Completion, want) {
			t.Errorf("candidates missing %q: %v", want, v.Completion)
		}
	}

	// Typing filters candidates to names starting with the typed prefix.
	typeKeys(e, "w")
	want := []string{"w", "write", "wq", "write-quit", "workspace-symbol",
		"word-next", "word-prev", "workspace_symbol_picker", "workspace_diagnostics_picker"}
	if got := cmdView(e).Completion; !reflect.DeepEqual(got, want) {
		t.Fatalf("candidates for 'w' = %v, want %v", got, want)
	}

	// Once an argument starts, the command-name menu is hidden.
	e.HandleKey(term.Key{Type: term.KeyTab})
	if e.cmdline != "w " {
		t.Fatalf("cmdline after Tab = %q", e.cmdline)
	}
	if got := cmdView(e).Completion; len(got) != 0 {
		t.Fatalf("candidates after Tab = %v, want none", got)
	}
}

func TestCommandCandidateNavigationAndAccept(t *testing.T) {
	e := NewBuffer("x")
	press(e, ':')
	typeKeys(e, "w")
	for i := 0; i < 3; i++ {
		e.HandleKey(term.Key{Type: term.KeyDown})
	}
	if got := cmdView(e).CompletionSel; got != 3 {
		t.Fatalf("selected candidate = %d, want 3", got)
	}
	e.HandleKey(term.Key{Type: term.KeyTab})
	if e.cmdline != "write-quit " {
		t.Fatalf("cmdline after Tab = %q", e.cmdline)
	}

	// Up then Tab picks the previous candidate.
	e = NewBuffer("x")
	press(e, ':')
	typeKeys(e, "w")
	e.HandleKey(term.Key{Type: term.KeyDown})
	e.HandleKey(term.Key{Type: term.KeyUp})
	e.HandleKey(term.Key{Type: term.KeyTab})
	if e.cmdline != "w " {
		t.Fatalf("cmdline after Up+Tab = %q", e.cmdline)
	}

	// No matches: candidates disappear and Tab does nothing.
	e = NewBuffer("x")
	press(e, ':')
	typeKeys(e, "zzz")
	if got := cmdView(e).Completion; len(got) != 0 {
		t.Fatalf("candidates for 'zzz' = %v, want none", got)
	}
	e.HandleKey(term.Key{Type: term.KeyTab})
	if e.cmdline != "zzz" {
		t.Fatalf("cmdline after Tab with no candidates = %q", e.cmdline)
	}

	// A completed command actually runs.
	e = NewBuffer("x")
	press(e, ':')
	typeKeys(e, "he")
	e.HandleKey(term.Key{Type: term.KeyTab})
	enter(e)
	if e.Mode() != ModeHelp {
		t.Fatalf("mode after :he<Tab><Enter> = %v", e.Mode())
	}
}

func TestCommandCandidatesOnlyForColonPrompt(t *testing.T) {
	e := NewBuffer("x")
	press(e, '/')
	if e.Mode() != ModeSearch {
		t.Fatalf("mode after / = %v", e.Mode())
	}
	if got := cmdView(e).Completion; len(got) != 0 {
		t.Fatalf("search prompt candidates = %v, want none", got)
	}
	e.HandleKey(term.Key{Type: term.KeyTab})
	e.HandleKey(term.Key{Type: term.KeyDown})
	if e.cmdline != "" {
		t.Fatalf("search cmdline after Tab/Down = %q", e.cmdline)
	}

	// Backspace restores the full candidate list.
	e = NewBuffer("x")
	press(e, ':')
	typeKeys(e, "w")
	backsp(e)
	if got := cmdView(e).Completion; !hasItem(got, "help") || !hasItem(got, "q") {
		t.Fatalf("candidates after backspace = %v", got)
	}

	// Esc leaves the prompt and clears the menu.
	esc(e)
	if e.Mode() != ModeNormal || len(e.cmdCandidates) != 0 {
		t.Fatalf("after Esc: mode=%v candidates=%v", e.Mode(), e.cmdCandidates)
	}
}
