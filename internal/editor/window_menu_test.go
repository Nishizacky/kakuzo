package editor

import (
	"fmt"
	"strings"
	"testing"

	"kz/internal/term"
	"kz/internal/ui"
)

// activeWinIndex returns the 1-based position of the active window in e.wins,
// matching the [i/n] indicator in the status line.
func activeWinIndex(e *Editor) int { return e.indexOfWindow(e.activeWin) + 1 }

func sendWin(e *Editor, keys string) {
	e.HandleKey(ctrl('w'))
	typeKeys(e, keys)
}

func viewActivePane(v ui.View) int {
	for i, p := range v.Panes {
		if p.Active {
			return i + 1
		}
	}
	return -1
}

// Every Ctrl-w menu binding: split creation, cycling with w, closing, and
// cancelling. The active frame highlight must follow the active window.
func TestCtrlWMenuSplitsCycleAndClose(t *testing.T) {
	size := term.Size{Cols: 80, Rows: 24}
	e := NewBuffer("a\nb")
	if viewActivePane(e.View(size)) != -1 {
		t.Fatal("single window should not produce framed panes")
	}

	// w with only one window reports an error and keeps focus.
	sendWin(e, "w")
	if activeWinIndex(e) != 1 || !strings.Contains(e.message, "no window") {
		t.Fatalf("Ctrl-w w with one window: active=%d msg=%q", activeWinIndex(e), e.message)
	}

	// v = vertical split of the current buffer; the new window becomes active.
	sendWin(e, "v")
	if len(e.wins) != 2 || e.root.split != 'v' || activeWinIndex(e) != 2 {
		t.Fatalf("Ctrl-w v: wins=%d split=%q active=%d", len(e.wins), e.root.split, activeWinIndex(e))
	}
	if got := viewActivePane(e.View(size)); got != 2 {
		t.Fatalf("active framed pane = %d, want 2", got)
	}

	// w cycles through windows in both directions around the ring.
	for _, want := range []int{1, 2, 1} {
		sendWin(e, "w")
		if activeWinIndex(e) != want || viewActivePane(e.View(size)) != want {
			t.Fatalf("Ctrl-w w: active=%d pane=%d, want %d", activeWinIndex(e), viewActivePane(e.View(size)), want)
		}
	}

	// s = horizontal (stacked) split of the current buffer.
	sendWin(e, "s")
	if len(e.wins) != 3 || activeWinIndex(e) != 3 {
		t.Fatalf("Ctrl-w s: wins=%d active=%d", len(e.wins), activeWinIndex(e))
	}
	// w visits every window once in tree order and returns to the start.
	order := leaves(e.root)
	pos := 0
	for i, w := range order {
		if w == e.activeWin {
			pos = i
		}
	}
	for i := range order {
		pos = (pos + 1) % len(order)
		sendWin(e, "w")
		want := order[pos]
		if e.activeWin != want {
			t.Fatalf("Ctrl-w w step %d: active=%d, want %d",
				i, activeWinIndex(e), e.indexOfWindow(want)+1)
		}
	}

	// o is no longer a window-menu command; only q closes windows.
	sendWin(e, "o")
	if len(e.wins) != 3 || !strings.Contains(e.message, "unknown Ctrl-w") {
		t.Fatalf("Ctrl-w o: wins=%d msg=%q", len(e.wins), e.message)
	}
	for len(e.wins) > 1 {
		sendWin(e, "q")
	}
	if len(e.wins) != 1 || e.root.split != 0 {
		t.Fatalf("Ctrl-w q down to one window: wins=%d split=%q", len(e.wins), e.root.split)
	}

	// s and v split the current buffer into a new window.
	sendWin(e, "s")
	if len(e.wins) != 2 || e.root.split != 'h' || e.wins[1].buf != e.wins[0].buf {
		t.Fatalf("Ctrl-w s: wins=%d split=%q", len(e.wins), e.root.split)
	}
	sendWin(e, "q")
	if len(e.wins) != 1 {
		t.Fatalf("Ctrl-w q: wins=%d, want 1", len(e.wins))
	}
	sendWin(e, "v")
	if len(e.wins) != 2 || e.root.split != 'v' {
		t.Fatalf("Ctrl-w v: wins=%d split=%q", len(e.wins), e.root.split)
	}

	// Esc cancels the menu; an unknown key ends it with an error.
	e.HandleKey(ctrl('w'))
	if !e.winPending {
		t.Fatal("Ctrl-w did not enter the window menu")
	}
	esc(e)
	if e.winPending || len(e.wins) != 2 || activeWinIndex(e) != 2 {
		t.Fatalf("Esc in window menu: pending=%v wins=%d active=%d", e.winPending, len(e.wins), activeWinIndex(e))
	}
	sendWin(e, "z")
	if e.winPending || !strings.Contains(e.message, "unknown Ctrl-w") {
		t.Fatalf("unknown Ctrl-w key: pending=%v msg=%q", e.winPending, e.message)
	}
	// Only one key is consumed after Ctrl-w: n is an error, so the following
	// v is not swallowed by a two-key chord and reaches visual mode.
	sendWin(e, "nv")
	if e.winPending || !strings.Contains(e.message, "unknown Ctrl-w") {
		t.Fatalf("Ctrl-w n left a pending chord: pending=%v msg=%q", e.winPending, e.message)
	}
	if e.mode != ModeVisual || len(e.wins) != 2 {
		t.Fatalf("after Ctrl-w n v: mode=%v wins=%d, want VISUAL/2", e.mode, len(e.wins))
	}
}

