package config

import (
	"os"
	"path/filepath"
	"testing"
)

func isolateConfig(t *testing.T) {
	t.Helper()
	t.Setenv("SIT_CONFIG_DIR", t.TempDir())
}

func TestLoadShouldReturnZeroConfigWhenFileMissing(t *testing.T) {
	isolateConfig(t)
	cfg, err := Load(t.TempDir())

	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(cfg.Theme) != 0 || len(cfg.Keys) != 0 {
		t.Fatalf("cfg = %+v, want empty", cfg)
	}
}

func TestLoadShouldReadThemeAndKeys(t *testing.T) {
	isolateConfig(t)
	dir := t.TempDir()
	data := `{"theme":{"added":"#000000"},"keys":{"stage":"enter"},"colorscheme":"tokyo-night"}`
	if err := os.WriteFile(filepath.Join(dir, "sit.json"), []byte(data), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}

	cfg, err := Load(dir)

	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Theme["added"] != "#000000" || cfg.Keys["stage"] != "enter" || cfg.Colorscheme != "tokyo-night" {
		t.Fatalf("cfg = %+v", cfg)
	}
}

func TestLoadShouldMergeGlobalConfigWithRepoOverride(t *testing.T) {
	configDir := t.TempDir()
	t.Setenv("SIT_CONFIG_DIR", configDir)
	global := `{"colorscheme":"nord","graph":"box","theme":{"added":"#111111"}}`
	if err := os.WriteFile(filepath.Join(configDir, "config.json"), []byte(global), 0o644); err != nil {
		t.Fatalf("write global: %v", err)
	}
	dir := t.TempDir()
	repo := `{"theme":{"removed":"#222222"},"keys":{"stage":"enter"}}`
	if err := os.WriteFile(filepath.Join(dir, "sit.json"), []byte(repo), 0o644); err != nil {
		t.Fatalf("write repo: %v", err)
	}

	cfg, err := Load(dir)

	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Colorscheme != "nord" || cfg.Graph != "box" {
		t.Fatalf("cfg = %+v, want global scalars", cfg)
	}
	if cfg.Theme["added"] != "#111111" || cfg.Theme["removed"] != "#222222" {
		t.Fatalf("theme = %+v, want merged keys", cfg.Theme)
	}
	if cfg.Keys["stage"] != "enter" {
		t.Fatalf("keys = %+v", cfg.Keys)
	}
}

func TestLoadShouldRejectInvalidJSON(t *testing.T) {
	isolateConfig(t)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "sit.json"), []byte("{not json"), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}

	if _, err := Load(dir); err == nil {
		t.Fatal("Load should reject invalid JSON")
	}
}
