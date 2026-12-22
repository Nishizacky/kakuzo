package editor

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"kakuzo/internal/buffer"
	"kakuzo/internal/lsp"
	"kakuzo/internal/selection"
)

// lspClient is the interface the editor uses to talk to a language server.
type lspClient interface {
	Notifications() <-chan lsp.Notification
	Done() <-chan struct{}
	Close() error
	Initialize(rootURI string) error
	DidOpen(item lsp.TextDocumentItem) error
	DidChange(uri, text string, version int) error
	DidClose(uri string) error
	Completion(ctx context.Context, uri string, pos lsp.Position) ([]lsp.CompletionItem, error)
	Hover(ctx context.Context, uri string, pos lsp.Position) (string, error)
	Definition(ctx context.Context, uri string, pos lsp.Position) ([]lsp.Location, error)
	References(ctx context.Context, uri string, pos lsp.Position) ([]lsp.Location, error)
	Rename(ctx context.Context, uri string, pos lsp.Position, newName string) (*lsp.WorkspaceEdit, error)
	Formatting(ctx context.Context, uri string, tabSize int) ([]lsp.TextEdit, error)
	Name() string
}

type lspResult struct {
	kind      string
	message   string
	items     []lsp.CompletionItem
	locations []lsp.Location
	edits     []lsp.TextEdit
	err       error
}

var _ lspClient = (*lsp.Client)(nil)

func (e *Editor) startLSP() {
	path := e.buf.Path()
	if e.cfg.NoLSP || os.Getenv("KZ_NO_LSP") == "1" || path == "" {
		return
	}
	ext := strings.ToLower(filepath.Ext(path))
	var cmd []string
	var langID string
	if configured := e.cfg.CommandForExt(ext); len(configured) > 0 {
		cmd = configured
		langID = strings.TrimPrefix(ext, ".")
	} else if srv, ok := lsp.ServerForPath(path); ok && srv.Available() {
		cmd = srv.Command
		langID = srv.LanguageID
	}
	if len(cmd) == 0 {
		e.lspStatus = "no LSP"
		return
	}
	client, err := lsp.Start(cmd)
	if err != nil {
		e.setMessage("LSP: " + err.Error())
		return
	}
	e.lspMu.Lock()
	e.lspClient = client
	e.lspStatus = cmd[0]
	e.lspDiags = map[int]string{}
	e.lspResultCh = make(chan lspResult, 32)
	e.lspMu.Unlock()

	uri := lsp.URIFromPath(path)
	go func() {
		if err := client.Initialize(lsp.RootURI()); err != nil {
			e.postLSPResult(lspResult{kind: "error", err: err})
			return
		}
		if err := client.DidOpen(lsp.TextDocumentItem{
			URI: uri, LanguageID: langID, Version: 1, Text: e.buf.String(),
		}); err != nil {
			e.postLSPResult(lspResult{kind: "error", err: err})
		}
	}()
}

func (e *Editor) stopLSP() {
	e.lspMu.Lock()
	c := e.lspClient
	e.lspClient = nil
	e.lspMu.Unlock()
	if c != nil {
		_ = c.Close()
	}
}

func (e *Editor) client() lspClient {
	e.lspMu.Lock()
	defer e.lspMu.Unlock()
	return e.lspClient
}

func (e *Editor) uri() string { return lsp.URIFromPath(e.buf.Path()) }

func (e *Editor) pos(head int) lsp.Position {
	line, _ := e.buf.LineCol(head)
	return lsp.Position{Line: line, Character: e.buf.UTF16Col(head)}
}

func (e *Editor) markLSPDirty() {
	if e.client() == nil {
		return
	}
	e.lspDirty = true
	e.lspChangeAt = time.Now().Add(150 * time.Millisecond)
}

func (e *Editor) lspEvents() <-chan lsp.Notification {
	c := e.client()
	if c == nil {
		return nil
	}
	return c.Notifications()
}

func (e *Editor) lspResults() <-chan lspResult {
	return e.lspResultCh
}

