package term

import (
	"os"
	"testing"
	"time"
)

type readOutcome struct {
	key Key
	err error
}

// readAsync starts one ReadKey call and reports its result on a channel.
func readAsync(tm *Terminal) <-chan readOutcome {
	ch := make(chan readOutcome, 1)
	go func() {
		k, err := tm.ReadKey()
		ch <- readOutcome{key: k, err: err}
	}()
	return ch
}

func awaitKey(t *testing.T, ch <-chan readOutcome, want Key) {
	t.Helper()
	select {
	case got := <-ch:
		if got.err != nil {
			t.Fatalf("ReadKey error: %v", got.err)
		}
		if got.key != want {
			t.Fatalf("ReadKey = %+v, want %+v", got.key, want)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("ReadKey did not return")
	}
}

func pipeTerminal(t *testing.T) (*Terminal, *os.File) {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = r.Close(); _ = w.Close() })
	return &Terminal{in: r, reads: make(chan readResult, 1)}, w
}

// A lone ESC must resolve on its own after the grace period. Reading input
// through a pipe used to rely on SetReadDeadline, which ttys do not support,
// so a single ESC lingered until the next key combined with it as Alt+Esc.
func TestReadKeyLoneEscape(t *testing.T) {
	tm, w := pipeTerminal(t)
	if _, err := w.Write([]byte("\x1b")); err != nil {
		t.Fatal(err)
	}
	awaitKey(t, readAsync(tm), Key{Type: KeyEsc})
}

// Escape sequences split across reads must still decode as one key within the
// grace period.
func TestReadKeySplitEscapeSequence(t *testing.T) {
	tm, w := pipeTerminal(t)
	ch := readAsync(tm)
	if _, err := w.Write([]byte("\x1b")); err != nil {
		t.Fatal(err)
	}
	time.Sleep(5 * time.Millisecond)
	if _, err := w.Write([]byte("[A")); err != nil {
		t.Fatal(err)
	}
	awaitKey(t, ch, Key{Type: KeyUp})
}

// Once the grace period has passed, a later key must not merge with the
// already-flushed ESC.
func TestReadKeyEscapeThenKey(t *testing.T) {
	tm, w := pipeTerminal(t)
	ch := readAsync(tm)
	if _, err := w.Write([]byte("\x1b")); err != nil {
		t.Fatal(err)
	}
	awaitKey(t, ch, Key{Type: KeyEsc})
	// The first ReadKey only returns after its 25ms grace period.
	time.Sleep(40 * time.Millisecond)
	if _, err := w.Write([]byte("a")); err != nil {
		t.Fatal(err)
	}
	awaitKey(t, readAsync(tm), Key{Type: KeyRune, Rune: 'a'})
}
