//go:build linux || darwin

package term

import (
	"errors"
	"syscall"
	"unsafe"
)

type termState struct {
	saved syscall.Termios
}

func (t *Terminal) enableRaw() error {
	fd := t.in.Fd()
	var raw syscall.Termios
	if _, _, errno := syscall.Syscall(syscall.SYS_IOCTL, fd, uintptr(ioctlGet), uintptr(unsafe.Pointer(&raw))); errno != 0 {
		return errno
	}
	t.state.saved = raw

	raw.Iflag &^= syscall.IGNBRK | syscall.BRKINT | syscall.PARMRK | syscall.ISTRIP |
		syscall.INLCR | syscall.IGNCR | syscall.ICRNL | syscall.IXON
	raw.Oflag &^= syscall.OPOST
	raw.Lflag &^= syscall.ECHO | syscall.ECHONL | syscall.ICANON | syscall.ISIG | syscall.IEXTEN
	raw.Cflag &^= syscall.CSIZE | syscall.PARENB
	raw.Cflag |= syscall.CS8
	raw.Cc[syscall.VMIN] = 1
	raw.Cc[syscall.VTIME] = 0

	if _, _, errno := syscall.Syscall(syscall.SYS_IOCTL, fd, uintptr(ioctlSet), uintptr(unsafe.Pointer(&raw))); errno != 0 {
		return errno
	}
	return initConsoleOutput(t.out.Fd())
}

func (t *Terminal) disableRaw() error {
	_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, t.in.Fd(), uintptr(ioctlSet), uintptr(unsafe.Pointer(&t.state.saved)))
	if errno != 0 {
		return errno
	}
	return nil
}

func termSize(fd uintptr) (Size, error) {
	var ws struct {
		Row, Col, Xpixel, Ypixel uint16
	}
	if _, _, errno := syscall.Syscall(syscall.SYS_IOCTL, fd, uintptr(ioctlWinsz), uintptr(unsafe.Pointer(&ws))); errno != 0 {
		return Size{}, errno
	}
	if ws.Col == 0 || ws.Row == 0 {
		return Size{}, errors.New("terminal has zero size")
	}
	return Size{Cols: int(ws.Col), Rows: int(ws.Row)}, nil
}

func isTimeout(err error) bool {
	var ne interface{ Timeout() bool }
	return errors.As(err, &ne) && ne.Timeout()
}
