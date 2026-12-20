package components

import (
	"fmt"
	"testing"

	"github.com/bluespada/sit/internal/state"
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
		_, _, _ = SidebarHeights(40, 64, 12, 30)
	}
}

func BenchmarkFilesRenderLargeList(b *testing.B) {
	layout := state.NewLayout()
	layout.Width.Set(120)
	layout.Height.Set(30)
	files := NewFiles(layout, nil)
	changes := make([]git.Change, 0, 500)
	for i := range 500 {
		changes = append(changes, git.Change{Path: fmt.Sprintf("pkg/file%03d.go", i), Code: 'M'})
	}
	files.SetChanges(changes)
	for b.Loop() {
		_ = files.Render()
	}
}

func BenchmarkPreviewRenderLargeDiff(b *testing.B) {
	layout := state.NewLayout()
	layout.Width.Set(120)
	layout.Height.Set(30)
	preview := NewPreview(layout)
	var text string
	for i := range 500 {
		text += fmt.Sprintf("+line %d\n", i)
	}
	preview.Set("Diff · a.go", HighlightDiff(text, "a.go"), true)
	for b.Loop() {
		_ = preview.Render()
	}
}