func (e *Editor) lSPChangeTimer() <-chan time.Time {
	if !e.lspDirty || e.client() == nil {
		return nil
	}
	d := time.Until(e.lspChangeAt)
	if d < 0 {
		d = 0
	}
	return time.After(d)
}

func (e *Editor) flushLSPChange() {
	e.lspDirty = false
	c := e.client()
	if c == nil {
		return
	}
	e.lspVersion++
	go func() {
		_ = c.DidChange(e.uri(), e.buf.String(), e.lspVersion)
	}()
}

func (e *Editor) postLSPResult(r lspResult) {
	if e.lspResultCh != nil {
		select {
		case e.lspResultCh <- r:
		default:
		}
	}
}

func (e *Editor) handleLSPEvent(n lsp.Notification) {
	switch n.Method {
	case "textDocument/publishDiagnostics":
		var p lsp.PublishDiagnosticsParams
		if err := json.Unmarshal(n.Params, &p); err != nil || p.URI != e.uri() {
			return
		}
		diags := map[int]string{}
		for _, d := range p.Diagnostics {
			label := "hint"
			switch d.Severity {
			case 1:
				label = "error"
			case 2:
				label = "warn"
			case 3:
				label = "info"
			}
			if _, ok := diags[d.Range.Start.Line]; !ok || label == "error" {
				diags[d.Range.Start.Line] = label
			}
		}
		e.lspDiags = diags
	case "window/showMessage":
		var p struct {
			Type    int    `json:"type"`
			Message string `json:"message"`
		}
		if json.Unmarshal(n.Params, &p) == nil && p.Message != "" {
			e.setMessage(p.Message)
		}
	}
}

// LSP commands.

func (e *Editor) requestCompletion() {
	c := e.client()
	if c == nil {
		e.setError("no language server for this file")
		return
	}
	uri, pos := e.uri(), e.pos(e.sels.Main().Head)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		items, err := c.Completion(ctx, uri, pos)
		e.postLSPResult(lspResult{kind: "completion", items: items, err: err})
	}()
}

func (e *Editor) requestHover() {
	c := e.client()
	if c == nil {
		e.setError("no language server for this file")
		return
	}
	uri, pos := e.uri(), e.pos(e.sels.Main().Head)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		text, err := c.Hover(ctx, uri, pos)
		e.postLSPResult(lspResult{kind: "hover", message: text, err: err})
	}()
}

func (e *Editor) requestDefinition() {
	c := e.client()
	if c == nil {
		e.setError("no language server for this file")
		return
	}
	uri, pos := e.uri(), e.pos(e.sels.Main().Head)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		locs, err := c.Definition(ctx, uri, pos)
		e.postLSPResult(lspResult{kind: "definition", locations: locs, err: err})
	}()
}

func (e *Editor) requestReferences() {
	c := e.client()
	if c == nil {
		e.setError("no language server for this file")
		return
	}
	uri, pos := e.uri(), e.pos(e.sels.Main().Head)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		locs, err := c.References(ctx, uri, pos)
		e.postLSPResult(lspResult{kind: "references", locations: locs, err: err})
	}()
}

func (e *Editor) requestFormat() {
	c := e.client()
	if c == nil {
		e.setError("no language server for this file")
		return
	}
	uri := e.uri()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		tabSize := e.cfg.TabSize
		if tabSize <= 0 {
			tabSize = 4
		}
		edits, err := c.Formatting(ctx, uri, tabSize)
		e.postLSPResult(lspResult{kind: "format", edits: edits, err: err})
	}()
}

func (e *Editor) requestRename(newName string) {
	c := e.client()
	if c == nil {
		e.setError("no language server for this file")
		return
	}
	uri, pos := e.uri(), e.pos(e.sels.Main().Head)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		edit, err := c.Rename(ctx, uri, pos, newName)
		if err != nil {
			e.postLSPResult(lspResult{kind: "error", err: err})
			return
		}
		var edits []lsp.TextEdit
		if edit != nil {
			edits = edit.Changes[uri]
		}
		e.postLSPResult(lspResult{kind: "rename", edits: edits})
	}()
}

