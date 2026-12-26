package editor

import (
	"strconv"
	"strings"
	"testing"

	"kz/internal/term"
	"kz/internal/ui"
)

// Split windows draw a frame per pane; the active pane's frame is highlighted
// with a bold double-line border and a numbered title.
func TestSplitWindowFramesAndActiveHighlight(t *testing.T) {
	e := NewBuffer("alpha\nbeta")
	size := term.Size{Cols: 80, Rows: 24}
	e.HandleKey(ctrl('w'))
	press(e, 'v')
	if len(e.wins) != 2 {
		t.Fatalf("windows = %d, want 2", len(e.wins))
	}

	v := e.View(size)
	if len(v.Panes) != 2 {
		t.Fatalf("panes = %d, want 2", len(v.Panes))
	}
	var active, inactive int
	for i, p := range v.Panes {
		if !p.Frame {
			t.Errorf("pane %d: Frame = false, want true", i)
		}
		if !strings.HasPrefix(p.Title, strconv.Itoa(i+1)+" ") {
			t.Errorf("pane %d title = %q, want numbered title", i, p.Title)
		}
		// Frames live in the one-cell ring around each content rect.
		if p.Rect.X < 1 || p.Rect.Y < 1 ||
			p.Rect.X+p.Rect.W >= size.Cols ||
			p.Rect.Y+p.Rect.H >= size.Rows-2 {
			t.Errorf("pane %d rect %+v has no room for its frame", i, p.Rect)
		}
		if p.Active {
			active++
		} else {
			inactive++
		}
	}
	if active != 1 || inactive != 1 {
		t.Fatalf("active/inactive panes = %d/%d, want 1/1", active, inactive)
	}
	// Adjacent vertical split frames must not share a cell.
	if v.Panes[0].Rect.X+v.Panes[0].Rect.W+1 != v.Panes[1].Rect.X-1 {
		t.Errorf("vertical split frames overlap or leave a gap: %+v, %+v",
			v.Panes[0].Rect, v.Panes[1].Rect)
	}

	var buf strings.Builder
	r := ui.NewRenderer(&buf)
	defer r.Close()
	if err := e.Render(r, size); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	if !strings.Contains(out, "╔") || !strings.Contains(out, "║") {
		t.Errorf("active double-line frame missing from output: %q", out)
	}
	if !strings.Contains(out, "┌") || !strings.Contains(out, "│") {
		t.Errorf("inactive single-line frame missing from output: %q", out)
	}

	// Switching the active window moves the frame highlight.
	firstActive := -1
	for i, p := range v.Panes {
		if p.Active {
			firstActive = i
		}
	}
	e.HandleKey(ctrl('w'))
	press(e, 'w')
	v = e.View(size)
	for i, p := range v.Panes {
		if p.Active != (i != firstActive) {
			t.Errorf("after window switch: pane %d active = %v, want %v",
				i, p.Active, i != firstActive)
		}
	}
}

func TestTinyTerminalFallsBackWithoutFrames(t *testing.T) {
	e := NewBuffer("a\nb")
	e.HandleKey(ctrl('w'))
	press(e, 's')
	v := e.View(term.Size{Cols: 12, Rows: 6})
	for i, p := range v.Panes {
		if p.Frame {
			t.Errorf("pane %d framed on a tiny terminal", i)
		}
	}
}