// Directional focus movement must only pick a window on the requested side
// and never wrap to the opposite side when there is none.
func TestCtrlWDirectionalNavigation(t *testing.T) {
	size := term.Size{Cols: 80, Rows: 24}
	run := func(e *Editor, label string, cases []struct{ from int; key rune; want int }) {
		t.Helper()
		for _, tc := range cases {
			for activeWinIndex(e) != tc.from {
				sendWin(e, "w")
			}
			sendWin(e, string(tc.key))
			if got := activeWinIndex(e); got != tc.want {
				t.Errorf("%s: from %d Ctrl-w %c = %d, want %d",
					label, tc.from, tc.key, got, tc.want)
			}
			if got := viewActivePane(e.View(size)); got != tc.want {
				t.Errorf("%s: framed active pane after Ctrl-w %c = %d, want %d",
					label, tc.key, got, tc.want)
			}
		}
	}

	// Vertical split: 1 left | 2 right.
	e := NewBuffer("a\nb")
	sendWin(e, "v")
	run(e, "vertical", []struct{ from int; key rune; want int }{
		{2, 'h', 1}, // left from 2 -> 1
		{1, 'h', 1}, // no window left of 1
		{1, 'l', 2}, // right from 1 -> 2
		{2, 'l', 2}, // no window right of 2
		{1, 'j', 1}, // no window below 1
		{1, 'k', 1}, // no window above 1
	})

	// Horizontal split: 1 top / 2 bottom.
	e = NewBuffer("a\nb")
	sendWin(e, "s")
	run(e, "horizontal", []struct{ from int; key rune; want int }{
		{2, 'k', 1}, // up from 2 -> 1
		{1, 'k', 1}, // no window above 1
		{1, 'j', 2}, // down from 1 -> 2
		{2, 'j', 2}, // no window below 2
		{1, 'h', 1}, // no window left of 1
		{1, 'l', 1}, // no window right of 1
	})

	// 3 windows: 1 left full height | (2 top / 3 bottom) on the right.
	e = NewBuffer("a\nb")
	sendWin(e, "v")
	sendWin(e, "s")
	run(e, "3-window", []struct{ from int; key rune; want int }{
		{3, 'k', 2}, // up within right column
		{3, 'j', 3}, // no window below
		{3, 'h', 1}, // left column
		{3, 'l', 3}, // no window right
		{2, 'j', 3}, // down within right column
		{2, 'k', 2}, // no window above
		{2, 'h', 1}, // left column
		{2, 'l', 2}, // no window right
		{1, 'l', 2}, // right into top-right
		{1, 'h', 1}, // no window left
		{1, 'j', 1}, // no window below the full-height left column
		{1, 'k', 1}, // no window above
	})

	// 2x2 grid: 1 top-left, 3 bottom-left, 2 top-right, 4 bottom-right.
	e = NewBuffer("a\nb")
	sendWin(e, "v") // 1 | 2
	sendWin(e, "h")  // focus 1
	sendWin(e, "s") // split 1 -> 1 top-left, 3 bottom-left
	sendWin(e, "w")  // focus 2 (right column)
	sendWin(e, "s") // split 2 -> 2 top-right, 4 bottom-right
	run(e, "2x2", []struct{ from int; key rune; want int }{
		{3, 'l', 4}, // bottom-left -> bottom-right (row-aligned)
		{3, 'k', 1}, // bottom-left -> top-left
		{3, 'j', 3}, // no window below
		{3, 'h', 3}, // no window left
		{1, 'l', 2}, // top-left -> top-right (row-aligned)
		{1, 'j', 3}, // top-left -> bottom-left
		{1, 'k', 1}, // no window above
		{2, 'h', 1}, // top-right -> top-left
		{2, 'j', 4}, // top-right -> bottom-right
		{2, 'k', 2}, // no window above
		{4, 'h', 3}, // bottom-right -> bottom-left
		{4, 'k', 2}, // bottom-right -> top-right
		{4, 'j', 4}, // no window below
		{4, 'l', 4}, // no window right
	})
}

