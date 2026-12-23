// Package buffer implements a gap-buffer text buffer with a line index,
// UTF-8/UTF-16 position helpers, and coalescing undo/redo.
package buffer

import (
	"os"
	"sort"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"
)

// Edit describes replacing the byte range [Start, End) with Text.
type Edit struct {
	Start int
	End   int
	Text  string
}

type undoEntry struct {
	inverse     []Edit // undo these (ascending offsets) to revert the change
	forward     []Edit // redo these to reapply the change
	coalescePos int    // >=0 if entry is an insertion ending at this offset
	Meta        any    // editor-owned metadata, e.g. selection snapshot
}

// Buffer holds text in a gap buffer: data[0:gapStart] + data[gapEnd:].
type Buffer struct {
	data      []byte
	gapStart  int
	gapEnd    int
	lines     []int // byte offset of the start of each line
	undoStack []undoEntry
	redoStack []undoEntry
	path      string
	dirty     bool
}

// New creates a buffer from content.
func New(content string) *Buffer {
	b := &Buffer{data: make([]byte, 0, 1024), lines: []int{0}}
	b.Insert(0, content)
	b.dirty = false
	b.undoStack = nil
	b.redoStack = nil
	return b
}

// Load reads a file into a buffer.
func Load(path string) (*Buffer, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	b := New(string(data))
	b.path = path
	return b, nil
}

func (b *Buffer) Path() string     { return b.path }
func (b *Buffer) SetPath(p string) { b.path = p }
func (b *Buffer) Dirty() bool      { return b.dirty }
func (b *Buffer) MarkClean()       { b.dirty = false }
func (b *Buffer) Len() int         { return len(b.data) - (b.gapEnd - b.gapStart) }
func (b *Buffer) gapLen() int      { return b.gapEnd - b.gapStart }

func (b *Buffer) byteAt(i int) byte {
	if i < b.gapStart {
		return b.data[i]
	}
	return b.data[i+b.gapLen()]
}

// Slice returns the logical bytes in [start, end) as a string.
func (b *Buffer) Slice(start, end int) string {
	if start < 0 {
		start = 0
	}
	if end > b.Len() {
		end = b.Len()
	}
	if start >= end {
		return ""
	}
	if end <= b.gapStart {
		return string(b.data[start:end])
	}
	if start >= b.gapStart {
		shift := b.gapLen()
		return string(b.data[start+shift : end+shift])
	}
	out := make([]byte, 0, end-start)
	out = append(out, b.data[start:b.gapStart]...)
	tail := end - b.gapStart
	out = append(out, b.data[b.gapEnd:b.gapEnd+tail]...)
	return string(out)
}

func (b *Buffer) String() string { return b.Slice(0, b.Len()) }
func (b *Buffer) Bytes() []byte  { return []byte(b.String()) }

func (b *Buffer) ensureGap(n int) {
	if b.gapLen() >= n {
		return
	}
	tailLen := len(b.data) - b.gapEnd
	needed := b.Len() + n
	cap := len(b.data) * 2
	if cap < needed+64 {
		cap = needed + 64
	}
	next := make([]byte, cap)
	copy(next[:b.gapStart], b.data[:b.gapStart])
	newGapEnd := cap - tailLen
	copy(next[newGapEnd:], b.data[b.gapEnd:])
	b.data = next
	b.gapEnd = newGapEnd
}

func (b *Buffer) moveGap(pos int) {
	if pos < 0 {
		pos = 0
	}
	if pos > b.Len() {
		pos = b.Len()
	}
	if pos == b.gapStart {
		return
	}
	g := b.gapLen()
	if pos < b.gapStart {
		copy(b.data[pos+g:], b.data[pos:b.gapStart])
		b.gapStart = pos
		b.gapEnd = pos + g
	} else {
		n := pos - b.gapStart
		copy(b.data[b.gapStart:], b.data[b.gapEnd:b.gapEnd+n])
		b.gapStart += n
		b.gapEnd += n
	}
}

