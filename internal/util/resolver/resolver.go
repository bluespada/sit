package resolver

import (
	"os"
	"path/filepath"
	"runtime"
)

func ConfigDir() string {
	if value := os.Getenv("SIT_CONFIG_DIR"); value != "" {
		return value
	}
	if runtime.GOOS == "windows" || runtime.GOOS == "darwin" {
		if dir, err := os.UserConfigDir(); err == nil {
			return filepath.Join(dir, "sit")
		}
	}
	if value := os.Getenv("XDG_CONFIG_HOME"); value != "" {
		return filepath.Join(value, "sit")
	}
	if home, err := os.UserHomeDir(); err == nil {
		return filepath.Join(home, ".config", "sit")
	}
	return "sit"
}

func StateDir() string {
	if value := os.Getenv("SIT_STATE_DIR"); value != "" {
		return value
	}
	switch runtime.GOOS {
	case "windows":
		if dir, err := os.UserCacheDir(); err == nil {
			return filepath.Join(dir, "sit")
		}
	case "darwin":
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, "Library", "Application Support", "sit")
		}
	}
	if value := os.Getenv("XDG_STATE_HOME"); value != "" {
		return filepath.Join(value, "sit")
	}
	if home, err := os.UserHomeDir(); err == nil {
		return filepath.Join(home, ".local", "state", "sit")
	}
	return "sit"
}

func ProjectsFile() string {
	return filepath.Join(StateDir(), "projects.json")
}

func ThemesDir() string {
	return filepath.Join(ConfigDir(), "themes")
}

func KeybindFile() string {
	return filepath.Join(ConfigDir(), "keybind.json")
}

func ConfigFile() string {
	return filepath.Join(ConfigDir(), "config.json")
}
