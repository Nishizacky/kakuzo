// Package term provides raw terminal I/O using only the Go standard library.
// All platforms share the same key decoder and ANSI output; the platform files
// only handle raw mode, terminal size, and restoring the terminal state.
package term

import (
	"fmt"
	"io"
	"os"
	"time"
)

// Size is the terminal dimensions in character cells.
type Size struct {
	Cols int
	Rows int
}

// Terminal owns the raw-mode terminal handle and the input key decoder.
type Terminal struct {
	in     *os.File
	out    *os.File
	state  termState
	parser Parser
}

// Open puts stdin into raw mode and enables ANSI output.
func Open() (*Terminal, error) {
	t := &Terminal{in: os.Stdin, out: os.Stdout}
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

// Size returns the current terminal size.
func (t *Terminal) Size() (Size, error) {
	return termSize(t.out.Fd())
}

// ReadKey reads and decodes the next key press. It returns io.EOF when input ends.
func (t *Terminal) ReadKey() (Key, error) {
	for {
		if k, ok := t.parser.Poll(); ok {
			return k, nil
		}
		var deadline time.Time
		if t.parser.NeedsMore() {
			// Escape sequences can arrive in separate reads; don't stall.
			deadline = time.Now().Add(25 * time.Millisecond)
		}
		_ = t.setReadDeadline(deadline)
		chunk := make([]byte, 256)
		n, err := t.in.Read(chunk)
		_ = t.setReadDeadline(time.Time{})
		if n > 0 {
			t.parser.Feed(chunk[:n])
			if k, ok := t.parser.Poll(); ok {
				return k, nil
			}
		}
		if err != nil {
			if isTimeout(err) {
				t.parser.FlushEscape()
				if k, ok := t.parser.Poll(); ok {
					return k, nil
				}
				continue
			}
			return Key{}, err
		}
	}
}

func (t *Terminal) setReadDeadline(d time.Time) error {
	// SetReadDeadline works on Unix ttys; on Windows console handles it returns
	// an error, which is harmless because Read blocks until input arrives.
	return t.in.SetReadDeadline(d)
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

// EnterAltScreen switches to the alternate screen buffer and hides the cursor.
func (t *Terminal) EnterAltScreen() error {
	return t.WriteString("\x1b[?1049h\x1b[?25l\x1b[2J\x1b[H")
}

// LeaveAltScreen restores the main screen and shows the cursor.
func (t *Terminal) LeaveAltScreen() error {
	return t.WriteString("\x1b[0m\x1b[?25h\x1b[?1049l")
}

func (s Size) Valid() bool { return s.Cols > 0 && s.Rows > 0 }

func (s Size) String() string { return fmt.Sprintf("%dx%d", s.Cols, s.Rows) }
