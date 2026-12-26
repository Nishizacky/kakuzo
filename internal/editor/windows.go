package editor

import (
	"strconv"

	"kz/internal/buffer"
	"kz/internal/selection"
	"kz/internal/ui"
)

// Window holds the per-view state that is independent of the buffer's text.
type Window struct {
	buf        *buffer.Buffer
	sels       selection.SelectionSet
	scroll     int
	desiredCol int
}

type winNode struct {
	split byte // 0 (leaf), 'v' (side by side) or 'h' (stacked)
	a, b  *winNode
	win   *Window
}

func newWindow(b *buffer.Buffer) *Window {
	return &Window{buf: b, sels: selection.New(0, 0)}
}

func (e *Editor) indexOfWindow(w *Window) int {
	for i, x := range e.wins {
		if x == w {
			return i
		}
	}
	return 0
}

func (e *Editor) initWindows() {
	w := &Window{buf: e.buf, sels: e.sels, scroll: e.scroll, desiredCol: e.desiredCol}
	e.wins = []*Window{w}
	e.activeWin = w
	e.root = &winNode{win: w}
}

// saveActiveWindow copies the editor's active-window state back into its slot.
func (e *Editor) saveActiveWindow() {
	if e.activeWin == nil {
		return
	}
	e.activeWin.buf = e.buf
	e.activeWin.sels = e.sels
	e.activeWin.scroll = e.scroll
	e.activeWin.desiredCol = e.desiredCol
}

func (e *Editor) loadWindow(w *Window) {
	if w == nil || w == e.activeWin {
		return
	}
	e.saveActiveWindow()
	e.buf = w.buf
	e.sels = w.sels
	e.scroll = w.scroll
	e.desiredCol = w.desiredCol
	e.activeWin = w
	e.bufferIndex(w.buf)
	e.stopLSP()
	e.startLSP()
}

func leafFirst(n *winNode) *Window {
	if n == nil {
		return nil
	}
	if n.win != nil {
		return n.win
	}
	if w := leafFirst(n.a); w != nil {
		return w
	}
	return leafFirst(n.b)
}

func leaves(n *winNode) []*Window {
	if n == nil {
		return nil
	}
	if n.win != nil {
		return []*Window{n.win}
	}
	return append(leaves(n.a), leaves(n.b)...)
}

func splitLeaf(n *winNode, target, added *Window, dir byte) *winNode {
	if n == nil {
		return &winNode{win: added}
	}
	if n.win != nil {
		if n.win == target {
			return &winNode{split: dir, a: n, b: &winNode{win: added}}
		}
		return n
	}
	n.a = splitLeaf(n.a, target, added, dir)
	n.b = splitLeaf(n.b, target, added, dir)
	return n
}

func removeLeaf(n *winNode, target *Window) *winNode {
	if n == nil {
		return nil
	}
	if n.win != nil {
		if n.win == target {
			return nil
		}
		return n
	}
	n.a = removeLeaf(n.a, target)
	n.b = removeLeaf(n.b, target)
	if n.a == nil {
		return n.b
	}
	if n.b == nil {
		return n.a
	}
	return n
}

// findParent returns the parent of target and whether target is the a child.
func findParent(n *winNode, target *Window) (*winNode, bool) {
	if n == nil || n.win != nil {
		return nil, false
	}
	if n.a != nil && n.a.win == target {
		return n, true
	}
	if n.b != nil && n.b.win == target {
		return n, false
	}
	if p, isA := findParent(n.a, target); p != nil {
		return p, isA
	}
	return findParent(n.b, target)
}

func (e *Editor) splitWindow(dir byte, b *buffer.Buffer) {
	e.saveActiveWindow()
	w := newWindow(b)
	e.wins = append(e.wins, w)
	e.root = splitLeaf(e.root, e.activeWin, w, dir)
	e.loadWindow(w)
	e.setMessage("split window (" + strconv.Itoa(len(e.wins)) + ")")
}

func (e *Editor) closeWindow() {
	if len(e.wins) <= 1 {
		e.setError("cannot close the last window")
		return
	}
	e.saveActiveWindow()
	target := e.activeWin
	e.root = removeLeaf(e.root, target)
	var kept []*Window
	for _, w := range e.wins {
		if w != target {
			kept = append(kept, w)
		}
	}
	e.wins = kept
	e.activeWin = nil
	e.loadWindow(leafFirst(e.root))
	e.setMessage("closed window")
}

func nextLeaf(n *winNode, cur *Window) *Window {
	items := leaves(n)
	for i, w := range items {
		if w == cur && i+1 < len(items) {
			return items[i+1]
		}
	}
	if len(items) > 0 {
		return items[0]
	}
	return nil
}

// winDir translates Ctrl-w menu keys (h/j/k/l) to canonical directions
// ('l', 'r', 'u', 'd') used by relativeLeaf and the Helix view actions.
func winDir(dir byte) byte {
	switch dir {
	case 'h':
		return 'l'
	case 'l':
		return 'r'
	case 'j':
		return 'd'
	case 'k':
		return 'u'
	default:
		return dir
	}
}

