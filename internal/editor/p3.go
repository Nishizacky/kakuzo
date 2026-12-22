package editor

import (
	"regexp"
	"strconv"
	"strings"
	"unicode"

	"kakuzo/internal/buffer"
	"kakuzo/internal/selection"
	"kakuzo/internal/term"
	"kakuzo/internal/ui"
)

// ---------- T19: R — replace with yank ----------

func (e *Editor) replaceWithYank() {
	reg := e.takeRegister()
	yanks := e.registerValues(reg)
	if len(yanks) == 0 {
		e.setError("nothing yanked")
		return
	}
	sel := e.nonEmptySelections()
	if len(sel) == 0 {
		e.setError("empty selection")
		return
	}
	edits := make([]buffer.Edit, len(sel))
	for i, s := range sel {
		edits[i] = buffer.Edit{Start: s.Start(), End: s.End(), Text: yanks[i%len(yanks)]}
	}
	e.applyEdits(edits, false)
	e.setMessage("replaced " + itoaN(len(sel)))
}

// ---------- T20: J — join lines ----------

func (e *Editor) joinLines() {
	lines := map[int]bool{}
	for _, s := range e.sels.All() {
		first, _ := e.buf.LineCol(s.Start())
		last, _ := e.buf.LineCol(minInt(s.End(), e.buf.Len()))
		for l := first; l <= last; l++ {
			lines[l] = true
		}
	}
	if len(lines) < 2 {
		e.setError("select multiple lines to join")
		return
	}
	lo, hi := int(^uint(0)>>1), -1
	for l := range lines {
		if l < lo {
			lo = l
		}
		if l > hi {
			hi = l
		}
	}
	parts := make([]string, 0, hi-lo+1)
	for l := lo; l <= hi; l++ {
		parts = append(parts, strings.TrimRight(e.buf.LineContent(l), " \t"))
	}
	e.applyEdits([]buffer.Edit{{
		Start: e.buf.LineStart(lo),
		End:   e.buf.LineEnd(hi),
		Text:  strings.Join(parts, " "),
	}}, false)
}

// ---------- T21: > / < — indent / dedent ----------

func (e *Editor) selectedLines() []int {
	seen := map[int]bool{}
	var out []int
	for _, s := range e.sels.All() {
		first, _ := e.buf.LineCol(s.Start())
		last, _ := e.buf.LineCol(minInt(s.End(), e.buf.Len()))
		for l := first; l <= last; l++ {
			if !seen[l] {
				seen[l] = true
				out = append(out, l)
			}
		}
	}
	return out
}

func (e *Editor) indentLines(outdent bool) {
	lines := e.selectedLines()
	if len(lines) == 0 {
		return
	}
	width := e.cfg.TabSize
	if width <= 0 {
		width = 4
	}
	var edits []buffer.Edit
	for _, l := range lines {
		start := e.buf.LineStart(l)
		end := e.buf.LineEnd(l)
		if start >= end {
			continue // skip empty lines
		}
		if !outdent {
			edits = append(edits, buffer.Edit{Start: start, End: start, Text: strings.Repeat(" ", width)})
			continue
		}
		pos := start
		removed := 0
		for pos < end && removed < width {
			r, sz := e.buf.RuneAt(pos)
			if r != ' ' && r != '\t' {
				break
			}
			n := 1
			if r == '\t' {
				n = width
			}
			pos += sz
			removed += n
		}
		if removed > 0 {
			edits = append(edits, buffer.Edit{Start: start, End: pos})
		}
	}
	e.applyEdits(edits, false)
}

// ---------- T22: Ctrl-a / Ctrl-x — increment / decrement numbers ----------

var decimalRe = regexp.MustCompile(`[0-9]+`)

func (e *Editor) adjustNumbers(dir int) {
	sequence := e.register == '#'
	if sequence {
		e.register = 0
	}
	edits := []buffer.Edit{}
	for i, s := range e.sels.All() {
		start, end := s.Start(), s.End()
		if start == end {
			line, _ := e.buf.LineCol(s.Head)
			start, end = e.buf.LineStart(line), e.buf.LineEnd(line)
		}
		text := e.buf.Slice(start, end)
		locs := decimalRe.FindAllStringIndex(text, -1)
		if len(locs) == 0 {
			continue
		}
		loc := locs[0]
		if s.Empty() {
			// Pick the number nearest the cursor when editing a bare cursor.
			target := s.Head - start
			best := int(^uint(0) >> 1)
			for _, m := range locs {
				d := 0
				if m[0] > target {
					d = m[0] - target
				} else if m[1] < target {
					d = target - m[1]
				}
				if d < best {
					best, loc = d, m
				}
			}
		}
		n, err := strconv.Atoi(text[loc[0]:loc[1]])
		if err != nil {
			continue
		}
		step := dir
		if sequence {
			step = dir * (i + 1)
		}
		edits = append(edits, buffer.Edit{
			Start: start + loc[0], End: start + loc[1],
			Text: strconv.Itoa(n + step),
		})
	}
	e.applyEdits(edits, false)
}

