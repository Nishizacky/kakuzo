package selection

import "kakuzo/internal/buffer"

// Motion transforms one selection, typically by moving its Head.
type Motion func(*buffer.Buffer, Selection) Selection

// Extend applies a motion to every selection and normalizes the set.
func (ss SelectionSet) Extend(b *buffer.Buffer, m Motion) SelectionSet {
	return ss.Map(func(s Selection) Selection { return m(b, s) })
}

// CharLeft / CharRight move the head by one rune (or to the buffer boundary).
func CharLeft(b *buffer.Buffer, s Selection) Selection {
	if s.Head > 0 {
		_, sz := b.RuneBefore(s.Head)
		s.Head -= sz
	}
	return s
}

func CharRight(b *buffer.Buffer, s Selection) Selection {
	if s.Head < b.Len() {
		_, sz := b.RuneAt(s.Head)
		s.Head += sz
	}
	return s
}

// LineUp / LineDown move the head vertically, trying to keep column desiredCol.
func LineUp(desiredCol int) Motion {
	return func(b *buffer.Buffer, s Selection) Selection {
		line, _ := b.LineCol(s.Head)
		if line > 0 {
			s.Head = b.Pos(line-1, desiredCol)
		}
		return s
	}
}

func LineDown(desiredCol int) Motion {
	return func(b *buffer.Buffer, s Selection) Selection {
		line, _ := b.LineCol(s.Head)
		if line+1 < b.LineCount() {
			s.Head = b.Pos(line+1, desiredCol)
		}
		return s
	}
}

func NextWord(big bool) Motion {
	return func(b *buffer.Buffer, s Selection) Selection {
		s.Head = b.NextWord(s.Head, big)
		return s
	}
}

func PrevWord(big bool) Motion {
	return func(b *buffer.Buffer, s Selection) Selection {
		s.Head = b.PrevWord(s.Head, big)
		return s
	}
}

func EndWord(big bool) Motion {
	return func(b *buffer.Buffer, s Selection) Selection {
		s.Head = b.EndWord(s.Head, big)
		return s
	}
}

func LineStart(b *buffer.Buffer, s Selection) Selection {
	line, _ := b.LineCol(s.Head)
	s.Head = b.LineStart(line)
	return s
}

func LineEnd(b *buffer.Buffer, s Selection) Selection {
	line, _ := b.LineCol(s.Head)
	s.Head = b.LineEnd(line)
	return s
}

func FileStart(b *buffer.Buffer, s Selection) Selection {
	s.Head = 0
	return s
}

func FileEnd(b *buffer.Buffer, s Selection) Selection {
	s.Head = b.Len()
	return s
}

// FindChar scans from the head for r. inclusive includes the found character.
func FindChar(r rune, forward, inclusive bool) Motion {
	return func(b *buffer.Buffer, s Selection) Selection {
		p := s.Head
		if forward {
			for p < b.Len() {
				ch, sz := b.RuneAt(p)
				if ch == r {
					if inclusive {
						s.Head = p + sz
					} else {
						s.Head = p
					}
					return s
				}
				p += sz
			}
		} else {
			for p > 0 {
				ch, sz := b.RuneBefore(p)
				prev := p - sz
				if ch == r {
					if inclusive {
						s.Head = prev
					} else {
						s.Head = p
					}
					return s
				}
				p = prev
			}
		}
		return s
	}
}

func ScreenTop(topLine int) Motion {
	return func(b *buffer.Buffer, s Selection) Selection {
		line, _ := b.LineCol(s.Head)
		if topLine < line {
			s.Head = b.LineStart(topLine)
		}
		return s
	}
}

func ScreenBottom(bottomLine int) Motion {
	return func(b *buffer.Buffer, s Selection) Selection {
		line, _ := b.LineCol(s.Head)
		if bottomLine > line {
			s.Head = b.LineEnd(bottomLine)
		}
		return s
	}
}

// ScreenCenter moves the head to the centre screen line at desiredCol.
func ScreenCenter(centerLine, desiredCol int) Motion {
	return func(b *buffer.Buffer, s Selection) Selection {
		if centerLine < 0 {
			centerLine = 0
		}
		if centerLine >= b.LineCount() {
			centerLine = b.LineCount() - 1
		}
		s.Head = b.Pos(centerLine, desiredCol)
		return s
	}
}
