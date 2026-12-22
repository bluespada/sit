package projects

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/bluespada/sit/internal/util/resolver"
)

type Entry struct {
	Path     string    `json:"path"`
	OpenedAt time.Time `json:"opened_at"`
}

type History struct {
	path    string
	entries []Entry
}

func Load() *History {
	history := &History{path: resolver.ProjectsFile()}
	data, err := os.ReadFile(history.path)
	if err != nil {
		return history
	}
	var entries []Entry
	if json.Unmarshal(data, &entries) == nil {
		history.entries = entries
	}
	return history
}

func (h *History) List() []Entry {
	out := make([]Entry, 0, len(h.entries))
	for _, entry := range h.entries {
		if _, err := os.Stat(entry.Path); err != nil {
			continue
		}
		out = append(out, entry)
	}
	slices.SortStableFunc(out, func(a, b Entry) int {
		return b.OpenedAt.Compare(a.OpenedAt)
	})
	return out
}

func (h *History) Touch(path string) {
	path = filepath.Clean(path)
	h.entries = slices.DeleteFunc(h.entries, func(entry Entry) bool {
		return entry.Path == path
	})
	h.entries = append([]Entry{{Path: path, OpenedAt: time.Now()}}, h.entries...)
	if len(h.entries) > 32 {
		h.entries = h.entries[:32]
	}
	h.save()
}

func (h *History) Remove(path string) {
	path = filepath.Clean(path)
	h.entries = slices.DeleteFunc(h.entries, func(entry Entry) bool {
		return entry.Path == path
	})
	h.save()
}

func (h *History) save() {
	if err := os.MkdirAll(filepath.Dir(h.path), 0o755); err != nil {
		return
	}
	data, err := json.MarshalIndent(h.entries, "", "  ")
	if err != nil {
		return
	}
	_ = os.WriteFile(h.path, data, 0o644)
}