// RuneAt returns the rune starting at byte offset pos and its byte width.
func (b *Buffer) RuneAt(pos int) (rune, int) {
	if pos < 0 || pos >= b.Len() {
		return 0, 0
	}
	var tmp [utf8.UTFMax]byte
	n := 0
	for n < len(tmp) && pos+n < b.Len() {
		tmp[n] = b.byteAt(pos + n)
		n++
	}
	r, size := utf8.DecodeRune(tmp[:n])
	return r, size
}

// RuneBefore returns the rune ending at byte offset pos and its byte width.
func (b *Buffer) RuneBefore(pos int) (rune, int) {
	start := b.prevRuneStart(pos)
	if start >= pos {
		return 0, 0
	}
	r, _ := b.RuneAt(start)
	return r, pos - start
}

func (b *Buffer) prevRuneStart(pos int) int {
	if pos <= 0 {
		return 0
	}
	i := pos - 1
	for i > 0 && i > pos-utf8.UTFMax && !utf8.RuneStart(b.byteAt(i)) {
		i--
	}
	return i
}

func (b *Buffer) nextRuneEnd(pos int) int {
	_, size := b.RuneAt(pos)
	if size == 0 {
		return pos
	}
	return pos + size
}

func (b *Buffer) reindexFrom(pos int) {
	idx := sort.Search(len(b.lines), func(i int) bool { return b.lines[i] > pos }) - 1
	if idx < 0 {
		idx = 0
	}
	start := b.lines[idx]
	b.lines = append(b.lines[:idx:idx], start)
	for p := start; p < b.Len(); p++ {
		if b.byteAt(p) == '\n' {
			b.lines = append(b.lines, p+1)
		}
	}
}

// Insert inserts text at pos.
func (b *Buffer) Insert(pos int, s string) {
	if s == "" {
		return
	}
	b.ensureGap(len(s))
	b.moveGap(pos)
	copy(b.data[b.gapStart:], s)
	b.gapStart += len(s)
	b.reindexFrom(pos)
	b.dirty = true
}

// Delete removes [start, end) and returns the deleted text.
func (b *Buffer) Delete(start, end int) string {
	if start < 0 {
		start = 0
	}
	if end > b.Len() {
		end = b.Len()
	}
	if start >= end {
		return ""
	}
	deleted := b.Slice(start, end)
	b.moveGap(start)
	b.gapEnd += end - start
	b.reindexFrom(start)
	b.dirty = true
	return deleted
}

// Apply applies sorted, non-overlapping edits as one undoable transaction.
// It returns the metadata previously set via SetUndoMeta.
func (b *Buffer) Apply(edits []Edit, coalesce bool) any {
	if len(edits) == 0 {
		return nil
	}
	sorted := make([]Edit, len(edits))
	copy(sorted, edits)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].Start < sorted[j].Start })

	// Inverse edits live in the post-apply coordinate space: earlier edits
	// shift the offsets of later ones. Track that delta so undo restores the
	// original text even when replacements change length.
	inverse := make([]Edit, len(sorted))
	delta := 0
	for i, ed := range sorted {
		inverse[i] = Edit{
			Start: ed.Start + delta,
			End:   ed.Start + delta + len(ed.Text),
			Text:  b.Slice(ed.Start, ed.End),
		}
		delta += len(ed.Text) - (ed.End - ed.Start)
	}
	// Apply in descending order so earlier offsets stay valid.
	for i := len(sorted) - 1; i >= 0; i-- {
		ed := sorted[i]
		b.Delete(ed.Start, ed.End)
		if ed.Text != "" {
			b.Insert(ed.Start, ed.Text)
		}
	}

	// Coalesce consecutive insertions at the same growing tip (typing bursts).
	coalescePos := -1
	if len(sorted) == 1 && sorted[0].Start >= sorted[0].End {
		coalescePos = sorted[0].Start + len(sorted[0].Text)
	}
	if coalesce && coalescePos >= 0 && len(b.undoStack) > 0 {
		last := &b.undoStack[len(b.undoStack)-1]
		if last.coalescePos == sorted[0].Start {
			// Merge adjacent insertions into one edit so undo and redo stay
			// correct in the original coordinate space.
			last.forward[0].Text += sorted[0].Text
			last.inverse[0].End = last.inverse[0].Start + len(last.forward[0].Text)
			last.coalescePos = coalescePos
			b.redoStack = nil
			return last.Meta
		}
	}
	b.undoStack = append(b.undoStack, undoEntry{
		inverse:     inverse,
		forward:     sorted,
		coalescePos: coalescePos,
	})
	if len(b.undoStack) > 1000 {
		b.undoStack = b.undoStack[1:]
	}
	b.redoStack = nil
	return nil
}