// Ctrl-w H/J/K/L swap the focused window in that direction; Ctrl-w t
// transposes the focused split.
func TestCtrlWSwapAndTranspose(t *testing.T) {
	e := NewBuffer("a\nb")
	sendWin(e, "v") // 1 left, 2 right (active)
	sendWin(e, "H")  // swap active left
	if e.root.a.win != e.activeWin || e.root.b.win != e.wins[0] {
		t.Fatal("Ctrl-w H did not swap the active window left")
	}
	sendWin(e, "L") // swap back right
	if e.root.a.win != e.wins[0] || e.root.b.win != e.activeWin {
		t.Fatal("Ctrl-w L did not swap the active window right")
	}
	sendWin(e, "t")
	if e.root.split != 'h' {
		t.Fatalf("Ctrl-w t split = %q, want h", e.root.split)
	}
	sendWin(e, "t")
	if e.root.split != 'v' {
		t.Fatalf("second Ctrl-w t split = %q, want v", e.root.split)
	}

	e = NewBuffer("a\nb")
	sendWin(e, "s") // 1 top, 2 bottom (active)
	sendWin(e, "K")  // swap active up
	if e.root.a.win != e.activeWin || e.root.b.win != e.wins[0] {
		t.Fatal("Ctrl-w K did not swap the active window up")
	}
	sendWin(e, "J") // swap back down
	if e.root.a.win != e.wins[0] || e.root.b.win != e.activeWin {
		t.Fatal("Ctrl-w J did not swap the active window down")
	}
}

// The Helix view actions exposed to config bindings share the same direction
// logic as the Ctrl-w menu.
func TestViewNavigationAndSwapActions(t *testing.T) {
	e := NewBuffer("a\nb")
	e.runAction("vsplit") // 1 left, 2 right (active)
	e.runAction("jump_view_left")
	if activeWinIndex(e) != 1 {
		t.Fatalf("jump_view_left: active=%d, want 1", activeWinIndex(e))
	}
	e.runAction("jump_view_left")
	if activeWinIndex(e) != 1 {
		t.Fatal("jump_view_left wrapped to the opposite side")
	}
	e.runAction("jump_view_right")
	if activeWinIndex(e) != 2 {
		t.Fatalf("jump_view_right: active=%d, want 2", activeWinIndex(e))
	}
	e.runAction("swap_view_left")
	if e.root.a.win != e.activeWin {
		t.Fatal("swap_view_left did not swap the active window left")
	}
	e.runAction("swap_view_right")
	if e.root.b.win != e.activeWin {
		t.Fatal("swap_view_right did not swap the active window right")
	}
	e.runAction("jump_view_up")
	if activeWinIndex(e) != 2 {
		t.Fatal("jump_view_up wrapped across a vertical split")
	}
	e.runAction("transpose_view")
	if e.root.split != 'h' {
		t.Fatalf("transpose_view split = %q, want h", e.root.split)
	}
	e.runAction("jump_view_down")
	if activeWinIndex(e) != 2 {
		t.Fatalf("jump_view_down from bottom wrapped: active=%d, want 2", activeWinIndex(e))
	}
	e.runAction("jump_view_up")
	if activeWinIndex(e) != 1 {
		t.Fatalf("jump_view_up: active=%d, want 1", activeWinIndex(e))
	}
	e.runAction("jump_view_down")
	if activeWinIndex(e) != 2 {
		t.Fatalf("jump_view_down: active=%d, want 2", activeWinIndex(e))
	}
	e.runAction("swap_view_up")
	if e.root.a.win != e.activeWin {
		t.Fatal("swap_view_up did not swap the active window up")
	}
	e.runAction("swap_view_down")
	if e.root.b.win != e.activeWin {
		t.Fatal("swap_view_down did not swap the active window down")
	}
}

