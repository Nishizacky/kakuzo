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
	Declaration(ctx context.Context, uri string, pos lsp.Position) ([]lsp.Location, error)
	TypeDefinition(ctx context.Context, uri string, pos lsp.Position) ([]lsp.Location, error)
	Implementation(ctx context.Context, uri string, pos lsp.Position) ([]lsp.Location, error)
	References(ctx context.Context, uri string, pos lsp.Position) ([]lsp.Location, error)
	Rename(ctx context.Context, uri string, pos lsp.Position, newName string) (*lsp.WorkspaceEdit, error)
	Formatting(ctx context.Context, uri string, tabSize int) ([]lsp.TextEdit, error)
	RangeFormatting(ctx context.Context, uri string, rng lsp.Range, tabSize int) ([]lsp.TextEdit, error)
	CodeAction(ctx context.Context, uri string, rng lsp.Range, diags []lsp.Diagnostic) ([]lsp.CodeAction, error)
	SignatureHelp(ctx context.Context, uri string, pos lsp.Position) (*lsp.SignatureHelp, error)
	WorkspaceSymbol(ctx context.Context, query string) ([]lsp.SymbolInformation, error)
	DocumentSymbol(ctx context.Context, uri string) ([]lsp.SymbolInformation, error)
	Name() string
}

type lspResult struct {
	kind        string
	message     string
	items       []lsp.CompletionItem
	locations   []lsp.Location
	edits       []lsp.TextEdit
	codeActions []lsp.CodeAction
	signatures  []string
	symbols     []lsp.SymbolInformation
	err         error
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
		e.lspDiagList = p.Diagnostics
		if e.lspWorkspaceDiags == nil {
			e.lspWorkspaceDiags = map[string][]lsp.Diagnostic{}
		}
		if len(p.Diagnostics) == 0 {
			delete(e.lspWorkspaceDiags, p.URI)
		} else {
			e.lspWorkspaceDiags[p.URI] = p.Diagnostics
		}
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

// requestLSP runs fn against the active language server in the background
// and posts its result back to the editor event loop.
func (e *Editor) requestLSP(timeout time.Duration, fn func(context.Context, lspClient) lspResult) {
	c := e.client()
	if c == nil {
		e.setError("no language server for this file")
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), timeout)
		defer cancel()
		e.postLSPResult(fn(ctx, c))
	}()
}

func (e *Editor) requestCompletion() {
	uri, pos := e.uri(), e.pos(e.sels.Main().Head)
	e.requestLSP(2*time.Second, func(ctx context.Context, c lspClient) lspResult {
		items, err := c.Completion(ctx, uri, pos)
		return lspResult{kind: "completion", items: items, err: err}
	})
}

func (e *Editor) requestHover() {
	uri, pos := e.uri(), e.pos(e.sels.Main().Head)
	e.requestLSP(2*time.Second, func(ctx context.Context, c lspClient) lspResult {
		text, err := c.Hover(ctx, uri, pos)
		return lspResult{kind: "hover", message: text, err: err}
	})
}

func (e *Editor) requestDefinition() {
	uri, pos := e.uri(), e.pos(e.sels.Main().Head)
	e.requestLSP(2*time.Second, func(ctx context.Context, c lspClient) lspResult {
		locs, err := c.Definition(ctx, uri, pos)
		return lspResult{kind: "definition", locations: locs, err: err}
	})
}

func (e *Editor) requestReferences() {
	uri, pos := e.uri(), e.pos(e.sels.Main().Head)
	e.requestLSP(2*time.Second, func(ctx context.Context, c lspClient) lspResult {
		locs, err := c.References(ctx, uri, pos)
		return lspResult{kind: "references", locations: locs, err: err}
	})
}

// requestLocationKind sends one of the LSP navigation requests and tags its
// result with kind so applyLSPResult can jump or show a picker.
func (e *Editor) requestLocationKind(kind string) {
	uri, pos := e.uri(), e.pos(e.sels.Main().Head)
	e.requestLSP(2*time.Second, func(ctx context.Context, c lspClient) lspResult {
		var locs []lsp.Location
		var err error
		switch kind {
		case "declaration":
			locs, err = c.Declaration(ctx, uri, pos)
		case "type-definition":
			locs, err = c.TypeDefinition(ctx, uri, pos)
		case "implementation":
			locs, err = c.Implementation(ctx, uri, pos)
		case "reference":
			locs, err = c.References(ctx, uri, pos)
		}
		return lspResult{kind: kind, locations: locs, err: err}
	})
}

func (e *Editor) requestCodeAction() {
	uri := e.uri()
	main := e.sels.Main()
	start, end := main.Start(), main.End()
	line, _ := e.buf.LineCol(start)
	endLine, _ := e.buf.LineCol(end)
	rng := lsp.Range{
		Start: e.pos(start),
		End:   e.pos(end),
	}
	var diags []lsp.Diagnostic
	for _, d := range e.lspDiagList {
		if d.Range.Start.Line >= line && d.Range.Start.Line <= endLine {
			diags = append(diags, d)
		}
	}
	e.requestLSP(3*time.Second, func(ctx context.Context, c lspClient) lspResult {
		actions, err := c.CodeAction(ctx, uri, rng, diags)
		return lspResult{kind: "code-actions", codeActions: actions, err: err}
	})
}

