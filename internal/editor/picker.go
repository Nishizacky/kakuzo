package editor

import (
	"io/fs"
	"path/filepath"
	"sort"
	"strings"

	"kakuzo/internal/buffer"
	"kakuzo/internal/selection"
	"kakuzo/internal/term"
)

// pickerItem is one entry in a fuzzy picker. Either action or path is executed
// when the entry is accepted; path items jump to pos (a byte offset in path).
type pickerItem struct {
	label  string
	path   string
	pos    int
	action func(*Editor)
}

// openPicker activates a fuzzy picker for items of the given kind.
func (e *Editor) openPicker(kind string, items []pickerItem) {
	e.pickerActive = true
	e.pickerKind = kind
	e.pickerItems = items
	e.pickerQuery = ""
	e.pickerSel = 0
	e.lastPickerKind = kind
	e.lastPickerItems = items
	e.updatePickerPopup()
}

func (e *Editor) filteredPickerItems() []pickerItem {
	var out []pickerItem
	for _, it := range e.pickerItems {
		if fuzzyMatch(e.pickerQuery, it.label) {
			out = append(out, it)
		}
	}
	return out
}

func (e *Editor) updatePickerPopup() {
	items := e.filteredPickerItems()
	if e.pickerSel >= len(items) {
		e.pickerSel = len(items) - 1
	}
	if e.pickerSel < 0 {
		e.pickerSel = 0
	}
	lines := make([]string, 0, len(items))
	for i, it := range items {
		marker := "  "
		if i == e.pickerSel {
			marker = "> "
		}
		lines = append(lines, marker+it.label)
	}
	e.popupTitle = e.pickerKind + ": " + e.pickerQuery
	e.popupLines = lines
}

func (e *Editor) closePicker() {
	e.pickerActive = false
	e.pickerKind = ""
	e.pickerItems = nil
	e.popupLines = nil
	e.popupTitle = ""
	e.message = ""
}

// startPicker opens the fuzzy file picker in the current directory.
func (e *Editor) startPicker() { e.startFilePicker(".") }

// startFilePicker walks dir and lists matching files.
func (e *Editor) startFilePicker(dir string) {
	if dir == "" {
		dir = "."
	}
	var files []string
	_ = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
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
	items := make([]pickerItem, 0, len(files))
	for _, f := range files {
		items = append(items, pickerItem{label: f, path: f})
	}
	e.openPicker("file", items)
}

func (e *Editor) handlePickerKey(k term.Key) bool {
	n := len(e.filteredPickerItems())
	switch {
	case k.Type == term.KeyEsc, k.IsCtrl('c'):
		e.closePicker()
		return true
	case k.Type == term.KeyBackspace:
		e.pickerQuery = trimLastRune(e.pickerQuery)
		e.pickerSel = 0
		e.updatePickerPopup()
		return true
	case k.Type == term.KeyUp, k.IsCtrl('p'),
		k.Type == term.KeyTab && k.Mod&term.ModShift != 0:
		if e.pickerSel > 0 {
			e.pickerSel--
		}
		e.updatePickerPopup()
		return true
	case k.Type == term.KeyDown, k.IsCtrl('n'):
		if e.pickerSel+1 < n {
			e.pickerSel++
		}
		e.updatePickerPopup()
		return true
	case k.Type == term.KeyPgUp, k.IsCtrl('u'):
		e.pickerSel -= 10
		if e.pickerSel < 0 {
			e.pickerSel = 0
		}
		e.updatePickerPopup()
		return true
	case k.Type == term.KeyPgDn, k.IsCtrl('d'):
		e.pickerSel += 10
		if e.pickerSel >= n {
			e.pickerSel = max(0, n-1)
		}
		e.updatePickerPopup()
		return true
	case k.Type == term.KeyHome:
		e.pickerSel = 0
		e.updatePickerPopup()
		return true
	case k.Type == term.KeyEnd:
		e.pickerSel = max(0, n-1)
		e.updatePickerPopup()
		return true
	case k.Type == term.KeyEnter, k.IsCtrl('v'), k.IsCtrl('s'):
		items := e.filteredPickerItems()
		if len(items) == 0 {
			e.setError("no matching items")
			return true
		}
		it := items[min(e.pickerSel, len(items)-1)]
		split := byte(0)
		if k.IsCtrl('v') {
			split = 'v'
		} else if k.IsCtrl('s') {
			split = 'h'
		}
		if e.pickerKind == "file" && split != 0 {
			e.openPicked(it.path, split)
			return true
		}
		e.acceptPickerItem(it)
		return true
	case k.Type == term.KeyRune && k.Mod == term.ModNone:
		e.pickerQuery += string(k.Rune)
		e.pickerSel = 0
		e.updatePickerPopup()
		return true
	}
	return false
}

func (e *Editor) acceptPickerItem(it pickerItem) {
	if it.action != nil {
		e.closePicker()
		it.action(e)
		return
	}
	if it.path != "" {
		e.openLocation(it.path, it.pos)
		return
	}
	e.closePicker()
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
	e.ensureBuffer(b)
	if split != 0 {
		e.splitWindow(split, b)
		e.closePicker()
		return
	}
	e.setActiveBuffer(b)
	e.closePicker()
	e.setMessage("opened " + displayPath(path))
}

// openLocation jumps to pos in path, opening the file if needed.
func (e *Editor) openLocation(path string, pos int) {
	if path != "" && !samePath(path, e.buf.Path()) {
		if e.buf.Dirty() {
			e.setError("no write since last change (use :o!)")
			return
		}
		b, err := buffer.Load(path)
		if err != nil {
			e.setError("open: " + err.Error())
			return
		}
		e.setActiveBuffer(b)
	}
	pos = min(max(pos, 0), e.buf.Len())
	e.pushJump(e.sels.Main().Head)
	e.sels = selection.New(pos, pos)
	e.syncDesiredCol()
	e.closePicker()
}
