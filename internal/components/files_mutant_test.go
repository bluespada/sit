package components

import (
	"testing"

	"github.com/bluespada/ranch"
	"github.com/bluespada/sit/internal/state"
	"github.com/bluespada/sit/internal/util/git"
)

func TestOrderChangesMutantShouldPreserveEveryChange(t *testing.T) {
	in := []git.Change{
		{Path: "u", Code: '?', Staged: false},
		{Path: "w", Code: 'M', Staged: false},
		{Path: "s1", Code: 'A', Staged: true},
		{Path: "s2", Code: 'M', Staged: true},
		{Path: "u", Code: '?', Staged: false},
	}
	got := OrderChanges(in)
	if len(got) != len(in) {
		t.Fatalf("len = %d, want %d", len(got), len(in))
	}
	if got[0].Path != "s1" || got[1].Path != "s2" || got[2].Path != "w" || got[3].Path != "u" || got[4].Path != "u" {
		t.Fatalf("order = %+v, want staged, unstaged, then untracked", got)
	}
}

func TestFilesMutantSelectedShouldIgnoreFolderRows(t *testing.T) {
	layout := state.NewLayout()
	files := NewFiles(layout, nil, nil)
	files.SetChanges([]git.Change{
		{Path: "pkg/a.go", Code: '?', Staged: false},
		{Path: "root.go", Code: '?', Staged: false},
	})

	if _, ok := files.Selected(); ok {
		t.Fatal("first selectable row is a folder and should not report a change")
	}
	selection, ok := files.Selection()
	if !ok || !selection.Dir || selection.Path != "" {
		t.Fatalf("selection = %+v/%v, want root folder", selection, ok)
	}
	files.SelectVisible(3)
	got, ok := files.Selected()
	if !ok || got.Path != "root.go" {
		t.Fatalf("selected = %+v/%v, want root.go", got, ok)
	}
}

func TestFilesMutantCollapseShouldKeepCursorInBounds(t *testing.T) {
	layout := state.NewLayout()
	files := NewFiles(layout, nil, nil)
	files.SetChanges([]git.Change{
		{Path: "pkg/a.go", Code: '?', Staged: false},
		{Path: "pkg/b.go", Code: '?', Staged: false},
	})
	files.SelectVisible(2)
	files.SelectVisible(0)
	if !files.Activate() {
		t.Fatal("root folder selection should activate")
	}
	if got := files.Cursor(); got != 0 {
		t.Fatalf("cursor = %d after collapse, want 0", got)
	}
	selection, ok := files.Selection()
	if !ok || !selection.Dir || selection.Path != "" {
		t.Fatalf("selection = %+v/%v, want collapsed root", selection, ok)
	}
	if got := len(files.rows()); got != 2 {
		t.Fatalf("rows = %d, want header and root only", got)
	}
}

func TestClampMutantShouldHoldBoundaries(t *testing.T) {
	if got := clamp(-5, 0, 10); got != 0 {
		t.Fatalf("clamp(-5) = %d, want 0", got)
	}
	if got := clamp(5, 0, 10); got != 5 {
		t.Fatalf("clamp(5) = %d, want 5", got)
	}
	if got := clamp(50, 0, 10); got != 10 {
		t.Fatalf("clamp(50) = %d, want 10", got)
	}
}

func TestScrollToFractionMutantShouldBoundEnds(t *testing.T) {
	if got := scrollToFraction(-1, 20); got != 0 {
		t.Fatalf("fraction -1 = %d, want 0", got)
	}
	if got := scrollToFraction(2, 20); got != 20 {
		t.Fatalf("fraction 2 = %d, want 20", got)
	}
	if got := scrollToFraction(0.5, 20); got != 10 {
		t.Fatalf("fraction 0.5 = %d, want 10", got)
	}
	if got := scrollToFraction(0.5, 0); got != 0 {
		t.Fatalf("fraction on empty = %d, want 0", got)
	}
}

var _ ranch.Element