// ---------- T23: Q / q — macros ----------

func (e *Editor) recordingLabel() string {
	if !e.recording {
		return ""
	}
	return "RECORDING " + string(e.recordingReg)
}

func (e *Editor) toggleMacro() {
	if e.recording {
		if e.macros == nil {
			e.macros = make(map[rune][]term.Key)
		}
		e.macros[e.recordingReg] = append([]term.Key(nil), e.macroBuf...)
		e.macroBuf = nil
		e.recording = false
		e.setMessage("macro saved to " + string(e.recordingReg))
		return
	}
	reg := e.register
	if reg == 0 {
		reg = '@'
	}
	e.register = 0
	e.recordingReg = reg
	e.macroBuf = nil
	e.recording = true
	e.setMessage(e.recordingLabel())
}

func (e *Editor) playMacro() {
	if e.playing {
		return
	}
	reg := e.register
	if reg == 0 {
		reg = '@'
	}
	e.register = 0
	keys := e.macros[reg]
	if len(keys) == 0 {
		e.setError("no macro in " + string(reg))
		return
	}
	e.playing = true
	defer func() { e.playing = false }()
	for _, k := range keys {
		e.HandleKey(k)
	}
}

// ---------- T24: jumplist ----------

func (e *Editor) pushJump(pos int) {
	if len(e.jumps) > 0 && e.jumps[len(e.jumps)-1] == pos {
		return
	}
	e.jumps = append(e.jumps, pos)
	if len(e.jumps) > 100 {
		e.jumps = e.jumps[1:]
	}
	e.jumpIdx = len(e.jumps) - 1
}

func (e *Editor) gotoJump(dir int) {
	if len(e.jumps) == 0 {
		e.setError("empty jumplist")
		return
	}
	idx := e.jumpIdx + dir
	if idx < 0 || idx >= len(e.jumps) {
		e.setError("no older/newer jump")
		return
	}
	e.jumpIdx = idx
	pos := minInt(e.jumps[idx], e.buf.Len())
	e.sels = selection.New(pos, pos)
	e.syncDesiredCol()
}

// ---------- T25: gw — two-character labels ----------

func (e *Editor) clearLabels() {
	e.labels = nil
	e.labelBuf = ""
	e.labelActive = false
}

func (e *Editor) startLabelJump() {
	var labels []ui.Label
	seen := map[string]bool{}
	contentH := visibleHeight(e.size)
	for y := 0; y < contentH && e.scroll+y < e.buf.LineCount(); y++ {
		line := e.scroll + y
		start, end := e.buf.LineStart(line), e.buf.LineEnd(line)
		p := start
		for p < end {
			r, sz := e.buf.RuneAt(p)
			prevSpace := p == start
			if !prevSpace {
				pr, _ := e.buf.RuneBefore(p)
				prevSpace = unicode.IsSpace(pr)
			}
			if unicode.IsLetter(r) || unicode.IsDigit(r) {
				if prevSpace {
					base := strings.ToLower(string(r))
					if p+sz < end {
						r2, _ := e.buf.RuneAt(p + sz)
						base += strings.ToLower(string(r2))
					} else {
						base += "1"
					}
					label := base
					for n := 1; seen[label]; n++ {
						label = string(base[0]) + strconv.Itoa(n%10)
					}
					seen[label] = true
					col := utf8RuneCount(e.buf.Slice(start, p))
					labels = append(labels, ui.Label{Text: label, Line: line, Col: col, Pos: p})
				}
				// Skip the rest of the word.
				for p < end {
					wr, wz := e.buf.RuneAt(p)
					if !unicode.IsLetter(wr) && !unicode.IsDigit(wr) {
						break
					}
					p += wz
				}
				continue
			}
			p += sz
		}
	}
	if len(labels) == 0 {
		e.setError("no words to label")
		return
	}
	e.labels = labels
	e.labelActive = true
	e.labelBuf = ""
	e.setMessage("type a 2-character label")
}

func utf8RuneCount(s string) int { return len([]rune(s)) }
