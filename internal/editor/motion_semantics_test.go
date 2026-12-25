package editor

import (
	"testing"

	"kakuzo/internal/config"
	"kakuzo/internal/term"
)

// selectNonEmpty leaves a non-empty selection behind in normal mode by using
// visual mode's extending motions and toggling back with v (which keeps it).
func selectNonEmpty(t *testing.T, e *Editor) {
	t.Helper()
	typeKeys(e, "vllv")
	if e.Selections().Main().Empty() {
		t.Fatal("setup failed: selection is empty")
	}
}

// Goto/navigation motions replace the selection with a collapsed cursor in
// normal mode (plain movement); selection-producing commands are unaffected.
func TestNormalMotionsArePlainMovement(t *testing.T) {
	cases := []struct {
		name string
		keys string
	}{
		{"line start", "0"},
		{"line end", "$"},
		{"file start via gg", "gg"},
		{"file end via ge", "ge"},
		{"file end via G", "G"},
		{"screen top", "H"},
		{"screen bottom", "L"},
		{"find char", "fa"},
		{"till char", "ta"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := NewBuffer("alpha beta\ngamma delta\nepsilon")
			selectNonEmpty(t, e)
			typeKeys(e, tc.keys)
			if s := e.Selections().Main(); !s.Empty() {
				t.Fatalf("after %q: selection = %d..%d (%q), want collapsed cursor",
					tc.keys, s.Start(), s.End(), e.Buffer().Slice(s.Start(), s.End()))
			}
		})
	}

	// Special keys use the same helper.
	for _, key := range []term.Key{
		{Type: term.KeyLeft}, {Type: term.KeyRight},
		{Type: term.KeyUp}, {Type: term.KeyDown},
		{Type: term.KeyHome}, {Type: term.KeyEnd},
	} {
		e := NewBuffer("alpha beta\ngamma delta\nepsilon")
		selectNonEmpty(t, e)
		e.HandleKey(key)
		if s := e.Selections().Main(); !s.Empty() {
			t.Errorf("after key type %d: selection = %d..%d, want collapsed cursor", key.Type, s.Start(), s.End())
		}
	}
}

// Word motions are plain cursor movement in normal mode: they never leave an
// underlined selection behind while navigating.
func TestNormalWordMotionsArePlainMovement(t *testing.T) {
	for _, keys := range []string{"w", "W", "b", "B", "e", "E", "2w", "3e", "2b"} {
		e := NewBuffer("alpha beta\ngamma delta")
		selectNonEmpty(t, e)
		typeKeys(e, "l"+keys) // start off position 0 so backward motions can move
		if s := e.Selections().Main(); !s.Empty() {
			t.Errorf("after %q in normal mode: selection = %d..%d (%q), want collapsed cursor",
				keys, s.Start(), s.End(), e.Buffer().Slice(s.Start(), s.End()))
		}
	}
}

// In visual mode word motions select only the chunk just traversed, not the
// whole span back to the original anchor.
func TestVisualWordMotionsSelectOnlyLastChunk(t *testing.T) {
	cases := []struct {
		name  string
		pre   string
		keys  string
		start int
		end   int
		want  string
	}{
		{"first w", "", "vw", 0, 6, "alpha "},
		{"second w", "", "vww", 6, 11, "beta "},
		{"third w", "", "vwww", 11, 17, "gamma "},
		{"count w", "", "v2w", 0, 11, "alpha beta "},
		{"first e", "", "ve", 0, 5, "alpha"},
		{"second e", "", "vee", 5, 10, " beta"},
		{"b from middle", "llllll", "vb", 0, 6, "alpha "},
		{"second b from middle", "llllll", "vbb", 0, 0, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := NewBuffer("alpha beta gamma delta")
			typeKeys(e, tc.pre)
			typeKeys(e, tc.keys)
			s := e.Selections().Main()
			if s.Start() != tc.start || s.End() != tc.end {
				t.Fatalf("after %q%q: selection = %d..%d, want %d..%d",
					tc.pre, tc.keys, s.Start(), s.End(), tc.start, tc.end)
			}
			if got := e.Buffer().Slice(s.Start(), s.End()); got != tc.want {
				t.Fatalf("after %q%q: selected %q, want %q", tc.pre, tc.keys, got, tc.want)
			}
		})
	}
}

// In visual/select mode goto motions extend the selection from the anchor
// (word motions are covered above: they select only the last traversed chunk).
func TestVisualMotionsExtendSelection(t *testing.T) {
	cases := []struct {
		name string
		keys string
	}{
		{"word forward", "w"},
		{"word backward", "b"},
		{"word end", "e"},
		{"line start", "0"},
		{"line end", "$"},
		{"file start via gg", "gg"},
		{"file end via ge", "ge"},
		{"file end via G", "G"},
		{"find char", "fn"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := NewBuffer("alpha beta\ngamma delta\nepsilon")
			typeKeys(e, "jjl") // start in the middle so every motion can move
			typeKeys(e, "v")   // enter visual mode
			typeKeys(e, tc.keys)
			if s := e.Selections().Main(); s.Empty() {
				t.Fatalf("after v%s: visual motion did not extend the selection", tc.keys)
			}
		})
	}
}

func TestGotoMotionsTargets(t *testing.T) {
	buf := "alpha beta\ngamma delta\nepsilon"
	e := NewBuffer(buf)
	typeKeys(e, "jjl") // cursor in the middle, normal mode
	typeKeys(e, "gg")
	if got := e.Selections().Main().Head; got != 0 {
		t.Fatalf("gg head = %d, want 0", got)
	}
	typeKeys(e, "ge")
	if got := e.Selections().Main().Head; got != len(buf) {
		t.Fatalf("ge head = %d, want %d (file end)", got, len(buf))
	}
	if e.message != "" {
		t.Fatalf("unexpected message after ge: %q", e.message)
	}
}

func TestRepeatLastFindIsPlainMovement(t *testing.T) {
	e := NewBuffer("alpha beta alpha")
	selectNonEmpty(t, e)
	typeKeys(e, "fa") // sets lastFind and collapses in normal mode
	e.HandleKey(term.Key{Type: term.KeyRune, Rune: '.', Mod: term.ModAlt})
	if s := e.Selections().Main(); !s.Empty() {
		t.Fatalf("Alt-. selection = %d..%d, want collapsed cursor", s.Start(), s.End())
	}
}

func TestCustomBindingMotions(t *testing.T) {
	cfg := config.Config{Keys: map[string]map[string]string{
		"normal": {"<a-g>": "file-end", "<a-w>": "word-next"},
	}}
	e := customEditor(t, "alpha beta\ngamma delta", cfg)
	selectNonEmpty(t, e)
	e.HandleKey(term.Key{Type: term.KeyRune, Rune: 'g', Mod: term.ModAlt})
	if s := e.Selections().Main(); !s.Empty() {
		t.Fatalf("custom file-end selection = %d..%d, want collapsed cursor", s.Start(), s.End())
	}

	e = customEditor(t, "alpha beta\ngamma delta", cfg)
	selectNonEmpty(t, e)
	typeKeys(e, "l")
	e.HandleKey(term.Key{Type: term.KeyRune, Rune: 'w', Mod: term.ModAlt})
	if s := e.Selections().Main(); !s.Empty() {
		t.Fatalf("custom word-next selection = %d..%d, want collapsed cursor", s.Start(), s.End())
	}
}
