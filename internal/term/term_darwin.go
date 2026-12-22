//go:build darwin

package term

import "syscall"

const (
	ioctlGet   = syscall.TIOCGETA
	ioctlSet   = syscall.TIOCSETA
	ioctlWinsz = syscall.TIOCGWINSZ
)

func initConsoleOutput(uintptr) error { return nil }
