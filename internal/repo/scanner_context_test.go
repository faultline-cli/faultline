package repo

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestScannerUsesCallerCancellation(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, ".git"), 0o700); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	scanner, err := NewScannerContext(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	_, err = scanner.Run("status", "--short")
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("caller cancellation lost: %v", err)
	}
}
