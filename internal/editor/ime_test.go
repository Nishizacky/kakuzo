package editor

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"kz/internal/config"
	"kz/internal/term"
	"kz/internal/ui"
)

func imeKey(r rune, mod term.Mod) term.Key {
	return term.Key{Type: term.KeyRune, Rune: r, Mod: mod}
}

func TestRomajiToKana(t *testing.T) {
	cases := map[string]string{
		"nihongo":   "にほんご",
		"kanji":     "かんじ",
		"tesuto":    "てすと",
		"tsu":       "つ",
		"kya":       "きゃ",
		"attenshon": "あってんしょん",
		"n":         "ん",
		"nippon":    "にっぽん",
		"sakusei":   "さくせい",
	}
	for in, want := range cases {
		if got := romajiToKana(in); got != want {
			t.Errorf("romajiToKana(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestIMESplitViewAndControlFlow(t *testing.T) {
	cfg := config.Config{Keys: map[string]map[string]string{
		"normal": {"<c-g>": "ime"},
		"ime": {
			"<enter>": "ime_insert",
			"<esc>":   "ime_quit",
			"<c-o>":   "ime_insert_quit",
		},
	}}
	e := customEditor(t, "hello", cfg)
	e.SetSize(term.Size{Cols: 40, Rows: 12})

	e.HandleKey(imeKey('g', term.ModCtrl))
	if e.Mode() != ModeIME || !e.imeActive {
		t.Fatalf("Ctrl-g did not open IME: mode = %v, active = %v", e.Mode(), e.imeActive)
	}

	v := e.View(term.Size{Cols: 40, Rows: 12})
	if len(v.Panes) != 3 {
		t.Fatalf("IME panes = %d, want 3 (main, preview, candidates)", len(v.Panes))
	}
	upper, preview, cands := v.Panes[0], v.Panes[1], v.Panes[2]
	// contentH = 12 - 2 = 10; upper 5, lower 5; left 20, right 20.
	if upper.Rect != (ui.Rect{X: 0, Y: 0, W: 40, H: 5}) ||
		preview.Rect != (ui.Rect{X: 0, Y: 5, W: 20, H: 5}) ||
		cands.Rect != (ui.Rect{X: 20, Y: 5, W: 20, H: 5}) {
		t.Fatalf("unexpected IME rects: %+v %+v %+v", upper.Rect, preview.Rect, cands.Rect)
	}

	typeKeys(e, "nihongo")
	if got := e.imeSelected(); got != "日本語" {
		t.Fatalf("candidate = %q, want 日本語 (cands = %v)", got, e.imeCandidates)
	}
	v = e.View(term.Size{Cols: 40, Rows: 12})
	if len(v.Panes[1].Lines) == 0 || v.Panes[1].Lines[0] != "日本語hello" {
		t.Fatalf("preview = %v, want [日本語hello]", v.Panes[1].Lines)
	}
	if !strings.Contains(v.Panes[2].Lines[0], "日本語") {
		t.Fatalf("candidate pane = %v, want 日本語 highlighted", v.Panes[2].Lines)
	}
	if v.Prompt != "IME nihongo" {
		t.Fatalf("prompt = %q, want %q", v.Prompt, "IME nihongo")
	}

	// Enter: insert and keep composing.
	enter(e)
	if e.Buffer().String() != "日本語hello" {
		t.Fatalf("after insert = %q", e.Buffer().String())
	}
	if e.Mode() != ModeIME || !e.imeActive || e.imeInput != "" {
		t.Fatalf("IME should stay open after insert: mode = %v, input = %q", e.Mode(), e.imeInput)
	}

	typeKeys(e, "tesuto")
	if got := e.imeSelected(); got != "テスト" {
		t.Fatalf("candidate = %q, want テスト", got)
	}
	// Ctrl-o: insert and quit.
	e.HandleKey(imeKey('o', term.ModCtrl))
	if e.Buffer().String() != "日本語テストhello" {
		t.Fatalf("after insert+quit = %q", e.Buffer().String())
	}
	if e.Mode() != ModeNormal || e.imeActive {
		t.Fatalf("IME should be closed after insert+quit: mode = %v", e.Mode())
	}
	if len(e.View(term.Size{Cols: 40, Rows: 12}).Panes) != 0 {
		t.Fatal("IME panes should be gone after quitting")
	}
}

func TestIMEQuitRestoresPreviousModeWithoutInserting(t *testing.T) {
	cfg := config.Config{Keys: map[string]map[string]string{
		"*": {"<c-g>": "ime"},
	}}
	e := customEditor(t, "abc", cfg)
	press(e, 'i')
	e.HandleKey(imeKey('g', term.ModCtrl))
	if e.Mode() != ModeIME || e.imePrevMode != ModeInsert {
		t.Fatalf("prevMode = %v, want INSERT", e.imePrevMode)
	}
	typeKeys(e, "nihongo")
	esc(e)
	if e.Mode() != ModeInsert || e.imeActive {
		t.Fatalf("mode = %v, active = %v, want INSERT", e.Mode(), e.imeActive)
	}
	if e.Buffer().String() != "abc" {
		t.Fatalf("buffer = %q, want abc", e.Buffer().String())
	}
}

func TestIMECandidateNavigation(t *testing.T) {
	e := NewBuffer("")
	e.toggleIME()
	typeKeys(e, "nihongo")
	first := e.imeSelected()
	e.imeNextCandidate()
	second := e.imeSelected()
	if first == second {
		t.Fatalf("candidate did not advance: %q", first)
	}
	enter(e)
	if e.Buffer().String() != second {
		t.Fatalf("buffer = %q, want %q", e.Buffer().String(), second)
	}
	e.imePrevCandidate() // no candidates left after commit; must not panic
}

func TestIMEConfiguredKeySequences(t *testing.T) {
	cfg := config.Config{Keys: map[string]map[string]string{
		"normal": {"gi": "ime"},
		"ime":    {"jj": "ime_insert_quit"},
	}}
	e := customEditor(t, "", cfg)
	typeKeys(e, "gi")
	if e.Mode() != ModeIME {
		t.Fatalf("configured binding did not open IME: mode = %v", e.Mode())
	}
	typeKeys(e, "nihongojj")
	if e.Buffer().String() != "日本語" {
		t.Fatalf("buffer = %q, want 日本語", e.Buffer().String())
	}
	if e.Mode() != ModeNormal {
		t.Fatalf("mode = %v, want NORMAL", e.Mode())
	}
}

func TestIMEExternalJISYO(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	cfgDir := filepath.Join(dir, "kz")
	if err := os.MkdirAll(cfgDir, 0o755); err != nil {
		t.Fatal(err)
	}
	jisyo := ";; comment\nかんじ /漢字;感じ;/\nにほんご /日本語;日本語;/\n"
	if err := os.WriteFile(filepath.Join(cfgDir, "SKK-JISYO"), []byte(jisyo), 0o644); err != nil {
		t.Fatal(err)
	}
	e := NewBuffer("")
	e.openIME()
	typeKeys(e, "kanji")
	if got := e.imeCandidates; len(got) < 2 || got[0] != "漢字" || got[1] != "感じ" {
		t.Fatalf("JISYO candidates = %v, want [漢字 感じ ...]", got)
	}
}
