package selection

import (
	"math"
	"unicode"
	"unicode/utf8"

	"kakuzo/internal/buffer"
)

// TextObject transforms a selection into a surrounding or inner object.
type TextObject func(*buffer.Buffer, Selection) Selection

// InnerWord selects the word run under the head.
func InnerWord(b *buffer.Buffer, s Selection) Selection {
	return innerObject(b, s, false)
}

// InnerWORD selects the WORD run (non-whitespace) under the head.
func InnerWORD(b *buffer.Buffer, s Selection) Selection {
	return innerObject(b, s, true)
}

// AroundWord selects the word run plus trailing whitespace (Helix `aw`).
func AroundWord(b *buffer.Buffer, s Selection) Selection {
	return aroundObject(b, s, false)
}

// AroundWORD selects the WORD run plus trailing whitespace (Helix `aW`).
func AroundWORD(b *buffer.Buffer, s Selection) Selection {
	return aroundObject(b, s, true)
}

func innerObject(b *buffer.Buffer, s Selection, big bool) Selection {
	start, end := wordRun(b, s.Head, big)
	if end > start {
		s.Anchor, s.Head = start, end
	}
	return s
}

func aroundObject(b *buffer.Buffer, s Selection, big bool) Selection {
	start, end := wordRun(b, s.Head, big)
	if end == start {
		return s
	}
	for end < b.Len() {
		r, sz := b.RuneAt(end)
		if !unicode.IsSpace(r) {
			break
		}
		end += sz
	}
	s.Anchor, s.Head = start, end
	return s
}

func wordRun(b *buffer.Buffer, pos int, big bool) (int, int) {
	if pos >= b.Len() {
		return pos, pos
	}
	// If the cursor sits on whitespace, skip forward to the next word.
	for pos < b.Len() {
		r, sz := b.RuneAt(pos)
		if !unicode.IsSpace(r) {
			break
		}
		pos += sz
	}
	return b.WordBounds(pos, big)
}

// InnerLine / AroundLine select the current line.
func InnerLine(b *buffer.Buffer, s Selection) Selection {
	line, _ := b.LineCol(s.Head)
	s.Anchor, s.Head = b.LineStart(line), b.LineEnd(line)
	return s
}

func AroundLine(b *buffer.Buffer, s Selection) Selection {
	line, _ := b.LineCol(s.Head)
	end := b.LineEnd(line)
	if line+1 < b.LineCount() {
		end++
	}
	s.Anchor, s.Head = b.LineStart(line), end
	return s
}

// InnerPair / AroundPair select the innermost enclosing bracket/quote pair.
// For quotes, paired quotes are found by scanning from the start of the line.
func InnerPair(open, close rune) TextObject {
	return func(b *buffer.Buffer, s Selection) Selection {
		a, z, ok := FindPair(b, s.Head, open, close)
		if ok {
			s.Anchor, s.Head = a+utf8.RuneLen(open), z
		}
		return s
	}
}

func AroundPair(open, close rune) TextObject {
	return func(b *buffer.Buffer, s Selection) Selection {
		a, z, ok := FindPair(b, s.Head, open, close)
		if ok {
			s.Anchor, s.Head = a, z+utf8.RuneLen(close)
		}
		return s
	}
}

// FindPair scans from the beginning of the buffer and returns the innermost
// pair whose span contains pos: [openPos, closePos), where closePos is the byte
// offset of the closing delimiter.
func FindPair(b *buffer.Buffer, pos int, open, close rune) (int, int, bool) {
	var stack []int
	bestStart, bestEnd := -1, -1
	bestSpan := math.MaxInt

	for p := 0; p < b.Len(); {
		r, sz := b.RuneAt(p)
		next := p + sz
		switch {
		case r == open:
			stack = append(stack, p)
		case r == close && len(stack) > 0:
			top := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			if top <= pos && next >= pos {
				span := next - top
				if span < bestSpan {
					bestSpan = span
					bestStart, bestEnd = top, p
				}
			}
		}
		p = next
	}
	return bestStart, bestEnd, bestStart >= 0
}

var delimiterPairs = [][2]rune{
	{'(', ')'}, {'[', ']'}, {'{', '}'}, {'<', '>'},
	{'"', '"'}, {'\'', '\''}, {'`', '`'},
}

// DelimiterPair maps a delimiter rune to its pairing (open, close).
func DelimiterPair(r rune) (open, close rune, ok bool) {
	for _, p := range delimiterPairs {
		if r == p[0] || r == p[1] {
			return p[0], p[1], true
		}
	}
	return 0, 0, false
}

// MatchPair finds the delimiter pair whose open or close rune is at pos.
// It returns the byte offsets of the opening and closing delimiters and their
// runes.
func MatchPair(b *buffer.Buffer, pos int) (openPos, closePos int, open, close rune, ok bool) {
	at, sz := b.RuneAt(pos)
	if sz == 0 {
		return 0, 0, 0, 0, false
	}
	if _, _, valid := DelimiterPair(at); !valid {
		return 0, 0, 0, 0, false
	}
	type frame struct {
		pos         int
		open, close rune
	}
	var stack []frame
	for p := 0; p < b.Len(); {
		r, s := b.RuneAt(p)
		o, c, valid := DelimiterPair(r)
		if valid {
			if r == o {
				stack = append(stack, frame{pos: p, open: o, close: c})
			} else {
				for i := len(stack) - 1; i >= 0; i-- {
					top := stack[i]
					if top.open == o && top.close == c {
						if p == pos || top.pos == pos {
							return top.pos, p, o, c, true
						}
						stack = stack[:i]
						break
					}
				}
			}
		}
		p += s
	}
	return 0, 0, 0, 0, false
}

// EnclosingPair finds the innermost pair that encloses pos (excluding its
// delimiters). It returns the byte offsets of the opening and closing delimiters.
func EnclosingPair(b *buffer.Buffer, pos int) (openPos, closePos int, open, close rune, ok bool) {
	bestSpan := math.MaxInt
	for _, p := range delimiterPairs {
		a, z, found := FindPair(b, pos, p[0], p[1])
		if !found {
			continue
		}
		closeEnd := z + utf8.RuneLen(p[1])
		if !(a < pos && pos < closeEnd) {
			continue
		}
		if span := closeEnd - a; span < bestSpan {
			bestSpan = span
			openPos, closePos, open, close, ok = a, z, p[0], p[1], true
		}
	}
	return openPos, closePos, open, close, ok
}

// SelectMatches returns disjoint selections for every occurrence of s in b.
func SelectMatches(b *buffer.Buffer, needle string) SelectionSet {
	if needle == "" {
		return New(0, 0)
	}
	var items []Selection
	data := b.String()
	for i := 0; i+len(needle) <= len(data); {
		if data[i:i+len(needle)] == needle {
			items = append(items, Selection{Anchor: i, Head: i + len(needle)})
			i += len(needle)
		} else {
			i++
		}
	}
	if len(items) == 0 {
		return New(b.Len(), b.Len())
	}
	return FromRanges(items, 0)
}