// relativeLeaf picks the window geometrically closest to cur in direction dir
// ('l', 'r', 'u', 'd'), or nil when no window lies on that side. Using the same
// bisection as layoutWindows keeps nested splits consistent with what is drawn.
func relativeLeaf(n *winNode, cur *Window, dir byte) *Window {
	if n == nil || cur == nil {
		return nil
	}
	const unit = 10000
	rects := map[*Window]ui.Rect{}
	layoutWindows(n, ui.Rect{W: unit, H: unit}, rects)
	from, ok := rects[cur]
	if !ok {
		return nil
	}
	var best *Window
	bestDist, bestOff := 0, 0
	for _, w := range leaves(n) {
		if w == cur {
			continue
		}
		r := rects[w]
		var dist, off int
		switch dir {
		case 'l':
			if r.X+r.W > from.X {
				continue
			}
			dist = from.X - (r.X + r.W)
			off = gap(r.Y, r.H, from.Y, from.H)
		case 'r':
			if r.X < from.X+from.W {
				continue
			}
			dist = r.X - (from.X + from.W)
			off = gap(r.Y, r.H, from.Y, from.H)
		case 'u':
			if r.Y+r.H > from.Y {
				continue
			}
			dist = from.Y - (r.Y + r.H)
			off = gap(r.X, r.W, from.X, from.W)
		case 'd':
			if r.Y < from.Y+from.H {
				continue
			}
			dist = r.Y - (from.Y + from.H)
			off = gap(r.X, r.W, from.X, from.W)
		default:
			return nil
		}
		if best == nil || dist < bestDist || (dist == bestDist && off < bestOff) {
			best, bestDist, bestOff = w, dist, off
		}
	}
	return best
}

// gap is the distance between two intervals along one axis, 0 when they overlap.
func gap(aPos, aSize, bPos, bSize int) int {
	if aPos+bSize <= bPos {
		return bPos - (aPos + aSize)
	}
	if bPos+bSize <= aPos {
		return aPos - (bPos + bSize)
	}
	return 0
}

func (e *Editor) moveWindow(dir byte) {
	var target *Window
	if dir == 'w' {
		target = nextLeaf(e.root, e.activeWin)
	} else {
		target = relativeLeaf(e.root, e.activeWin, dir)
	}
	if target == nil || target == e.activeWin {
		e.setError("no window in that direction")
		return
	}
	e.loadWindow(target)
}

func (e *Editor) swapWindow(dir byte) {
	var target *Window
	if dir == 't' {
		target = nextLeaf(e.root, e.activeWin)
	} else {
		target = relativeLeaf(e.root, e.activeWin, dir)
	}
	if target == nil || target == e.activeWin {
		e.setError("no window to swap with")
		return
	}
	a, b := e.activeWin, target
	p1, isA1 := findParent(e.root, a)
	p2, isA2 := findParent(e.root, b)
	if p1 == nil || p2 == nil {
		return
	}
	if isA1 {
		p1.a = &winNode{win: b}
	} else {
		p1.b = &winNode{win: b}
	}
	if isA2 {
		p2.a = &winNode{win: a}
	} else {
		p2.b = &winNode{win: a}
	}
}

func (e *Editor) transposeWindow() {
	parent, _ := findParent(e.root, e.activeWin)
	if parent == nil || parent.win != nil {
		e.setError("nothing to transpose")
		return
	}
	if parent.split == 'v' {
		parent.split = 'h'
	} else {
		parent.split = 'v'
	}
}

func (e *Editor) paneFor(w *Window, r ui.Rect, withSyntax bool) ui.Pane {
	p := ui.Pane{
		Rect: r, TopLine: w.scroll, TotalLines: w.buf.LineCount(),
		Path: displayPath(w.buf.Path()), Active: w == e.activeWin,
		Cursor: cursorStyle(e.mode),
	}
	if withSyntax {
		for i := 0; i < w.buf.LineCount(); i++ {
			p.SyntaxLines = append(p.SyntaxLines, w.buf.LineContent(i))
		}
	}
	main := w.sels.Main()
	p.CurrentLine, p.CurrentCol = w.buf.LineCol(main.Head)
	for i := 0; i < r.H; i++ {
		abs := w.scroll + i
		if abs < w.buf.LineCount() {
			p.Lines = append(p.Lines, w.buf.LineContent(abs))
			p.LineOffsets = append(p.LineOffsets, w.buf.LineStart(abs))
		}
	}
	for i, s := range w.sels.All() {
		p.Selections = append(p.Selections, ui.Range{
			Start: s.Start(), End: s.End(), Head: s.Head, Main: i == w.sels.MainIndex(),
		})
	}
	return p
}

// layoutWindows assigns each leaf its inner content rect, leaving a one-cell
// ring around every pane for its window frame. Each split therefore costs two
// cells between children: one frame edge for each side.
func layoutWindows(n *winNode, r ui.Rect, out map[*Window]ui.Rect) {
	if n == nil || r.W <= 0 || r.H <= 0 {
		return
	}
	if n.win != nil {
		out[n.win] = r
		return
	}
	if n.split == 'v' {
		left := (r.W - 2) / 2
		if left < 1 {
			return
		}
		layoutWindows(n.a, ui.Rect{X: r.X, Y: r.Y, W: left, H: r.H}, out)
		layoutWindows(n.b, ui.Rect{X: r.X + left + 2, Y: r.Y, W: r.W - left - 2, H: r.H}, out)
		return
	}
	top := (r.H - 2) / 2
	if top < 1 {
		return
	}
	layoutWindows(n.a, ui.Rect{X: r.X, Y: r.Y, W: r.W, H: top}, out)
	layoutWindows(n.b, ui.Rect{X: r.X, Y: r.Y + top + 2, W: r.W, H: r.H - top - 2}, out)
}
