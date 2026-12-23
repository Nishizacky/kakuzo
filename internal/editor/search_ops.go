package editor

import (
	"bytes"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode/utf8"
)

// globalSearchPrompt opens the ':' prompt ready for a global search pattern.
func (e *Editor) globalSearchPrompt() { e.startCommandWith("global-search ") }

// globalSearch scans files under the current directory for query and opens a
// picker of file:line matches. It uses only filepath.WalkDir and regexp.
func (e *Editor) globalSearch(query string) {
	query = strings.TrimSpace(query)
	if query == "" {
		e.setError("usage: :global-search <pattern>")
		return
	}
	re := compileSearch(query)
	var items []pickerItem
	skip := map[string]bool{".git": true, "node_modules": true, "vendor": true, "dist": true}
	_ = filepath.WalkDir(".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		name := d.Name()
		if d.IsDir() {
			if path != "." && (strings.HasPrefix(name, ".") || skip[name]) {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.HasPrefix(name, ".") || len(items) >= 500 {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil || len(data) > 2<<20 || bytes.IndexByte(data, 0) >= 0 {
			return nil
		}
		content := string(data)
		for lineIdx, line := range strings.Split(content, "\n") {
			trimmed := strings.TrimRight(line, "\r")
			for _, m := range re.FindAllStringIndex(trimmed, -1) {
				if m[0] == m[1] {
					continue
				}
				col := utf8.RuneCountInString(trimmed[:m[0]]) + 1
				label := fmt.Sprintf("%s:%d:%d: %s", path, lineIdx+1, col, strings.TrimSpace(trimmed))
				items = append(items, pickerItem{label: label, path: path, pos: byteOffsetOfLine(content, lineIdx) + m[0]})
				if len(items) >= 500 {
					return filepath.SkipAll
				}
			}
		}
		return nil
	})
	if len(items) == 0 {
		e.setError("no global matches for " + query)
		return
	}
	e.openPicker("global-search", items)
	e.setMessage(fmt.Sprintf("%d global match(es)", len(items)))
}

func byteOffsetOfLine(content string, lineIdx int) int {
	pos := 0
	for i := 0; i < lineIdx; i++ {
		nl := strings.IndexByte(content[pos:], '\n')
		if nl < 0 {
			return pos
		}
		pos += nl + 1
	}
	return pos
}

func (e *Editor) keepSelectionsPrompt()   { e.startCommandWith("keep-selections ") }
func (e *Editor) removeSelectionsPrompt() { e.startCommandWith("remove-selections ") }

func (e *Editor) keepSelections(pattern string) {
	re, ok := compileFilterPattern(pattern)
	if !ok {
		return
	}
	e.sels = e.sels.KeepMatching(e.buf, re)
	e.syncDesiredCol()
	e.setMessage(fmt.Sprintf("kept %d selection(s)", e.sels.Len()))
}

func (e *Editor) removeSelections(pattern string) {
	re, ok := compileFilterPattern(pattern)
	if !ok {
		return
	}
	e.sels = e.sels.RemoveMatching(e.buf, re)
	e.syncDesiredCol()
	e.setMessage(fmt.Sprintf("%d selection(s) left", e.sels.Len()))
}

func compileFilterPattern(pattern string) (*regexp.Regexp, bool) {
	if pattern == "" {
		return nil, false
	}
	re, err := regexp.Compile(pattern)
	if err != nil {
		return nil, false
	}
	return re, true
}

func (e *Editor) mergeSelections() {
	e.sels = e.sels.Merge()
	e.syncDesiredCol()
}

func (e *Editor) mergeConsecutiveSelections() {
	e.sels = e.sels.MergeConsecutive(e.buf)
	e.syncDesiredCol()
}

// searchSelection is the Helix `*` equivalent available as an action.
func (e *Editor) searchSelection() { e.selectMatchesAndSearch() }