func (e *Editor) applyLSPResult(r lspResult) {
	if r.err != nil {
		e.setError("LSP: " + r.err.Error())
		return
	}
	switch r.kind {
	case "completion":
		items := make([]lsp.CompletionItem, 0, len(r.items))
		for _, it := range r.items {
			if it.Label != "" {
				items = append(items, it)
			}
			if len(items) >= 20 {
				break
			}
		}
		e.completions = items
		e.compSel = 0
		if len(items) == 0 {
			e.setMessage("no completions")
		}
	case "hover":
		msg := strings.Join(strings.Fields(r.message), " ")
		if len(msg) > 240 {
			msg = msg[:240] + "…"
		}
		if msg == "" {
			e.setMessage("no hover info")
		} else {
			e.setMessage(msg)
		}
	case "definition", "references":
		uri := e.uri()
		if len(r.locations) == 0 {
			e.setMessage("no " + r.kind)
			break
		}
		if r.kind == "references" {
			e.setMessage("references: " + locationLabel(r.locations[0], uri))
			break
		}
		loc := r.locations[0]
		if loc.URI == uri {
			target := e.buf.PosFromUTF16(loc.Range.Start.Line, loc.Range.Start.Character)
			e.sels = selection.New(target, target)
			e.syncDesiredCol()
			e.setMessage("jumped to definition")
		} else {
			e.setMessage("definition: " + locationLabel(loc, uri))
		}
	case "format", "rename":
		if len(r.edits) == 0 {
			e.setMessage("no edits")
			break
		}
		edits := make([]buffer.Edit, 0, len(r.edits))
		for _, te := range r.edits {
			start := e.buf.PosFromUTF16(te.Range.Start.Line, te.Range.Start.Character)
			end := e.buf.PosFromUTF16(te.Range.End.Line, te.Range.End.Character)
			edits = append(edits, buffer.Edit{Start: start, End: end, Text: te.NewText})
		}
		sort.Slice(edits, func(i, j int) bool { return edits[i].Start > edits[j].Start })
		before := e.sels
		for _, ed := range edits {
			e.buf.Delete(ed.Start, ed.End)
			if ed.Text != "" {
				e.buf.Insert(ed.Start, ed.Text)
			}
		}
		e.sels = before.Translate(edits)
		e.setMessage(r.kind + ": applied " + strconv.Itoa(len(edits)) + " edits")
	case "error":
		e.setError("LSP: " + r.message)
	}
}

func locationLabel(loc lsp.Location, currentURI string) string {
	path := lsp.PathFromURI(loc.URI)
	if loc.URI == currentURI {
		path = "here"
	}
	return path + ":" + strconv.Itoa(loc.Range.Start.Line+1) + ":" + strconv.Itoa(loc.Range.Start.Character+1)
}

// completionLabels returns the visible completion menu entries.
func (e *Editor) completionLabels() []string {
	out := make([]string, len(e.completions))
	for i, it := range e.completions {
		if it.Detail != "" {
			out[i] = it.Label + "  " + it.Detail
		} else {
			out[i] = it.Label
		}
	}
	return out
}

// acceptCompletion inserts the selected completion item at all selection heads.
func (e *Editor) acceptCompletion() bool {
	if len(e.completions) == 0 || e.compSel < 0 || e.compSel >= len(e.completions) {
		return false
	}
	item := e.completions[e.compSel]
	text := item.InsertText
	if text == "" && item.TextEdit != nil {
		text = item.TextEdit.NewText
	}
	if text == "" {
		text = item.Label
	}
	e.completions = nil
	var edits []buffer.Edit
	for _, s := range e.sels.All() {
		start := e.wordStartBefore(s.Head)
		edits = append(edits, buffer.Edit{Start: start, End: s.Head, Text: text})
	}
	e.applyEdits(edits, false)
	return true
}

func (e *Editor) wordStartBefore(pos int) int {
	p := pos
	for p > 0 {
		r, sz := e.buf.RuneBefore(p)
		if !(isIdentRune(r)) {
			break
		}
		p -= sz
	}
	return p
}

func isIdentRune(r rune) bool {
	return r == '_' || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') ||
		(r >= '0' && r <= '9') || r >= 0x80
}
