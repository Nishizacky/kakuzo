package editor

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"kakuzo/internal/lsp"
	"kakuzo/internal/selection"
)

func samePath(a, b string) bool {
	if a == "" || b == "" {
		return a == b
	}
	aa, errA := filepath.Abs(a)
	bb, errB := filepath.Abs(b)
	if errA == nil && errB == nil {
		return aa == bb
	}
	return filepath.Clean(a) == filepath.Clean(b)
}

// byteOffsetForLSP converts a line (0-based) and UTF-16 column into a byte
// offset in content, used for locations in files other than the active buffer.
func byteOffsetForLSP(content string, line, units int) int {
	pos := 0
	for i := 0; i < line; i++ {
		nl := strings.IndexByte(content[pos:], '\n')
		if nl < 0 {
			return len(content)
		}
		pos += nl + 1
	}
	end := strings.IndexByte(content[pos:], '\n')
	if end < 0 {
		end = len(content)
	} else {
		end += pos
	}
	col := 0
	p := pos
	for p < end {
		r, sz := utf8.DecodeRuneInString(content[p:])
		if sz == 0 {
			break
		}
		w := utf16.RuneLen(r)
		if col+w > units {
			break
		}
		col += w
		p += sz
	}
	return min(p, len(content))
}

// readFileForLSP reads path for navigation to an external file.
func readFileForLSP(path string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return string(data)
}

func (e *Editor) applyLocationResult(kind string, locs []lsp.Location) {
	label := strings.ReplaceAll(kind, "-", " ")
	if len(locs) == 0 {
		e.setMessage("no " + label)
		return
	}
	if len(locs) == 1 && samePath(lsp.PathFromURI(locs[0].URI), e.buf.Path()) {
		loc := locs[0]
		target := e.buf.PosFromUTF16(loc.Range.Start.Line, loc.Range.Start.Character)
		e.pushJump(e.sels.Main().Head)
		e.sels = selection.New(target, target)
		e.syncDesiredCol()
		e.setMessage("jumped to " + label)
		return
	}
	e.startLocationPicker(label, locs)
}

func (e *Editor) startLocationPicker(title string, locs []lsp.Location) {
	uri := e.uri()
	items := make([]pickerItem, 0, len(locs))
	for _, loc := range locs {
		path := lsp.PathFromURI(loc.URI)
		pos := byteOffsetForLSP(readFileForLSP(path), loc.Range.Start.Line, loc.Range.Start.Character)
		if samePath(path, e.buf.Path()) {
			pos = e.buf.PosFromUTF16(loc.Range.Start.Line, loc.Range.Start.Character)
			path = e.buf.Path()
		}
		items = append(items, pickerItem{
			label: locationLabel(loc, uri),
			path:  path,
			pos:   pos,
		})
	}
	e.openPicker(title, items)
}

// startDiagnosticsPicker shows diagnostics from the current file (or all files
// when workspace is true) in a picker that jumps to the diagnostic's position.
func (e *Editor) startDiagnosticsPicker(workspace bool) {
	var items []pickerItem
	if !workspace {
		for _, d := range e.lspDiagList {
			line := d.Range.Start.Line
			pos := e.buf.PosFromUTF16(line, d.Range.Start.Character)
			items = append(items, pickerItem{
				label:  fmt.Sprintf("%d:%d %s", line+1, d.Range.Start.Character+1, d.Message),
				path:   e.buf.Path(),
				pos:    pos,
				action: e.jumpToCurrentPos(pos),
			})
		}
	} else {
		uris := make([]string, 0, len(e.lspWorkspaceDiags))
		for uri := range e.lspWorkspaceDiags {
			uris = append(uris, uri)
		}
		sort.Strings(uris)
		for _, uri := range uris {
			path := lsp.PathFromURI(uri)
			content := readFileForLSP(path)
			for _, d := range e.lspWorkspaceDiags[uri] {
				line := d.Range.Start.Line
				pos := byteOffsetForLSP(content, line, d.Range.Start.Character)
				items = append(items, pickerItem{
					label: fmt.Sprintf("%s:%d:%d %s", displayPath(path), line+1, d.Range.Start.Character+1, d.Message),
					path:  path,
					pos:   pos,
				})
			}
		}
	}
	if len(items) == 0 {
		e.setMessage("no diagnostics")
		return
	}
	title := "diagnostics"
	if workspace {
		title = "workspace diagnostics"
	}
	e.openPicker(title, items)
}

func (e *Editor) jumpToCurrentPos(pos int) func(*Editor) {
	return func(ed *Editor) {
		p := min(max(pos, 0), ed.buf.Len())
		ed.pushJump(ed.sels.Main().Head)
		ed.sels = selection.New(p, p)
		ed.syncDesiredCol()
	}
}

func (e *Editor) startCodeActionPicker(actions []lsp.CodeAction) {
	if len(actions) == 0 {
		e.setMessage("no code actions")
		return
	}
	uri := e.uri()
	items := make([]pickerItem, 0, len(actions))
	for _, a := range actions {
		act := a
		items = append(items, pickerItem{
			label: act.Title,
			action: func(ed *Editor) {
				if act.Edit == nil {
					ed.setMessage("code action has no edits: " + act.Title)
					return
				}
				edits := act.Edit.Changes[uri]
				if len(edits) == 0 {
					for _, list := range act.Edit.Changes {
						edits = list
						break
					}
				}
				if len(edits) == 0 {
					ed.setMessage("code action has no edits: " + act.Title)
					return
				}
				ed.applyLSPEdits(edits)
				ed.setMessage("applied code action: " + act.Title)
			},
		})
	}
	e.openPicker("code action", items)
}

func (e *Editor) startSymbolPicker(symbols []lsp.SymbolInformation) {
	if len(symbols) == 0 {
		e.setMessage("no symbols")
		return
	}
	items := make([]pickerItem, 0, len(symbols))
	for _, s := range symbols {
		path := lsp.PathFromURI(s.Location.URI)
		pos := byteOffsetForLSP(readFileForLSP(path), s.Location.Range.Start.Line, s.Location.Range.Start.Character)
		if samePath(path, e.buf.Path()) {
			pos = e.buf.PosFromUTF16(s.Location.Range.Start.Line, s.Location.Range.Start.Character)
			path = e.buf.Path()
		}
		items = append(items, pickerItem{
			label: fmt.Sprintf("%s  %s:%d", s.Name, displayPath(path), s.Location.Range.Start.Line+1),
			path:  path,
			pos:   pos,
		})
	}
	e.openPicker("workspace symbols", items)
}

func (e *Editor) workspaceSymbolPrompt() { e.startCommandWith("workspace-symbol ") }
