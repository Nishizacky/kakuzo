package buffer

import (
	"math/rand"
	"testing"
	"unicode/utf8"
)

func TestGapBufferRandomEdits(t *testing.T) {
	rng := rand.New(rand.NewSource(42))
	b := New("hello\nworld\n")
	ref := "hello\nworld\n"
	alphabet := []rune("abc\né中😀 X")

	for i := 0; i < 500; i++ {
		// Pick valid rune boundaries in ref.
		boundaries := []int{0}
		for p := 0; p < len(ref); {
			_, sz := utf8.DecodeRuneInString(ref[p:])
			p += sz
			boundaries = append(boundaries, p)
		}
		a := rng.Intn(len(boundaries))
		c := rng.Intn(len(boundaries))
		if a > c {
			a, c = c, a
		}
		start, end := boundaries[a], boundaries[c]
		ins := make([]rune, rng.Intn(6))
		for j := range ins {
			ins[j] = alphabet[rng.Intn(len(alphabet))]
		}
		text := string(ins)

		b.Apply([]Edit{{Start: start, End: end, Text: text}}, false)
		ref = ref[:start] + text + ref[end:]
		if b.String() != ref {
			t.Fatalf("step %d edit [%d,%d)=%q: got %q, want %q", i, start, end, text, b.String(), ref)
		}
		if b.Len() != len(ref) {
			t.Fatalf("step %d len: got %d, want %d", i, b.Len(), len(ref))
		}
		checkLines(t, b)
	}
}

func TestUndoMultiEditWithChangingLengths(t *testing.T) {
	b := New("a  b   c")
	b.Apply([]Edit{
		{Start: 1, End: 3, Text: " "},
		{Start: 4, End: 7, Text: " "},
	}, false)
	if got := b.String(); got != "a b c" {
		t.Fatalf("apply = %q", got)
	}
	b.Undo()
	if got := b.String(); got != "a  b   c" {
		t.Fatalf("undo = %q", got)
	}
	b.Redo()
	if got := b.String(); got != "a b c" {
		t.Fatalf("redo = %q", got)
	}
}

func checkLines(t *testing.T, b *Buffer) {
	t.Helper()
	s := b.String()
	want := 0
	for i := 0; i < len(s); i++ {
		if s[i] == '\n' {
			want++
		}
	}
	want++
	if b.LineCount() != want {
		t.Fatalf("LineCount=%d want %d for %q", b.LineCount(), want, s)
	}
	for line := 0; line < want; line++ {
		start, col := b.LineCol(b.LineStart(line))
		if start != line || col != 0 {
			t.Fatalf("LineCol(LineStart(%d)) = %d,%d", line, start, col)
		}
		if b.Pos(line, 0) != b.LineStart(line) {
			t.Fatalf("Pos(%d,0) != LineStart(%d)", line, line)
		}
	}
}

func TestLineColAndUTF16(t *testing.T) {
	b := New("abc😀d\n中x")
	line, col := b.LineCol(b.Pos(0, 4)) // after emoji
	if line != 0 || col != 4 {
		t.Fatalf("got line=%d col=%d", line, col)
	}
	if got := b.UTF16Col(b.Pos(0, 4)); got != 5 { // 'a','b','c' + surrogate pair
		t.Fatalf("UTF16Col=%d want 5", got)
	}
	if got := b.PosFromUTF16(0, 5); got != b.Pos(0, 4) {
		t.Fatalf("PosFromUTF16=%d", got)
	}
	if got := b.PosFromUTF16(1, 2); got != b.Len() {
		t.Fatalf("PosFromUTF16(1,2)=%d want %d", got, b.Len())
	}
	if b.LineContent(1) != "中x" {
		t.Fatalf("LineContent(1)=%q", b.LineContent(1))
	}
}

func TestUndoRedoAndCoalescing(t *testing.T) {
	b := New("")
	b.Apply([]Edit{{Start: 0, End: 0, Text: "a"}}, true)
	b.Apply([]Edit{{Start: 1, End: 1, Text: "b"}}, true)
	b.Apply([]Edit{{Start: 2, End: 2, Text: "c"}}, false)
	if b.String() != "abc" {
		t.Fatalf("got %q", b.String())
	}
	if _, ok := b.Undo(); !ok || b.String() != "ab" {
		t.Fatalf("undo 1: %q", b.String())
	}
	if _, ok := b.Undo(); !ok || b.String() != "" {
		t.Fatalf("undo coalesced insert: %q", b.String())
	}
	if _, ok := b.Redo(); !ok || b.String() != "ab" {
		t.Fatalf("redo 1: %q", b.String())
	}
	if _, ok := b.Redo(); !ok || b.String() != "abc" {
		t.Fatalf("redo 2: %q", b.String())
	}
}

func TestWordMotions(t *testing.T) {
	b := New("foo bar-baz  42")
	cases := []struct {
		name string
		fn   func(int, bool) int
		pos  int
		big  bool
		want int
	}{
		{"w from start", b.NextWord, 0, false, 4},
		{"w from inside", b.NextWord, 1, false, 4},
		{"w punct", b.NextWord, 4, false, 7},
		{"W word", b.NextWord, 4, true, 13},
		{"b from bar", b.PrevWord, 4, false, 0},
		{"b from inside", b.PrevWord, 6, false, 4},
		{"e from start", b.EndWord, 0, false, 3},
		{"e from space", b.EndWord, 3, false, 7},
		{"E from bar", b.EndWord, 4, true, 11},
	}
	for _, tc := range cases {
		if got := tc.fn(tc.pos, tc.big); got != tc.want {
			t.Errorf("%s: got %d want %d", tc.name, got, tc.want)
		}
	}
}