// ansiRow extracts the visible text of a 1-based ANSI row from a rendered frame.
func ansiRow(out string, rowNum int) string {
	marker := fmt.Sprintf("\x1b[%d;1H", rowNum)
	start := strings.Index(out, marker)
	if start < 0 {
		return ""
	}
	seg := out[start+len(marker):]
	if end := strings.Index(seg, "\x1b[K"); end >= 0 {
		seg = seg[:end]
	}
	var plain strings.Builder
	for i := 0; i < len(seg); {
		if seg[i] == '\x1b' && i+1 < len(seg) && seg[i+1] == '[' {
			j := i + 2
			for j < len(seg) && !((seg[j] >= 'A' && seg[j] <= 'Z') || (seg[j] >= 'a' && seg[j] <= 'z')) {
				j++
			}
			if j < len(seg) {
				j++
			}
			i = j
			continue
		}
		plain.WriteByte(seg[i])
		i++
	}
	return plain.String()
}

// Ctrl-w v splits vertically in every mode except insert (where Ctrl-w is
// delete-word-backward); v must never be swallowed by visual mode.
func TestCtrlWVerticalSplitFromAllModes(t *testing.T) {
	size := term.Size{Cols: 80, Rows: 24}
	for _, tc := range []struct {
		name  string
		setup func(*Editor)
	}{
		{"normal", func(e *Editor) {}},
		{"visual", func(e *Editor) { press(e, 'v') }},
		{"command", func(e *Editor) { press(e, ':') }},
		{"view", func(e *Editor) { press(e, 'z') }},
		{"match", func(e *Editor) { press(e, 'm') }},
		{"help", func(e *Editor) { e.HandleKey(term.Key{Type: term.KeyF1}) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := NewBuffer("alpha\nbeta")
			tc.setup(e)
			before := e.mode
			e.HandleKey(ctrl('w'))
			press(e, 'v')
			if len(e.wins) != 2 || e.root.split != 'v' || e.mode != before || e.winPending {
				t.Fatalf("Ctrl-w v: wins=%d split=%c mode=%v (want %v) pending=%v",
					len(e.wins), e.root.split, e.mode, before, e.winPending)
			}
			var b strings.Builder
			r := ui.NewRenderer(&b)
			defer r.Close()
			if err := e.Render(r, size); err != nil {
				t.Fatal(err)
			}
			row := []rune(ansiRow(b.String(), 2))
			if len(row) != size.Cols {
				t.Fatalf("rendered row width = %d, want %d: %q", len(row), size.Cols, string(row))
			}
			// Left pane: frame 0, gutter separator 3, right frame 39.
			// Right pane: frame 40, gutter separator 43, right frame 79.
			for _, c := range []struct {
				col  int
				want rune
			}{
				{0, '│'}, {3, '│'}, {39, '│'},
				{40, '║'}, {43, '│'}, {79, '║'},
			} {
				if row[c.col] != c.want {
					t.Errorf("rendered col %d = %q, want %q (row=%q)", c.col, row[c.col], c.want, string(row))
				}
			}
		})
	}
}
