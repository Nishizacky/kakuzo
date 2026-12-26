// Package term provides raw terminal I/O using only the Go standard library.
// All platforms share the same key decoder and ANSI output; the platform files
// only handle raw mode, terminal size, and restoring the terminal state.
package term

import (
	"fmt"
	"io"
	"os"
	"sync"
	"time"
)

// Size is the terminal dimensions in character cells.
type Size struct {
	Cols int
	Rows int
}

// readResult is one chunk delivered by the background reader. A chunk may
// carry both bytes and an error (a final read can do both); the bytes are
// consumed before the error is reported.
type readResult struct {
	data []byte
	err  error
}

// Terminal owns the raw-mode terminal handle and the input key decoder.
type Terminal struct {
	in     *os.File
	out    *os.File
	state  termState
	parser Parser

	reads    chan readResult
	readOnce sync.Once
	readErr  error
}

// Open puts stdin into raw mode and enables ANSI output.
func Open() (*Terminal, error) {
	t := &Terminal{
		in:    os.Stdin,
		out:   os.Stdout,
		reads: make(chan readResult, 1),
	}
	if err := t.enableRaw(); err != nil {
		return nil, err
	}
	return t, nil
}

// SetAltEsc configures ESC + printable rune decoding (opt-in Alt handling).
func (t *Terminal) SetAltEsc(v bool) { t.parser.SetAltEsc(v) }

// Close restores the terminal state.
func (t *Terminal) Close() error {
	return t.disableRaw()
}

// FallbackSize is used when the terminal does not report its dimensions
// (e.g. a serial console or a PTY created without winsize).
var FallbackSize = Size{Cols: 80, Rows: 24}

// Size returns the current terminal size, falling back to FallbackSize when
// the terminal cannot report one.
func (t *Terminal) Size() (Size, error) {
	sz, err := termSize(t.out.Fd())
	if err != nil || !sz.Valid() {
		return FallbackSize, nil
	}
	return sz, nil
}

// startReader launches the single goroutine that reads raw input. Reads are
// handed to ReadKey over a channel so the escape-sequence grace period can be
// driven by select + time.Timer: os.File.SetReadDeadline is not supported on
// ttys (e.g. macOS PTYs), so a blocking Read cannot be timed out in place.
func (t *Terminal) startReader() {
	t.readOnce.Do(func() {
		go func() {
			buf := make([]byte, 256)
			for {
				n, err := t.in.Read(buf)
				if n > 0 {
					data := make([]byte, n)
					copy(data, buf[:n])
					t.reads <- readResult{data: data}
				}
				if err != nil {
					t.reads <- readResult{err: err}
					return
				}
			}
		}()
	})
}

// ReadKey reads and decodes the next key press. It returns io.EOF when input ends.
func (t *Terminal) ReadKey() (Key, error) {
	t.startReader()
	for {
		if k, ok := t.parser.Poll(); ok {
			return k, nil
		}
		if t.readErr != nil {
			// Resolve a trailing escape before reporting the read error, so a
			// final lone ESC still produces a key press.
			if t.parser.NeedsMore() {
				t.parser.FlushEscape()
				if k, ok := t.parser.Poll(); ok {
					return k, nil
				}
			}
			err := t.readErr
			t.readErr = nil
			return Key{}, err
		}

		// Escape sequences can arrive in separate reads. Once a partial
		// sequence is buffered, give the rest a short grace period before
		// treating the leading ESC as a key of its own. Without this deadline
		// fallback a lone ESC would linger until the next key arrived, and two
		// ESC presses would decode together as Alt+Esc instead of two exits.
		var timer *time.Timer
		var timeout <-chan time.Time
		if t.parser.NeedsMore() {
			timer = time.NewTimer(25 * time.Millisecond)
			timeout = timer.C
		}

		select {
		case r := <-t.reads:
			if len(r.data) > 0 {
				t.parser.Feed(r.data)
			}
			if r.err != nil {
				t.readErr = r.err
			}
			if k, ok := t.parser.Poll(); ok {
				if timer != nil {
					timer.Stop()
				}
				return k, nil
			}
		case <-timeout:
			t.parser.FlushEscape()
			if k, ok := t.parser.Poll(); ok {
				return k, nil
			}
		}
		if timer != nil {
			timer.Stop()
		}
	}
}

// Write implements io.Writer for terminal output.
func (t *Terminal) Write(p []byte) (int, error) {
	return t.out.Write(p)
}

// WriteString writes raw bytes to the terminal.
func (t *Terminal) WriteString(s string) error {
	_, err := io.WriteString(t.out, s)
	return err
}

// EnterAltScreen switches to the alternate screen buffer, hides the cursor,
// and enables bracketed paste so pasted text cannot trigger key bindings.
func (t *Terminal) EnterAltScreen() error {
	return t.WriteString("\x1b[?1049h\x1b[?25l\x1b[?2004h\x1b[2J\x1b[H")
}

// LeaveAltScreen restores the main screen and shows the cursor.
func (t *Terminal) LeaveAltScreen() error {
	return t.WriteString("\x1b[0m\x1b[?2004l\x1b[?25h\x1b[?1049l")
}

func (s Size) Valid() bool { return s.Cols > 0 && s.Rows > 0 }

func (s Size) String() string { return fmt.Sprintf("%dx%d", s.Cols, s.Rows) }
