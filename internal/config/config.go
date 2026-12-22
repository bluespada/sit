package config

import (
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"strings"

	"github.com/bluespada/sit/internal/util/resolver"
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

func Load(gitDir string) (Config, error) {
	cfg := Config{}
	global, err := loadFile(resolver.ConfigFile())
	if err != nil {
		return cfg, err
	}
	cfg = merge(cfg, global)
	if gitDir == "" {
		return cfg, nil
	}
	repo, err := loadFile(filepath.Join(gitDir, "sit.json"))
	if err != nil {
		return cfg, err
	}
	return merge(cfg, repo), nil
}

func loadFile(path string) (Config, error) {
	var cfg Config
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return cfg, nil
		}
		return cfg, err
	}
	if err := json.Unmarshal(data, &cfg); err != nil {
		return cfg, err
	}
	return cfg, nil
}

func merge(base, over Config) Config {
	if over.Leader != "" {
		base.Leader = over.Leader
	}
	if over.Colorscheme != "" {
		base.Colorscheme = over.Colorscheme
	}
	if over.Graph != "" {
		base.Graph = over.Graph
	}
	if over.WorktreeDir != "" {
		base.WorktreeDir = over.WorktreeDir
	}
	if len(over.Theme) > 0 {
		merged := maps.Clone(base.Theme)
		if merged == nil {
			merged = map[string]string{}
		}
		maps.Copy(merged, over.Theme)
		base.Theme = merged
	}
	if len(over.Keys) > 0 {
		merged := maps.Clone(base.Keys)
		if merged == nil {
			merged = map[string]string{}
		}
		maps.Copy(merged, over.Keys)
		base.Keys = merged
	}
	return base
}

func SaveGlobal(cfg Config) error {
	path := resolver.ConfigFile()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return os.WriteFile(path, data, 0o644)
}
