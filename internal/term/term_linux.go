//go:build linux

package term

// Linux termios ioctl requests.
const (
	ioctlGet   = 0x5401 // TCGETS
	ioctlSet   = 0x5402 // TCSETS
	ioctlWinsz = 0x5413 // TIOCGWINSZ
)

func initConsoleOutput(uintptr) error { return nil }
