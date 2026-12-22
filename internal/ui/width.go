package ui

import "unicode"

// wideTables covers the common East Asian Wide/Fullwidth and emoji ranges.
// This avoids an external wcwidth dependency while keeping layout sane for CJK
// and emoji text.
var wideTables = []*unicode.RangeTable{
	{R16: []unicode.Range16{{Lo: 0x1100, Hi: 0x115F, Stride: 1}}},
	{R16: []unicode.Range16{{Lo: 0x2E80, Hi: 0xA4CF, Stride: 1}}},
	{R16: []unicode.Range16{{Lo: 0xAC00, Hi: 0xD7A3, Stride: 1}}},
	{R16: []unicode.Range16{{Lo: 0xF900, Hi: 0xFAFF, Stride: 1}}},
	{R16: []unicode.Range16{{Lo: 0xFE10, Hi: 0xFE19, Stride: 1}}},
	{R16: []unicode.Range16{{Lo: 0xFE30, Hi: 0xFE6F, Stride: 1}}},
	{R16: []unicode.Range16{{Lo: 0xFF00, Hi: 0xFF60, Stride: 1}}},
	{R16: []unicode.Range16{{Lo: 0xFFE0, Hi: 0xFFE6, Stride: 1}}},
	{R32: []unicode.Range32{{Lo: 0x1F300, Hi: 0x1FAFF, Stride: 1}}},
	{R32: []unicode.Range32{{Lo: 0x20000, Hi: 0x3FFFD, Stride: 1}}},
}

// RuneWidth returns the number of terminal cells a rune occupies (0, 1, or 2).
func RuneWidth(r rune) int {
	if r == 0 || unicode.Is(unicode.Mn, r) || unicode.Is(unicode.Me, r) ||
		unicode.Is(unicode.Cf, r) || (r >= 0xFE00 && r <= 0xFE0F) {
		return 0
	}
	if r < 0x20 || r == 0x7f {
		return 0
	}
	for _, t := range wideTables {
		if unicode.In(r, t) {
			return 2
		}
	}
	return 1
}

// StringWidth returns the display width of s in terminal cells.
func StringWidth(s string) int {
	w := 0
	for _, r := range s {
		w += RuneWidth(r)
	}
	return w
}
