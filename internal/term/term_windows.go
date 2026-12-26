//go:build windows

package term

import (
	"errors"
	"syscall"
	"unsafe"
)

const (
	stdInputHandle  = ^uintptr(9)  // -10 (STD_INPUT_HANDLE)
	stdOutputHandle = ^uintptr(10) // -11 (STD_OUTPUT_HANDLE)

	enableProcessedInput       = 0x0001
	enableLineInput            = 0x0002
	enableEchoInput            = 0x0004
	enableWindowInput          = 0x0008
	enableMouseInput           = 0x0010
	enableInsertMode           = 0x0020
	enableQuickEditMode        = 0x0040
	enableExtendedFlags        = 0x0080
	enableVirtualTerminalInput = 0x0200

	enableProcessedOutput           = 0x0001
	enableWrapAtEOLOutput           = 0x0002
	enableVirtualTerminalProcessing = 0x0004
	enableLVBGridWorldwide          = 0x0010
)

var (
	kernel32                    = syscall.NewLazyDLL("kernel32.dll")
	procGetStdHandle            = kernel32.NewProc("GetStdHandle")
	procGetConsoleMode          = kernel32.NewProc("GetConsoleMode")
	procSetConsoleMode          = kernel32.NewProc("SetConsoleMode")
	procSetConsoleOutputCP      = kernel32.NewProc("SetConsoleOutputCP")
	procGetConsoleScreenBufInfo = kernel32.NewProc("GetConsoleScreenBufferInfo")
)

type termState struct {
	inMode  uint32
	outMode uint32
}

type coord struct {
	X, Y int16
}

type smallRect struct {
	Left, Top, Right, Bottom int16
}

type consoleScreenBufferInfo struct {
	Size              coord
	CursorPosition    coord
	Attributes        uint16
	Window            smallRect
	MaximumWindowSize coord
}

func getStdHandle(which uintptr) (syscall.Handle, error) {
	r, _, err := procGetStdHandle.Call(which)
	if r == uintptr(syscall.InvalidHandle) || r == 0 {
		return 0, err
	}
	return syscall.Handle(r), nil
}

func getConsoleMode(h syscall.Handle) (uint32, error) {
	var mode uint32
	r, _, err := procGetConsoleMode.Call(uintptr(h), uintptr(unsafe.Pointer(&mode)))
	if r == 0 {
		return 0, err
	}
	return mode, nil
}

func setConsoleMode(h syscall.Handle, mode uint32) error {
	r, _, err := procSetConsoleMode.Call(uintptr(h), uintptr(mode))
	if r == 0 {
		return err
	}
	return nil
}

func (t *Terminal) enableRaw() error {
	in, err := getStdHandle(stdInputHandle)
	if err != nil {
		return err
	}
	out, err := getStdHandle(stdOutputHandle)
	if err != nil {
		return err
	}
	inMode, err := getConsoleMode(in)
	if err != nil {
		return err
	}
	outMode, err := getConsoleMode(out)
	if err != nil {
		return err
	}
	t.state.inMode = inMode
	t.state.outMode = outMode

	// Windows 10+ emits ANSI/VT sequences when virtual terminal input is on,
	// so the same key parser works on every platform.
	newIn := inMode &^ (enableLineInput | enableEchoInput | enableProcessedInput |
		enableQuickEditMode | enableWindowInput | enableMouseInput | enableInsertMode)
	newIn |= enableExtendedFlags | enableVirtualTerminalInput
	if err := setConsoleMode(in, newIn); err != nil {
		return err
	}
	newOut := outMode | enableProcessedOutput | enableWrapAtEOLOutput |
		enableVirtualTerminalProcessing | enableLVBGridWorldwide
	if err := setConsoleMode(out, newOut); err != nil {
		_ = setConsoleMode(in, inMode)
		return err
	}
	_, _, _ = procSetConsoleOutputCP.Call(65001) // UTF-8
	return nil
}

func (t *Terminal) disableRaw() error {
	in, err := getStdHandle(stdInputHandle)
	if err != nil {
		return err
	}
	out, err := getStdHandle(stdOutputHandle)
	if err != nil {
		return err
	}
	err1 := setConsoleMode(in, t.state.inMode)
	err2 := setConsoleMode(out, t.state.outMode)
	if err1 != nil {
		return err1
	}
	return err2
}

func termSize(fd uintptr) (Size, error) {
	h := syscall.Handle(fd)
	if h == syscall.Handle(stdOutputHandle) {
		var err error
		h, err = getStdHandle(stdOutputHandle)
		if err != nil {
			return Size{}, err
		}
	}
	var info consoleScreenBufferInfo
	r, _, err := procGetConsoleScreenBufInfo.Call(uintptr(h), uintptr(unsafe.Pointer(&info)))
	if r == 0 {
		return Size{}, err
	}
	cols := int(info.Window.Right-info.Window.Left) + 1
	rows := int(info.Window.Bottom-info.Window.Top) + 1
	if cols <= 0 || rows <= 0 {
		return Size{}, errors.New("console has zero size")
	}
	return Size{Cols: cols, Rows: rows}, nil
}

func initConsoleOutput(uintptr) error { return nil }

// NotifyResize returns a channel that never fires on Windows; the editor polls
// the console size on each event instead.
func NotifyResize() (<-chan struct{}, func()) {
	return nil, func() {}
}