func (e *Editor) requestSignatureHelp() {
	uri, pos := e.uri(), e.pos(e.sels.Main().Head)
	e.requestLSP(2*time.Second, func(ctx context.Context, c lspClient) lspResult {
		help, err := c.SignatureHelp(ctx, uri, pos)
		var labels []string
		if help != nil {
			for _, sig := range help.Signatures {
				labels = append(labels, sig.Label)
			}
		}
		return lspResult{kind: "signature-help", signatures: labels, err: err}
	})
}

func (e *Editor) requestDocumentSymbol() {
	uri := e.uri()
	e.requestLSP(3*time.Second, func(ctx context.Context, c lspClient) lspResult {
		symbols, err := c.DocumentSymbol(ctx, uri)
		return lspResult{kind: "document-symbols", symbols: symbols, err: err}
	})
}

func (e *Editor) requestReferencesToSelections() {
	uri, pos := e.uri(), e.pos(e.sels.Main().Head)
	e.requestLSP(2*time.Second, func(ctx context.Context, c lspClient) lspResult {
		locs, err := c.References(ctx, uri, pos)
		return lspResult{kind: "references-select", locations: locs, err: err}
	})
}

func (e *Editor) requestWorkspaceSymbol(query string) {
	e.requestLSP(3*time.Second, func(ctx context.Context, c lspClient) lspResult {
		symbols, err := c.WorkspaceSymbol(ctx, query)
		return lspResult{kind: "workspace-symbols", symbols: symbols, err: err}
	})
}

func (e *Editor) requestFormat(selectionOnly bool) {
	uri := e.uri()
	tabSize := e.cfg.TabSize
	if tabSize <= 0 {
		tabSize = 4
	}
	var rng lsp.Range
	if selectionOnly {
		main := e.sels.Main()
		if !main.Empty() {
			rng = lsp.Range{Start: e.pos(main.Start()), End: e.pos(main.End())}
		} else {
			selectionOnly = false
		}
	}
	e.requestLSP(3*time.Second, func(ctx context.Context, c lspClient) lspResult {
		var edits []lsp.TextEdit
		var err error
		if selectionOnly {
			edits, err = c.RangeFormatting(ctx, uri, rng, tabSize)
		} else {
			edits, err = c.Formatting(ctx, uri, tabSize)
		}
		return lspResult{kind: "format", edits: edits, err: err}
	})
}

func (e *Editor) requestRename(newName string) {
	uri, pos := e.uri(), e.pos(e.sels.Main().Head)
	e.requestLSP(2*time.Second, func(ctx context.Context, c lspClient) lspResult {
		edit, err := c.Rename(ctx, uri, pos, newName)
		if err != nil {
			return lspResult{kind: "error", err: err}
		}
		var edits []lsp.TextEdit
		if edit != nil {
			edits = edit.Changes[uri]
		}
		return lspResult{kind: "rename", edits: edits}
	})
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
			if strings.Contains(r.message, "\n") {
				e.popupTitle = "hover"
				e.popupLines = strings.Split(r.message, "\n")
			}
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
	case "declaration", "type-definition", "implementation", "reference":
		e.applyLocationResult(r.kind, r.locations)
	case "format", "rename":
		if len(r.edits) == 0 {
			e.setMessage("no edits")
			break
		}
		e.applyLSPEdits(r.edits)
		e.setMessage(r.kind + ": applied " + strconv.Itoa(len(r.edits)) + " edits")
	case "code-actions":
		e.startCodeActionPicker(r.codeActions)
	case "signature-help":
		if len(r.signatures) == 0 {
			e.setMessage("no signature help")
			break
		}
		msg := strings.Join(strings.Fields(r.signatures[0]), " ")
		e.setMessage(msg)
		if len(r.signatures) > 1 {
			e.popupTitle = "signatures"
			e.popupLines = r.signatures
		}
	case "workspace-symbols":
		e.startSymbolPicker(r.symbols)
	case "document-symbols":
		e.startSymbolPicker(r.symbols)
	case "references-select":
		uri := e.uri()
		var items []selection.Selection
		for _, loc := range r.locations {
			if loc.URI != uri {
				continue
			}
			start := e.buf.PosFromUTF16(loc.Range.Start.Line, loc.Range.Start.Character)
			end := e.buf.PosFromUTF16(loc.Range.End.Line, loc.Range.End.Character)
			if end > start {
				items = append(items, selection.Selection{Anchor: start, Head: end})
			}
		}
		if len(items) == 0 {
			e.setMessage("no references in this file")
			break
		}
		e.sels = selection.FromRanges(items, 0)
		e.syncDesiredCol()
		e.setMessage("selected " + strconv.Itoa(len(items)) + " reference(s)")
	case "error":
		e.setError("LSP: " + r.message)
	}
}

// applyLSPEdits applies TextEdits belonging to the current buffer as one
// undoable transaction, translating selections through it.
func (e *Editor) applyLSPEdits(edits []lsp.TextEdit) {
	out := make([]buffer.Edit, 0, len(edits))
	for _, te := range edits {
		start := e.buf.PosFromUTF16(te.Range.Start.Line, te.Range.Start.Character)
		end := e.buf.PosFromUTF16(te.Range.End.Line, te.Range.End.Character)
		if end < start {
			continue
		}
		out = append(out, buffer.Edit{Start: start, End: end, Text: te.NewText})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Start != out[j].Start {
			return out[i].Start < out[j].Start
		}
		return out[i].End < out[j].End
	})
	e.applyEdits(out, false)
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
