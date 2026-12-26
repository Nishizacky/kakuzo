package term

import (
	"os"
	"testing"
)

func TestSizeFallbackOnNonTTY(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	defer w.Close()
	tm := &Terminal{out: r}
	got, err := tm.Size()
	if err != nil {
		t.Fatalf("Size() error = %v, want nil fallback", err)
	}
	if got != FallbackSize {
		t.Fatalf("Size() = %v, want %v", got, FallbackSize)
	}
}
