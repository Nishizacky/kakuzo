package editor

import (
	"os"
	"path/filepath"
	"testing"

	"kakuzo/internal/selection"
)

func TestBufferNextPreviousAndPicker(t *testing.T) {
	dir := t.TempDir()
	first := filepath.Join(dir, "a.txt")
	second := filepath.Join(dir, "b.txt")
	for p, s := range map[string]string{first: "alpha", second: "beta"} {
		if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	e, err := New(first)
	if err != nil {
		t.Fatal(err)
	}
	typeKeys(e, ":o "+second)
	enter(e)
	if len(e.buffers) != 2 || e.Buffer().String() != "beta" {
		t.Fatalf("opened buffers = %d, current = %q", len(e.buffers), e.Buffer().String())
	}
	e.runAction("buffer_previous")
	if e.Buffer().String() != "alpha" {
		t.Fatalf("buffer_previous = %q", e.Buffer().String())
	}
	e.runAction("goto_next_buffer")
	if e.Buffer().String() != "beta" {
		t.Fatalf("goto_next_buffer = %q", e.Buffer().String())
	}
	e.runAction("buffer_picker")
	if !e.pickerActive || len(e.popupLines) != 2 {
		t.Fatalf("buffer picker = %v %v", e.pickerActive, e.popupLines)
	}
	e.pickerSel = 0
	enter(e)
	if e.Buffer().String() != "alpha" || e.pickerActive {
		t.Fatalf("buffer picker selection = %q, active=%v", e.Buffer().String(), e.pickerActive)
	}
	// Re-opening a known path reuses its buffer.
	typeKeys(e, ":o "+second)
	enter(e)
	if len(e.buffers) != 2 {
		t.Fatalf("buffers after reopen = %d, want 2", len(e.buffers))
	}
}

func TestJumplistPickerAndFilePickerInDirectory(t *testing.T) {
	e := NewBuffer("one\ntwo\nthree")
	e.sels = selection.New(0, 0)
	e.runAction("goto_file_end")
	e.jumps = []int{0, 4, 8}
	e.runAction("jumplist_picker")
	if !e.pickerActive || len(e.popupLines) != 3 {
		t.Fatalf("jumplist picker = %v %v", e.pickerActive, e.popupLines)
	}
	e.pickerSel = 1
	enter(e)
	if got := e.Selections().Main().Head; got != 4 {
		t.Fatalf("jumplist jump head = %d, want 4", got)
	}

	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "near.txt"), []byte("nearby"), 0o644); err != nil {
		t.Fatal(err)
	}
	e.Buffer().SetPath(filepath.Join(dir, "current.txt"))
	e.runAction("file_picker_in_current_directory")
	if !e.pickerActive {
		t.Fatal("file_picker_in_current_directory did not open a picker")
	}
	typeKeys(e, "near")
	enter(e)
	if e.Buffer().String() != "nearby" {
		t.Fatalf("opened = %q, want nearby", e.Buffer().String())
	}
}
