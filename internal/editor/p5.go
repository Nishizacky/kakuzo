package editor

import (
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"

	"kakuzo/internal/buffer"
	"kakuzo/internal/selection"
	"kakuzo/internal/term"
)

// ---------- T31: Ctrl-w menu ----------

func (e *Editor) startWindowMenu() {
	e.winPending = true
	e.winChord = ""
	e.setMessage("Ctrl-w: nv ns s v h j k l w q o H J K L t")
}

func (e *Editor) handleWinKey(k term.Key) bool {
	if k.Type == term.KeyEsc {
		e.winPending = false
		e.winChord = ""
		e.message = ""
		return true
	}
	if k.Type != term.KeyRune || k.Mod != term.ModNone {
		e.winPending = false
		e.winChord = ""
		return true
	}
	r := k.Rune
	if e.winChord == "n" {
		e.winChord = ""
		e.winPending = false
		switch r {
		case 'v':
			e.splitWindow('v', buffer.New(""))
		case 's':
			e.splitWindow('h', buffer.New(""))
		default:
			e.setError("unknown Ctrl-w n command")
		}
		return true
	}
	switch r {
	case 'n':
		e.winChord = "n"
		e.setMessage("Ctrl-w n: v vertical / s horizontal")
		return true
	case 's':
		e.splitWindow('h', e.buf)
	case 'v':
		e.splitWindow('v', e.buf)
	case 'h', 'j', 'k', 'l', 'w':
		e.moveWindow(byte(r))
	case 'q':
		e.closeWindow()
	case 'o':
		e.closeOtherWindows()
	case 'H', 'J', 'K', 'L':
		dirs := map[rune]byte{'H': 'l', 'J': 'j', 'K': 'k', 'L': 'r'}
		e.swapWindow(dirs[r])
	case 't':
		e.transposeWindow()
	default:
		e.setError("unknown Ctrl-w command: " + string(r))
	}
	e.winPending = false
	e.message = ""
	return true
}

// ---------- T32: :vs / :hs ----------

func (e *Editor) splitOpen(arg string, force bool, dir byte) {
	path := strings.TrimSpace(arg)
	if path == "" {
		e.setError("usage: :vs <path>")
		return
	}
	if strings.HasPrefix(path, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			path = filepath.Join(home, path[2:])
		}
	}
	if e.buf.Dirty() && !force {
		e.setError("no write since last change (use !)")
		return
	}
	b, err := buffer.Load(path)
	if err != nil {
		if !os.IsNotExist(err) {
			e.setError("open: " + err.Error())
			return
		}
		b = buffer.New("")
		b.SetPath(path)
	}
	e.splitWindow(dir, b)
}

// ---------- T34: Space f — fuzzy file picker ----------

func fuzzyMatch(query, name string) bool {
	q := []rune(strings.ToLower(query))
	n := []rune(strings.ToLower(name))
	i := 0
	for _, r := range n {
		if i < len(q) && q[i] == r {
			i++
		}
	}
	return i == len(q)
}

