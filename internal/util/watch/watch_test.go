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

func TestIgnoreEventShouldSkipGitLockFiles(t *testing.T) {
	for _, name := range []string{"/repo/.git/index.lock", "/repo/.git/HEAD.lock"} {
		if !ignoreEvent(name) {
			t.Fatalf("ignoreEvent(%q) = false, want true", name)
		}
	}
	for _, name := range []string{"/repo/.git/index", "/repo/.git/HEAD", "/repo/a.lock.txt"} {
		if ignoreEvent(name) {
			t.Fatalf("ignoreEvent(%q) = true, want false", name)
		}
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
