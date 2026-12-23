package editor

import (
	"fmt"
	"path/filepath"
	"strconv"

	"kakuzo/internal/buffer"
	"kakuzo/internal/selection"
)

// ensureBuffer adds b to the open-buffer list (unless already present) and
// returns its index. Buffers are identified by pointer, then by file path.
func (e *Editor) ensureBuffer(b *buffer.Buffer) int {
	for i, x := range e.buffers {
		if x == b || (b.Path() != "" && samePath(b.Path(), x.Path())) {
			return i
		}
	}
	e.buffers = append(e.buffers, b)
	return len(e.buffers) - 1
}

func (e *Editor) bufferIndex(b *buffer.Buffer) int {
	for i, x := range e.buffers {
		if x == b {
			return i
		}
	}
	return e.ensureBuffer(b)
}

// setActiveBuffer swaps the active window's buffer. stopLSP runs before the
// swap and stale channel/diagnostics are cleared so results from the previous
// server cannot land on the new buffer.
func (e *Editor) setActiveBuffer(b *buffer.Buffer) {
	if b == e.buf && e.activeWin != nil && e.activeWin.buf == b {
		e.bufferIdx = e.bufferIndex(b)
		return
	}
	e.saveActiveWindow()
	e.stopLSP()
	e.buf = b
	if e.activeWin != nil {
		e.activeWin.buf = b
	}
	e.sels = selection.New(0, 0)
	if e.activeWin != nil {
		e.activeWin.sels = e.sels
	}
	e.scroll = 0
	e.desiredCol = 0
	e.completions = nil
	e.lspStatus = ""
	e.lspDiags = nil
	e.lspDiagList = nil
	e.lspResultCh = nil
	e.bufferIdx = e.ensureBuffer(b)
	e.setMode(ModeNormal)
	e.startLSP()
}

// switchBuffer loads the next or previous open buffer into the active window.
func (e *Editor) switchBuffer(dir int) {
	if len(e.buffers) < 2 {
		e.setError("no other buffers")
		return
	}
	e.saveActiveWindow()
	idx := (e.bufferIdx + dir + len(e.buffers)) % len(e.buffers)
	b := e.buffers[idx]
	e.setActiveBuffer(b)
	e.setMessage("buffer " + strconv.Itoa(idx+1) + "/" + strconv.Itoa(len(e.buffers)) + ": " + displayPath(b.Path()))
}

func (e *Editor) startBufferPicker() {
	items := make([]pickerItem, 0, len(e.buffers))
	for i, b := range e.buffers {
		label := displayPath(b.Path())
		if b.Dirty() {
			label += " *"
		}
		buf := b
		items = append(items, pickerItem{
			label: fmt.Sprintf("%2d  %s", i+1, label),
			action: func(ed *Editor) {
				if buf == ed.buf {
					return
				}
				ed.setActiveBuffer(buf)
				ed.setMessage("opened " + displayPath(buf.Path()))
			},
		})
	}
	e.openPicker("buffer", items)
}

func (e *Editor) startJumplistPicker() {
	items := make([]pickerItem, 0, len(e.jumps))
	for _, pos := range e.jumps {
		line, col := e.buf.LineCol(min(pos, e.buf.Len()))
		target := pos
		items = append(items, pickerItem{
			label: fmt.Sprintf("line %d col %d", line+1, col+1),
			pos:   target,
			action: func(ed *Editor) {
				ed.pushJump(ed.sels.Main().Head)
				p := min(max(target, 0), ed.buf.Len())
				ed.sels = selection.New(p, p)
				ed.syncDesiredCol()
			},
		})
	}
	if len(items) == 0 {
		e.setError("empty jumplist")
		return
	}
	e.openPicker("jumplist", items)
}

// filePickerInCurrentDirectory opens the file picker anchored at the active
// buffer's directory (or "." for an unnamed buffer).
func (e *Editor) filePickerInCurrentDirectory() {
	dir := "."
	if p := e.buf.Path(); p != "" {
		if d := filepath.Dir(p); d != "" {
			dir = d
		}
	}
	e.startFilePicker(dir)
}
