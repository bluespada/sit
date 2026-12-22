package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

type Config struct {
	Leader      string            `json:"leader"`
	Colorscheme string            `json:"colorscheme"`
	Graph       string            `json:"graph"`
	WorktreeDir string            `json:"worktree_dir"`
	Theme       map[string]string `json:"theme"`
	Keys        map[string]string `json:"keys"`
}

func (c Config) WorktreeRoot() string {
	if strings.TrimSpace(c.WorktreeDir) == "" {
		return ".worktree"
	}
	return c.WorktreeDir
}

func Save(gitDir string, cfg Config) error {
	if gitDir == "" {
		return nil
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return os.WriteFile(filepath.Join(gitDir, "sit.json"), data, 0o644)
}

func Load(gitDir string) (Config, error) {
	if gitDir == "" {
		return Config{}, nil
	}
	data, err := os.ReadFile(filepath.Join(gitDir, "sit.json"))
	if err != nil {
		if os.IsNotExist(err) {
			return Config{}, nil
		}
		return Config{}, err
	}
	var cfg Config
	if err := json.Unmarshal(data, &cfg); err != nil {
		return Config{}, err
	}
	return cfg, nil
}
