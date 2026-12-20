package config

import (
	"encoding/json"
	"os"
	"path/filepath"
)

type Config struct {
	Leader string            `json:"leader"`
	Graph  string            `json:"graph"`
	Theme  map[string]string `json:"theme"`
	Keys   map[string]string `json:"keys"`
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
