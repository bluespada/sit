package projects

import (
	"os"
	"path/filepath"
	"testing"
)

func isolateState(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("SIT_STATE_DIR", dir)
	return dir
}

func TestTouchShouldRecordMostRecentFirst(t *testing.T) {
	isolateState(t)
	first := t.TempDir()
	second := t.TempDir()
	history := Load()

	history.Touch(first)
	history.Touch(second)
	history.Touch(first)

	entries := Load().List()
	if len(entries) != 2 || entries[0].Path != filepath.Clean(first) || entries[1].Path != filepath.Clean(second) {
		t.Fatalf("entries = %+v", entries)
	}
}

func TestListShouldSkipMissingDirectories(t *testing.T) {
	isolateState(t)
	gone := filepath.Join(t.TempDir(), "gone")
	history := Load()
	history.Touch(gone)

	if got := history.List(); len(got) != 0 {
		t.Fatalf("entries = %+v, want none", got)
	}
}

func TestRemoveShouldForgetProject(t *testing.T) {
	isolateState(t)
	dir := t.TempDir()
	history := Load()
	history.Touch(dir)

	history.Remove(dir)

	if got := Load().List(); len(got) != 0 {
		t.Fatalf("entries = %+v, want none", got)
	}
}

func TestHistoryShouldPersistToStateDir(t *testing.T) {
	state := isolateState(t)
	dir := t.TempDir()
	Load().Touch(dir)

	data, err := os.ReadFile(filepath.Join(state, "projects.json"))
	if err != nil {
		t.Fatalf("read history: %v", err)
	}
	if len(data) == 0 {
		t.Fatal("history file is empty")
	}
}
