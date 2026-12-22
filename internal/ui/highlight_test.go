package ui

import (
	"strings"
	"testing"
)

func TestStylesUseTerminalPalette(t *testing.T) {
	for s := StyleNormal; s <= StyleDiagnostic; s++ {
		code := sgr(s)
		if strings.Contains(code, "38;5;") || strings.Contains(code, "48;5;") ||
			strings.Contains(code, "38;2;") || strings.Contains(code, "48;2;") {
			t.Errorf("style %d uses a non-terminal color: %q", s, code)
		}
		allowed := map[string]bool{
			"0": true, "1": true, "2": true, "4": true, "7": true,
			"30": true, "31": true, "32": true, "33": true, "34": true,
			"35": true, "36": true, "37": true,
			"40": true, "41": true, "42": true, "43": true,
			"44": true, "45": true, "46": true, "47": true,
		}
		for _, part := range strings.Split(strings.TrimSuffix(strings.TrimPrefix(code, "\x1b["), "m"), ";") {
			if !allowed[part] {
				t.Errorf("style %d uses non-standard SGR parameter %q", s, part)
			}
		}
	}
}
