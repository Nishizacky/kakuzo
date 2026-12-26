//go:build linux || darwin

package term

import (
	"os"
	"syscall"
	"testing"
	"time"
)

func TestNotifyResize(t *testing.T) {
	ch, stop := NotifyResize()
	if err := syscall.Kill(os.Getpid(), syscall.SIGWINCH); err != nil {
		t.Fatal(err)
	}
	select {
	case <-ch:
	case <-time.After(time.Second):
		t.Fatal("no resize notification")
	}
	stop()
	stop() // must be idempotent
	select {
	case _, ok := <-ch:
		if !ok {
			t.Fatal("resize channel must not be closed")
		}
	default:
	}
}
