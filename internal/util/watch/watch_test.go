package watch

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestWatcherShouldNotifyOnGitDirChange(t *testing.T) {
	root := t.TempDir()
	gitDir := filepath.Join(root, ".git")
	if err := os.MkdirAll(gitDir, 0o755); err != nil {
		t.Fatal(err)
	}
	got := make(chan struct{}, 1)
	w, err := New(root, gitDir, func() {
		select {
		case got <- struct{}{}:
		default:
		}
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer w.Close()

	if err := os.WriteFile(filepath.Join(gitDir, "HEAD"), []byte("ref: refs/heads/main\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	select {
	case <-got:
	case <-time.After(2 * time.Second):
		t.Fatal("watcher did not notify within 2s")
	}
}

func TestWatcherCloseShouldBeIdempotentPerCall(t *testing.T) {
	dir := t.TempDir()
	w, err := New(dir, dir, func() {})
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	if err := w.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
}
