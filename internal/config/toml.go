package config

import (
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"
)

// parseTOML parses the small TOML subset used by kz configs: comments,
// [table] headers, bare or quoted keys, basic/literal strings, booleans,
// integers, and (possibly multi-line) arrays of scalars.
func parseTOML(data []byte) (map[string]any, error) {
	root := map[string]any{}
	cur := root
	lines := strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n")
	for i := 0; i < len(lines); i++ {
		stmt := strings.TrimSpace(stripComment(lines[i]))
		for openBrackets(stmt) > 0 && i+1 < len(lines) {
			i++
			stmt += "\n" + strings.TrimSpace(stripComment(lines[i]))
		}
		if stmt == "" {
			continue
		}
		if strings.HasPrefix(stmt, "[") {
			end := findOutsideStrings(stmt, ']')
			if end < 0 {
				return nil, fmt.Errorf("line %d: unterminated table header", i+1)
			}
			cur = root
			for _, part := range splitDotted(strings.TrimSpace(stmt[1:end])) {
				key, err := parseTOMLKey(part)
				if err != nil {
					return nil, fmt.Errorf("line %d: %w", i+1, err)
				}
				next, ok := cur[key].(map[string]any)
				if !ok {
					next = map[string]any{}
					cur[key] = next
				}
				cur = next
			}
			continue
		}
		eq := findOutsideStrings(stmt, '=')
		if eq < 0 {
			return nil, fmt.Errorf("line %d: expected key = value", i+1)
		}
		key, err := parseTOMLKey(strings.TrimSpace(stmt[:eq]))
		if err != nil {
			return nil, fmt.Errorf("line %d: %w", i+1, err)
		}
		val, err := parseTOMLValue(strings.TrimSpace(stmt[eq+1:]))
		if err != nil {
			return nil, fmt.Errorf("line %d: %w", i+1, err)
		}
		cur[key] = val
	}
	return root, nil
}

func stripComment(s string) string {
	quote := byte(0)
	for i := 0; i < len(s); i++ {
		c := s[i]
		if quote != 0 {
			if c == '\\' && quote == '"' {
				i++
			} else if c == quote {
				quote = 0
			}
			continue
		}
		if c == '"' || c == '\'' {
			quote = c
		} else if c == '#' {
			return s[:i]
		}
	}
	return s
}

func findOutsideStrings(s string, target byte) int {
	quote := byte(0)
	for i := 0; i < len(s); i++ {
		c := s[i]
		if quote != 0 {
			if c == '\\' && quote == '"' {
				i++
			} else if c == quote {
				quote = 0
			}
			continue
		}
		if c == '"' || c == '\'' {
			quote = c
		} else if c == target {
			return i
		}
	}
	return -1
}

func openBrackets(s string) int {
	depth := 0
	quote := byte(0)
	for i := 0; i < len(s); i++ {
		c := s[i]
		if quote != 0 {
			if c == '\\' && quote == '"' {
				i++
			} else if c == quote {
				quote = 0
			}
			continue
		}
		switch c {
		case '"', '\'':
			quote = c
		case '[':
			depth++
		case ']':
			depth--
		}
	}
	return depth
}

func splitDotted(s string) []string {
	var parts []string
	start := 0
	quote := byte(0)
	for i := 0; i < len(s); i++ {
		c := s[i]
		if quote != 0 {
			if c == '\\' && quote == '"' {
				i++
			} else if c == quote {
				quote = 0
			}
			continue
		}
		switch c {
		case '"', '\'':
			quote = c
		case '.':
			parts = append(parts, s[start:i])
			start = i + 1
		}
	}
	return append(parts, s[start:])
}

func parseTOMLKey(s string) (string, error) {
	if s == "" {
		return "", fmt.Errorf("empty key")
	}
	if s[0] == '"' || s[0] == '\'' {
		return parseTOMLString(s)
	}
	for _, r := range s {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_' || r == '-') {
			return "", fmt.Errorf("invalid bare key %q", s)
		}
	}
	return s, nil
}

func parseTOMLValue(s string) (any, error) {
	if s == "" {
		return nil, fmt.Errorf("missing value")
	}
	if s[0] == '"' || s[0] == '\'' {
		return parseTOMLString(s)
	}
	if strings.HasPrefix(s, "[") {
		if !strings.HasSuffix(s, "]") {
			return nil, fmt.Errorf("unterminated array")
		}
		inner := strings.TrimSpace(s[1 : len(s)-1])
		var out []any
		if inner != "" {
			for _, part := range splitArray(inner) {
				v, err := parseTOMLValue(strings.TrimSpace(part))
				if err != nil {
					return nil, err
				}
				out = append(out, v)
			}
		}
		return out, nil
	}
	switch s {
	case "true":
		return true, nil
	case "false":
		return false, nil
	}
	n, err := strconv.Atoi(s)
	if err != nil {
		return nil, fmt.Errorf("unsupported value %q", s)
	}
	return n, nil
}

func splitArray(s string) []string {
	var parts []string
	start := 0
	quote := byte(0)
	depth := 0
	for i := 0; i < len(s); i++ {
		c := s[i]
		if quote != 0 {
			if c == '\\' && quote == '"' {
				i++
			} else if c == quote {
				quote = 0
			}
			continue
		}
		switch c {
		case '"', '\'':
			quote = c
		case '[':
			depth++
		case ']':
			depth--
		case ',':
			if depth == 0 {
				parts = append(parts, s[start:i])
				start = i + 1
			}
		}
	}
	parts = append(parts, s[start:])
	var out []string
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func parseTOMLString(s string) (string, error) {
	if len(s) < 2 {
		return "", fmt.Errorf("unterminated string")
	}
	quote := s[0]
	if s[len(s)-1] != quote {
		return "", fmt.Errorf("unterminated string")
	}
	body := s[1 : len(s)-1]
	if quote == '\'' {
		return body, nil
	}
	var b strings.Builder
	for i := 0; i < len(body); i++ {
		if body[i] != '\\' {
			b.WriteByte(body[i])
			continue
		}
		i++
		if i >= len(body) {
			return "", fmt.Errorf("unterminated escape")
		}
		switch body[i] {
		case 'b':
			b.WriteByte('\b')
		case 't':
			b.WriteByte('\t')
		case 'n':
			b.WriteByte('\n')
		case 'f':
			b.WriteByte('\f')
		case 'r':
			b.WriteByte('\r')
		case '"':
			b.WriteByte('"')
		case '\\':
			b.WriteByte('\\')
		case 'u', 'U':
			n := 4
			if body[i] == 'U' {
				n = 8
			}
			if i+n >= len(body) {
				return "", fmt.Errorf("short unicode escape")
			}
			v, err := strconv.ParseUint(body[i+1:i+1+n], 16, 32)
			if err != nil || !utf8.ValidRune(rune(v)) {
				return "", fmt.Errorf("invalid unicode escape")
			}
			b.WriteRune(rune(v))
			i += n
		default:
			return "", fmt.Errorf("unknown escape \\%c", body[i])
		}
	}
	return b.String(), nil
}
