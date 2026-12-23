//go:build windows

package term

import (
	"syscall"
	"testing"
)

// GetStdHandle pseudo-handles are off-by-one easy to get wrong; verify they
// match the values Go's syscall package uses for os.Stdin and os.Stdout.
func TestStdHandleConstants(t *testing.T) {
	// GetStdHandle takes a DWORD, so compare the low 32 bits passed to it.
	in := uintptr(stdInputHandle)
	wantIn := int32(syscall.STD_INPUT_HANDLE)
	if uint32(in) != uint32(wantIn) {
		t.Errorf("stdInputHandle = %d, want %d", uint32(in), uint32(wantIn))
	}
	out := uintptr(stdOutputHandle)
	wantOut := int32(syscall.STD_OUTPUT_HANDLE)
	if uint32(out) != uint32(wantOut) {
		t.Errorf("stdOutputHandle = %d, want %d", uint32(out), uint32(wantOut))
	}
}
