package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadShouldReturnZeroConfigWhenFileMissing(t *testing.T) {
	cfg, err := Load(t.TempDir())

	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(cfg.Theme) != 0 || len(cfg.Keys) != 0 {
		t.Fatalf("cfg = %+v, want empty", cfg)
	}
}

func TestLoadShouldReadThemeAndKeys(t *testing.T) {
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

func TestLoadShouldRejectInvalidJSON(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "sit.json"), []byte("{not json"), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}

	if _, err := Load(dir); err == nil {
		t.Fatal("Load should reject invalid JSON")
	}
}
