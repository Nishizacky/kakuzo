package editor

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"kz/internal/config"
	"kz/internal/term"
)

func TestParseKeySeq(t *testing.T) {
	cases := []struct {
		in   string
		want []term.Key
	}{
		{"jk", []term.Key{{Type: term.KeyRune, Rune: 'j'}, {Type: term.KeyRune, Rune: 'k'}}},
		{"<esc><c-s>", []term.Key{{Type: term.KeyEsc}, {Type: term.KeyRune, Rune: 's', Mod: term.ModCtrl}}},
		{"<c-space><enter><lt>", []term.Key{
			{Type: term.KeyRune, Rune: ' ', Mod: term.ModCtrl},
			{Type: term.KeyEnter},
			{Type: term.KeyRune, Rune: '<'},
		}},
	}
	for _, tc := range cases {
		got, ok := parseKeySeq(tc.in)
		if !ok || !reflect.DeepEqual(got, tc.want) {
			t.Errorf("parseKeySeq(%q) = %#v, %v; want %#v", tc.in, got, ok, tc.want)
		}
	}
	altCases := []struct {
		in   string
		want []term.Key
	}{
		{"<a-;>", []term.Key{{Type: term.KeyRune, Rune: ';', Mod: term.ModAlt}}},
		{"<m-x>", []term.Key{{Type: term.KeyRune, Rune: 'x', Mod: term.ModAlt}}},
		{"<a-space>", []term.Key{{Type: term.KeyRune, Rune: ' ', Mod: term.ModAlt}}},
		{"<a-`>", []term.Key{{Type: term.KeyRune, Rune: '`', Mod: term.ModAlt}}},
		{"<a-)><a-,>", []term.Key{
			{Type: term.KeyRune, Rune: ')', Mod: term.ModAlt},
			{Type: term.KeyRune, Rune: ',', Mod: term.ModAlt},
		}},
	}
	for _, tc := range altCases {
		got, ok := parseKeySeq(tc.in)
		if !ok || !reflect.DeepEqual(got, tc.want) {
			t.Errorf("parseKeySeq(%q) = %#v, %v; want %#v", tc.in, got, ok, tc.want)
		}
	}
	for _, bad := range []string{"", "<unknown>", "ab<c-", "<c-1>", "<a-xyz>", "<a->"} {
		if _, ok := parseKeySeq(bad); ok {
			t.Errorf("parseKeySeq(%q) unexpectedly succeeded", bad)
		}
	}
}

func customEditor(t *testing.T, text string, cfg config.Config) *Editor {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	return NewWithConfig(text, cfg)
}

func TestInsertJKExitsNormal(t *testing.T) {
	cfg := config.Config{Keys: map[string]map[string]string{
		"insert": {"jk": "normal"},
	}}
	e := customEditor(t, "hello", cfg)
	typeKeys(e, "ia")
	press(e, 'j')
	press(e, 'k')
	if e.Mode() != ModeNormal {
		t.Fatalf("mode = %v, want NORMAL", e.Mode())
	}
	if e.Buffer().String() != "ahello" {
		t.Fatalf("buffer = %q, want %q", e.Buffer().String(), "ahello")
	}
}

func TestInsertPendingFallsBackToTyping(t *testing.T) {
	cfg := config.Config{Keys: map[string]map[string]string{
		"insert": {"jk": "normal"},
	}}
	e := customEditor(t, "", cfg)
	// "hjkl" contains "jk": since it is a configured sequence, the prefix
	// must flush when nongraphing follow-up arrives... except here k follows j,
	// so "jk" triggers normal mode. Use a non-matching continuation first.
	typeKeys(e, "ijxjk")
	if e.Mode() != ModeNormal {
		t.Fatalf("mode = %v, want NORMAL", e.Mode())
	}
	if e.Buffer().String() != "jx" {
		t.Fatalf("buffer = %q, want %q", e.Buffer().String(), "jx")
	}
}

func TestInsertPrefixReplayAndCoalescing(t *testing.T) {
	cfg := config.Config{Keys: map[string]map[string]string{
		"insert": {"jk": "normal"},
	}}
	e := customEditor(t, "", cfg)
	typeKeys(e, "ijx")
	if e.Mode() != ModeInsert || e.Buffer().String() != "jx" {
		t.Fatalf("mode = %v, buffer = %q", e.Mode(), e.Buffer().String())
	}
	// One undo should remove both replayed "j" and "x" (coalesced typing).
	esc(e)
	press(e, 'u')
	if e.Buffer().String() != "" {
		t.Fatalf("after undo = %q", e.Buffer().String())
	}
}

func TestGlobalAndNormalBindings(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "note.txt")
	if err := os.WriteFile(path, []byte("hi"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg := config.Config{
		Keys: map[string]map[string]string{
			"*":      {"<c-s>": "save"},
			"normal": {"Q": "quit", "Z": "help"},
		},
	}
	e := customEditor(t, "hi", cfg)
	e.Buffer().SetPath(path)
	typeKeys(e, "i!")
	e.HandleKey(term.Key{Type: term.KeyRune, Rune: 's', Mod: term.ModCtrl})
	if e.Buffer().Dirty() {
		t.Fatal("save binding did not save")
	}
	esc(e)
	press(e, 'Z')
	if e.Mode() != ModeHelp {
		t.Fatalf("mode = %v, want HELP", e.Mode())
	}
	esc(e)
	press(e, 'Q')
	if !e.Quit() {
		t.Fatal("quit binding did not quit")
	}
}

func TestUnknownActionShowsError(t *testing.T) {
	cfg := config.Config{Keys: map[string]map[string]string{
		"insert": {"jk": "nope"},
	}}
	e := customEditor(t, "", cfg)
	typeKeys(e, "ijk")
	if e.Mode() != ModeInsert || e.Buffer().String() != "" {
		t.Fatalf("mode = %v, buffer = %q", e.Mode(), e.Buffer().String())
	}
	if got := e.View(term.Size{Cols: 40, Rows: 10}).Message; got != "unknown keybinding action: nope" {
		t.Fatalf("message = %q", got)
	}
}

func TestBracketedPasteBypassesBindings(t *testing.T) {
	cfg := config.Config{Keys: map[string]map[string]string{
		"insert": {"jk": "normal"},
	}}
	e := customEditor(t, "", cfg)
	press(e, 'i')
	payload := "jk\x1b日本語\r\nline2"
	e.HandleKey(term.Key{Type: term.KeyPaste, Text: payload})
	if e.Mode() != ModeInsert {
		t.Fatalf("paste triggered a binding: mode = %v", e.Mode())
	}
	if want := "jk\x1b日本語\nline2"; e.Buffer().String() != want {
		t.Fatalf("buffer = %q, want %q", e.Buffer().String(), want)
	}

	esc(e)
	press(e, ':')
	e.HandleKey(term.Key{Type: term.KeyPaste, Text: "help\r"})
	if e.cmdline != "help" {
		t.Fatalf("command line = %q, want %q", e.cmdline, "help")
	}

	e.cmdline = ""
	esc(e)
	e.startPicker()
	e.HandleKey(term.Key{Type: term.KeyPaste, Text: "main.go"})
	if e.pickerQuery != "main.go" {
		t.Fatalf("picker query = %q, want %q", e.pickerQuery, "main.go")
	}
}
