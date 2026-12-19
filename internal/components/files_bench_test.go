package components

import (
	"testing"

	"github.com/bluespada/sit/internal/util/git"
)

var benchChanges = func() []git.Change {
	changes := make([]git.Change, 0, 64)
	for i := range 64 {
		path := "internal/components/file" + string(rune('a'+i%26)) + ".go"
		changes = append(changes, git.Change{Path: path, Code: 'M', Staged: i%3 == 0})
	}
	return changes
}()

func BenchmarkBuildFileRows(b *testing.B) {
	collapsed := map[string]bool{"internal": true}
	for b.Loop() {
		_ = buildFileRows(benchChanges, collapsed)
	}
}

func BenchmarkFileRowCount(b *testing.B) {
	for b.Loop() {
		_ = FileRowCount(benchChanges, nil)
	}
}

func BenchmarkSidebarHeights(b *testing.B) {
	for b.Loop() {
		_, _, _, _ = SidebarHeights(40, 64, 12, 30)
	}
}