func (e *Editor) startPicker() {
	var files []string
	_ = filepath.WalkDir(".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		name := d.Name()
		if d.IsDir() {
			if name != "." && strings.HasPrefix(name, ".") {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.HasPrefix(name, ".") || len(files) >= 500 {
			return nil
		}
		files = append(files, strings.TrimPrefix(path, "./"))
		return nil
	})
	sort.Strings(files)
	e.pickerFiles = files
	e.pickerQuery = ""
	e.pickerSel = 0
	e.pickerActive = true
	e.updatePickerPopup()
}

func (e *Editor) filteredPickerFiles() []string {
	var out []string
	for _, f := range e.pickerFiles {
		if fuzzyMatch(e.pickerQuery, f) {
			out = append(out, f)
		}
	}
	return out
}

func (e *Editor) updatePickerPopup() {
	files := e.filteredPickerFiles()
	if e.pickerSel >= len(files) {
		e.pickerSel = len(files) - 1
	}
	if e.pickerSel < 0 {
		e.pickerSel = 0
	}
	lines := make([]string, 0, len(files))
	for i, f := range files {
		marker := "  "
		if i == e.pickerSel {
			marker = "> "
		}
		lines = append(lines, marker+f)
	}
	e.popupTitle = "file: " + e.pickerQuery
	e.popupLines = lines
}

func (e *Editor) closePicker() {
	e.pickerActive = false
	e.popupLines = nil
	e.popupTitle = ""
	e.message = ""
}

func (e *Editor) openPicked(path string, split byte) {
	if e.buf.Dirty() {
		e.setError("no write since last change (use :o!)")
		return
	}
	b, err := buffer.Load(path)
	if err != nil {
		e.setError("open: " + err.Error())
		return
	}
	e.saveActiveWindow()
	if split != 0 {
		e.splitWindow(split, b)
		e.closePicker()
		return
	}
	e.buf = b
	e.sels = selection.New(0, 0)
	e.scroll = 0
	e.desiredCol = 0
	e.activeWin.buf = b
	e.activeWin.sels = e.sels
	e.stopLSP()
	e.startLSP()
	e.closePicker()
	e.setMessage("opened " + displayPath(path))
}

func (e *Editor) handlePickerKey(k term.Key) bool {
	switch {
	case k.Type == term.KeyEsc:
		e.closePicker()
		return true
	case k.Type == term.KeyBackspace:
		r := []rune(e.pickerQuery)
		if len(r) > 0 {
			e.pickerQuery = string(r[:len(r)-1])
		}
		e.pickerSel = 0
		e.updatePickerPopup()
		return true
	case k.Type == term.KeyUp:
		if e.pickerSel > 0 {
			e.pickerSel--
		}
		e.updatePickerPopup()
		return true
	case k.Type == term.KeyDown:
		if e.pickerSel+1 < len(e.filteredPickerFiles()) {
			e.pickerSel++
		}
		e.updatePickerPopup()
		return true
	case k.Type == term.KeyEnter, k.IsCtrl('v'), k.IsCtrl('s'):
		files := e.filteredPickerFiles()
		if len(files) == 0 {
			e.setError("no matching files")
			return true
		}
		path := files[minInt(e.pickerSel, len(files)-1)]
		split := byte(0)
		if k.IsCtrl('v') {
			split = 'v'
		} else if k.IsCtrl('s') {
			split = 'h'
		}
		e.openPicked(path, split)
		return true
	case k.Type == term.KeyRune && k.Mod == term.ModNone:
		e.pickerQuery += string(k.Rune)
		e.pickerSel = 0
		e.updatePickerPopup()
		return true
	}
	return false
}

// ---------- T35–T37: shell integration ----------

func runShellCommand(command string, stdin string) (string, error) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("cmd", "/C", command)
	default:
		shell := os.Getenv("SHELL")
		if shell == "" {
			shell = "sh"
		}
		cmd = exec.Command(shell, "-c", command)
	}
	if stdin != "" {
		cmd.Stdin = strings.NewReader(stdin)
	}
	out, err := cmd.CombinedOutput()
	return strings.TrimRight(string(out), "\r\n"), err
}

func (e *Editor) shellOutput(command string) (string, bool) {
	out, err := runShellCommand(command, "")
	if err != nil {
		e.setError("shell: " + err.Error())
		return "", false
	}
	return out, true
}

func (e *Editor) showShellPopup(command string) {
	out, ok := e.shellOutput(command)
	if !ok {
		return
	}
	e.popupTitle = ":sh " + command
	e.popupLines = strings.Split(out, "\n")
	e.setMessage("shell output")
}

func (e *Editor) insertCommandOutput(command string, before bool) {
	out, ok := e.shellOutput(command)
	if !ok {
		return
	}
	var edits []buffer.Edit
	for _, s := range e.sels.All() {
		pos := s.Start()
		if !before {
			pos = s.End()
		}
		edits = append(edits, buffer.Edit{Start: pos, End: pos, Text: out})
	}
	e.applyEdits(edits, false)
	e.setMessage("inserted command output")
}

func (e *Editor) filterSelections(command string, outputOnly bool) {
	sel := e.nonEmptySelections()
	if len(sel) == 0 {
		e.setError("empty selection")
		return
	}
	var edits []buffer.Edit
	var results []string
	for _, s := range sel {
		input := e.buf.Slice(s.Start(), s.End())
		out, err := runShellCommand(command, input)
		if err != nil {
			e.setError("shell: " + err.Error())
			return
		}
		if strings.HasSuffix(input, "\n") && !strings.HasSuffix(out, "\n") {
			out += "\n" // keep the trailing line break of a line selection
		}
		results = append(results, out)
		if !outputOnly {
			edits = append(edits, buffer.Edit{Start: s.Start(), End: s.End(), Text: out})
		}
	}
	if outputOnly {
		e.popupTitle = ":pipe-to " + command
		e.popupLines = results
		return
	}
	e.applyEdits(edits, false)
	e.setMessage("filtered " + itoaN(len(sel)) + " selection(s)")
}