// BreakUndo prevents the next insertion from coalescing with the previous
// undo entry (Helix `commit_undo_checkpoint`).
func (b *Buffer) BreakUndo() {
	if len(b.undoStack) > 0 {
		b.undoStack[len(b.undoStack)-1].coalescePos = -1
	}
}

// SetUndoMeta attaches editor-owned metadata to the most recent undo entry.
func (b *Buffer) SetUndoMeta(meta any) {
	if len(b.undoStack) > 0 {
		b.undoStack[len(b.undoStack)-1].Meta = meta
	}
}

func (b *Buffer) applyEditsDescending(edits []Edit) {
	for i := len(edits) - 1; i >= 0; i-- {
		ed := edits[i]
		b.Delete(ed.Start, ed.End)
		if ed.Text != "" {
			b.Insert(ed.Start, ed.Text)
		}
	}
}

// Undo reverts the last transaction and returns its metadata.
func (b *Buffer) Undo() (any, bool) {
	if len(b.undoStack) == 0 {
		return nil, false
	}
	e := b.undoStack[len(b.undoStack)-1]
	b.undoStack = b.undoStack[:len(b.undoStack)-1]
	b.applyEditsDescending(e.inverse)
	b.redoStack = append(b.redoStack, e)
	return e.Meta, true
}

// Redo reapplies the last undone transaction and returns its metadata.
func (b *Buffer) Redo() (any, bool) {
	if len(b.redoStack) == 0 {
		return nil, false
	}
	e := b.redoStack[len(b.redoStack)-1]
	b.redoStack = b.redoStack[:len(b.redoStack)-1]
	b.applyEditsDescending(e.forward)
	b.undoStack = append(b.undoStack, e)
	return e.Meta, true
}

// LineCount returns the number of lines in the buffer.
func (b *Buffer) LineCount() int { return len(b.lines) }

// LineStart returns the byte offset of the start of line.
func (b *Buffer) LineStart(line int) int {
	if line < 0 {
		line = 0
	}
	if line >= len(b.lines) {
		line = len(b.lines) - 1
	}
	return b.lines[line]
}

// LineEnd returns the byte offset just before the newline of line
// (or Len() on the last line).
func (b *Buffer) LineEnd(line int) int {
	if line+1 < len(b.lines) {
		return b.lines[line+1] - 1
	}
	return b.Len()
}

// LineContent returns line text without its trailing newline.
func (b *Buffer) LineContent(line int) string {
	return b.Slice(b.LineStart(line), b.LineEnd(line))
}

// LineCol converts a byte offset into a 0-based (line, column-in-runes) pair.
func (b *Buffer) LineCol(pos int) (int, int) {
	if pos < 0 {
		pos = 0
	}
	if pos > b.Len() {
		pos = b.Len()
	}
	line := sort.Search(len(b.lines), func(i int) bool { return b.lines[i] > pos }) - 1
	if line < 0 {
		line = 0
	}
	return line, utf8.RuneCountInString(b.Slice(b.lines[line], pos))
}

// Pos converts a 0-based (line, column-in-runes) pair into a byte offset.
func (b *Buffer) Pos(line, col int) int {
	start := b.LineStart(line)
	end := b.LineEnd(line)
	if col <= 0 {
		return start
	}
	p := start
	for i := 0; i < col && p < end; i++ {
		_, size := b.RuneAt(p)
		if size == 0 {
			break
		}
		p += size
	}
	return p
}

