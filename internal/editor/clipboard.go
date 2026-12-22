package editor

import (
	"os/exec"
	"runtime"
	"strings"
)

// Clipboard helpers are package variables so headless tests can replace them.
var clipboardCopy = defaultClipboardCopy
var clipboardPaste = defaultClipboardPaste

// runClipboard tries each command in order until one succeeds.
func runClipboard(input string, commands ...[]string) (string, error) {
	var lastErr error
	for _, args := range commands {
		cmd := exec.Command(args[0], args[1:]...)
		cmd.Stdin = strings.NewReader(input)
		out, err := cmd.Output()
		if err == nil {
			return string(out), nil
		}
		lastErr = err
	}
	if lastErr == nil {
		lastErr = exec.ErrNotFound
	}
	return "", lastErr
}

func defaultClipboardCopy(text string) error {
	var commands [][]string
	switch runtime.GOOS {
	case "darwin":
		commands = [][]string{{"pbcopy"}}
	case "windows":
		commands = [][]string{{"clip"}}
	default:
		commands = [][]string{
			{"wl-copy"},
			{"xclip", "-selection", "clipboard"},
			{"xsel", "--clipboard", "--input"},
		}
	}
	_, err := runClipboard(text, commands...)
	return err
}

func defaultClipboardPaste() (string, error) {
	var commands [][]string
	switch runtime.GOOS {
	case "darwin":
		commands = [][]string{{"pbpaste"}}
	case "windows":
		commands = [][]string{{"powershell.exe", "-NoProfile", "-Command", "Get-Clipboard"}}
	default:
		commands = [][]string{
			{"wl-paste"},
			{"xclip", "-selection", "clipboard", "-o"},
			{"xsel", "--clipboard", "--output"},
		}
	}
	out, err := runClipboard("", commands...)
	if err != nil {
		return "", err
	}
	out = strings.TrimSuffix(out, "\n")
	out = strings.TrimSuffix(out, "\r")
	return out, nil
}
