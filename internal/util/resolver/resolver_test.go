package resolver

import (
	"path/filepath"
	"runtime"
	"testing"
)

func TestConfigDirShouldPreferSitOverride(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("SIT_CONFIG_DIR", dir)

	if got := ConfigDir(); got != dir {
		t.Fatalf("ConfigDir = %q, want %q", got, dir)
	}
}

func TestStateDirShouldPreferSitOverride(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("SIT_STATE_DIR", dir)

	if got := StateDir(); got != dir {
		t.Fatalf("StateDir = %q, want %q", got, dir)
	}
	if got := ProjectsFile(); got != filepath.Join(dir, "projects.json") {
		t.Fatalf("ProjectsFile = %q", got)
	}
}

func TestDirsShouldRespectXDGOnUnix(t *testing.T) {
	if runtime.GOOS == "windows" || runtime.GOOS == "darwin" {
		t.Skip("XDG only applies to unix desktops")
	}
	config := t.TempDir()
	state := t.TempDir()
	t.Setenv("SIT_CONFIG_DIR", "")
	t.Setenv("SIT_STATE_DIR", "")
	t.Setenv("XDG_CONFIG_HOME", config)
	t.Setenv("XDG_STATE_HOME", state)

	if got := ConfigDir(); got != filepath.Join(config, "sit") {
		t.Fatalf("ConfigDir = %q, want %q", got, filepath.Join(config, "sit"))
	}
	if got := StateDir(); got != filepath.Join(state, "sit") {
		t.Fatalf("StateDir = %q, want %q", got, filepath.Join(state, "sit"))
	}
}