// UTF16Col returns the UTF-16 code-unit column of pos within its line.
// LSP positions are specified in UTF-16 code units.
func (b *Buffer) UTF16Col(pos int) int {
	line, _ := b.LineCol(pos)
	start := b.LineStart(line)
	end := b.LineEnd(line)
	units := 0
	for p := start; p < pos && p < end; {
		r, size := b.RuneAt(p)
		if size == 0 {
			break
		}
		units += utf16.RuneLen(r)
		p += size
	}
	return units
}

// PosFromUTF16 converts a 0-based LSP line/UTF-16 character pair to a byte offset.
func (b *Buffer) PosFromUTF16(line, units int) int {
	start := b.LineStart(line)
	end := b.LineEnd(line)
	p := start
	col := 0
	for p < end {
		r, size := b.RuneAt(p)
		if size == 0 {
			break
		}
		w := utf16.RuneLen(r)
		if col+w > units {
			break
		}
		col += w
		p += size
	}
	return p
}

// Save writes the buffer to its path (or to path if provided).
func (b *Buffer) Save(path string) error {
	if path != "" {
		b.path = path
	}
	if b.path == "" {
		return os.ErrInvalid
	}
	if err := os.WriteFile(b.path, b.Bytes(), 0644); err != nil {
		return err
	}
	b.dirty = false
	return nil
}

// WordClass categorizes a rune for word motions.
type WordClass int

const (
	ClassSpace WordClass = iota
	ClassWord
	ClassPunct
)

func classOf(r rune, big bool) WordClass {
	if unicode.IsSpace(r) {
		return ClassSpace
	}
	if big || unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r) {
		return ClassWord
	}
	return ClassPunct
}

func (b *Buffer) classAt(pos int, big bool) WordClass {
	r, size := b.RuneAt(pos)
	if size == 0 {
		return ClassSpace
	}
	return classOf(r, big)
}

// NextWord returns the byte offset of the start of the next word (Helix `w`/`W`).
func (b *Buffer) NextWord(pos int, big bool) int {
	n := b.Len()
	if pos >= n {
		return n
	}
	p := pos
	if c := b.classAt(p, big); c != ClassSpace {
		for p < n && b.classAt(p, big) == c {
			p = b.nextRuneEnd(p)
		}
	}
	for p < n && b.classAt(p, big) == ClassSpace {
		p = b.nextRuneEnd(p)
	}
	return p
}

// PrevWord returns the byte offset of the start of the previous word (Helix `b`/`B`).
func (b *Buffer) PrevWord(pos int, big bool) int {
	if pos <= 0 {
		return 0
	}
	p := b.prevRuneStart(pos)
	for p > 0 {
		p = b.prevRuneStart(p)
		if b.classAt(p, big) != ClassSpace {
			break
		}
	}
	c := b.classAt(p, big)
	for p > 0 {
		prev := b.prevRuneStart(p)
		if b.classAt(prev, big) != c {
			break
		}
		p = prev
	}
	return p
}

// EndWord returns the exclusive byte offset of the end of the current or next word (Helix `e`/`E`).
func (b *Buffer) EndWord(pos int, big bool) int {
	n := b.Len()
	p := pos
	for p < n && b.classAt(p, big) == ClassSpace {
		p = b.nextRuneEnd(p)
	}
	if p >= n {
		return n
	}
	c := b.classAt(p, big)
	for p < n {
		q := b.nextRuneEnd(p)
		if q >= n || b.classAt(q, big) != c {
			return q
		}
		p = q
	}
	return n
}

// WordBounds returns [start, end) of the word-class run containing pos.
func (b *Buffer) WordBounds(pos int, big bool) (int, int) {
	n := b.Len()
	if pos >= n {
		return n, n
	}
	c := b.classAt(pos, big)
	start := pos
	for start > 0 {
		prev := b.prevRuneStart(start)
		if b.classAt(prev, big) != c {
			break
		}
		start = prev
	}
	end := pos
	for end < n && b.classAt(end, big) == c {
		end = b.nextRuneEnd(end)
	}
	return start, end
}
