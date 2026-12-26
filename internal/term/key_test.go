package term

import (
	"testing"
)

func decodeAll(t *testing.T, data string) []Key {
	t.Helper()
	var p Parser
	p.Feed([]byte(data))
	var out []Key
	for {
		k, ok := p.Poll()
		if !ok {
			break
		}
		out = append(out, k)
	}
	if p.NeedsMore() {
		t.Fatalf("unconsumed bytes remain: %q", data)
	}
	return out
}

func TestParserKeys(t *testing.T) {
	cases := []struct {
		name string
		data string
		want []Key
	}{
		{"rune", "a", []Key{{Type: KeyRune, Rune: 'a'}}},
		{"utf8", "中", []Key{{Type: KeyRune, Rune: '中'}}},
		{"ctrl", "\x01\x0e", []Key{
			{Type: KeyRune, Rune: 'a', Mod: ModCtrl},
			{Type: KeyRune, Rune: 'n', Mod: ModCtrl},
		}},
		{"esc then rune", "\x1bq", []Key{{Type: KeyEsc}, {Type: KeyRune, Rune: 'q'}}},
		{"ss3 arrows", "\x1bOA\x1bOB\x1bOC\x1bOD", []Key{
			{Type: KeyUp}, {Type: KeyDown}, {Type: KeyRight}, {Type: KeyLeft},
		}},
		{"csi arrows", "\x1b[A\x1b[B\x1b[C\x1b[D", []Key{
			{Type: KeyUp}, {Type: KeyDown}, {Type: KeyRight}, {Type: KeyLeft},
		}},
		{"csi ctrl arrows", "\x1b[1;5C", []Key{{Type: KeyRight, Mod: ModCtrl}}},
		{"csi tilde", "\x1b[3~\x1b[5~\x1b[15~", []Key{
			{Type: KeyDelete}, {Type: KeyPgUp}, {Type: KeyF5},
		}},
		{"backspace enter tab", "\x7f\r\t", []Key{
			{Type: KeyBackspace}, {Type: KeyEnter}, {Type: KeyTab},
		}},
		{"crlf is one enter", "a\r\nb", []Key{
			{Type: KeyRune, Rune: 'a'}, {Type: KeyEnter}, {Type: KeyRune, Rune: 'b'},
		}},
		{"double esc", "\x1b\x1b", []Key{{Type: KeyEsc, Mod: ModAlt}}},
	}
	for _, tc := range cases {
		got := decodeAll(t, tc.data)
		if len(got) != len(tc.want) {
			t.Fatalf("%s: got %v, want %v", tc.name, got, tc.want)
		}
		for i := range got {
			if got[i] != tc.want[i] {
				t.Errorf("%s key %d: got %+v, want %+v", tc.name, i, got[i], tc.want[i])
			}
		}
	}
}

func TestParserAltEsc(t *testing.T) {
	// Default preserves the intentional "ESC then rune" behavior.
	var def Parser
	def.Feed([]byte("\x1bq"))
	if got := decodeAllFrom(&def); len(got) != 2 || got[0] != (Key{Type: KeyEsc}) || got[1] != (Key{Type: KeyRune, Rune: 'q'}) {
		t.Fatalf("alt_esc=false: got %v", got)
	}
	// Opt-in interprets ESC + printable rune as Alt+rune.
	var alt Parser
	alt.SetAltEsc(true)
	alt.Feed([]byte("\x1bq"))
	if got := decodeAllFrom(&alt); len(got) != 1 || got[0] != (Key{Type: KeyRune, Rune: 'q', Mod: ModAlt}) {
		t.Fatalf("alt_esc=true: got %v", got)
	}
	// Double ESC and CSI modifiers are unaffected.
	alt.Feed([]byte("\x1b\x1b\x1b[1;3C"))
	if got := decodeAllFrom(&alt); len(got) != 2 ||
		got[0] != (Key{Type: KeyEsc, Mod: ModAlt}) ||
		got[1] != (Key{Type: KeyRight, Mod: ModAlt}) {
		t.Fatalf("alt_esc=true escapes: got %v", got)
	}
	// A lone ESC still resolves to KeyEsc after a timeout.
	var lone Parser
	lone.SetAltEsc(true)
	lone.Feed([]byte("\x1b"))
	lone.FlushEscape()
	if got := decodeAllFrom(&lone); len(got) != 1 || got[0] != (Key{Type: KeyEsc}) {
		t.Fatalf("lone esc: got %v", got)
	}
	// Multi-byte runes must wait until complete.
	var multi Parser
	multi.SetAltEsc(true)
	multi.Feed([]byte("\x1b中"))
	if got := decodeAllFrom(&multi); len(got) != 1 || got[0] != (Key{Type: KeyRune, Rune: '中', Mod: ModAlt}) {
		t.Fatalf("alt_esc=true utf8: got %v", got)
	}
}

func decodeAllFrom(p *Parser) []Key {
	var out []Key
	for {
		k, ok := p.Poll()
		if !ok {
			return out
		}
		out = append(out, k)
	}
}

func TestParserIncremental(t *testing.T) {
	var p Parser
	p.Feed([]byte("\x1b"))
	if !p.NeedsMore() {
		t.Fatal("expected pending escape")
	}
	p.Feed([]byte("["))
	if !p.NeedsMore() {
		t.Fatal("expected pending CSI")
	}
	p.Feed([]byte("1;5A"))
	k, ok := p.Poll()
	if !ok || k != (Key{Type: KeyUp, Mod: ModCtrl}) {
		t.Fatalf("got %v, %v", k, ok)
	}
}

func TestFlushEscape(t *testing.T) {
	var p Parser
	p.Feed([]byte("\x1b"))
	p.FlushEscape()
	k, ok := p.Poll()
	if !ok || k != (Key{Type: KeyEsc}) {
		t.Fatalf("got %v, %v", k, ok)
	}
}

func TestParserBracketedPaste(t *testing.T) {
	var p Parser
	p.Feed([]byte("a\x1b[200~jk\x1bq日本語\nend\x1b[201~b"))
	want := []Key{
		{Type: KeyRune, Rune: 'a'},
		{Type: KeyPaste, Text: "jk\x1bq日本語\nend"},
		{Type: KeyRune, Rune: 'b'},
	}
	got := decodeAllFrom(&p)
	if len(got) != len(want) {
		t.Fatalf("got %#v, want %#v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("key %d: got %#v, want %#v", i, got[i], want[i])
		}
	}
}

func TestParserBracketedPasteSplitAcrossReads(t *testing.T) {
	var p Parser
	p.Feed([]byte("x\x1b[20"))
	p.Feed([]byte("0~hel"))
	if p.NeedsMore() {
		t.Fatal("paste payload must not leave a pending escape sequence")
	}
	p.Feed([]byte("lo\x1b[20"))
	if got := decodeAllFrom(&p); len(got) != 1 || got[0] != (Key{Type: KeyRune, Rune: 'x'}) {
		t.Fatalf("before paste end: got %#v", got)
	}
	p.Feed([]byte("1~y"))
	want := []Key{
		{Type: KeyPaste, Text: "hello"},
		{Type: KeyRune, Rune: 'y'},
	}
	got := decodeAllFrom(&p)
	if len(got) != len(want) {
		t.Fatalf("got %#v, want %#v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("key %d: got %#v, want %#v", i, got[i], want[i])
		}
	}
}
