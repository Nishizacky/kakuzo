//go:build !linux && !darwin && !windows

package term

import (
	"errors"
	"os"
)

type termState struct{}

func (t *Terminal) enableRaw() error {
	return errors.New("raw terminal mode is not supported on this OS")
}
func (t *Terminal) disableRaw() error { return nil }
func termSize(uintptr) (Size, error) {
	return Size{}, errors.New("terminal size is not supported on this OS")
}
func isTimeout(err error) bool        { return errors.Is(err, os.ErrDeadlineExceeded) }
func initConsoleOutput(uintptr) error { return nil }
func NotifyResize() (<-chan struct{}, func()) {
	return nil, func() {}
}
