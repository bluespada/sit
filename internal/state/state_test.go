package state

import "testing"

func TestClampSidebarWidthShouldKeepWidthInsideBounds(t *testing.T) {
	if got := ClampSidebarWidth(10); got != MinSidebarWidth {
		t.Fatalf("clamp(10) = %d, want %d", got, MinSidebarWidth)
	}
	if got := ClampSidebarWidth(500); got != MaxSidebarWidth {
		t.Fatalf("clamp(500) = %d, want %d", got, MaxSidebarWidth)
	}
	if got := ClampSidebarWidth(40); got != 40 {
		t.Fatalf("clamp(40) = %d, want 40", got)
	}
}

func TestFocusNextShouldWrap(t *testing.T) {
	if got := FocusCommits.Next(); got != FocusFiles {
		t.Fatalf("commits.Next() = %v, want files", got)
	}
	if got := FocusFiles.Next(); got != FocusBranches {
		t.Fatalf("files.Next() = %v, want branches", got)
	}
}

func TestFocusPrevShouldWrap(t *testing.T) {
	if got := FocusFiles.Prev(); got != FocusCommits {
		t.Fatalf("files.Prev() = %v, want commits", got)
	}
	if got := FocusCommits.Prev(); got != FocusBranches {
		t.Fatalf("commits.Prev() = %v, want branches", got)
	}
}

func TestNewLayoutShouldStartOnFilesAndDefaultWidth(t *testing.T) {
	l := NewLayout()

	if got := l.Focus.Get(); got != FocusFiles {
		t.Fatalf("focus = %v, want files", got)
	}
	if got := l.SidebarWidth.Get(); got != DefaultSidebarWidth {
		t.Fatalf("width = %d, want %d", got, DefaultSidebarWidth)
	}
}

func TestNewLayoutShouldExposeIndependentStores(t *testing.T) {
	a := NewLayout()
	b := NewLayout()

	a.Focus.Set(FocusCommits)
	a.SidebarWidth.Set(50)

	if got := b.Focus.Get(); got != FocusFiles {
		t.Fatalf("second layout focus = %v, want files", got)
	}
	if got := b.SidebarWidth.Get(); got != DefaultSidebarWidth {
		t.Fatalf("second layout width = %d, want default", got)
	}
}
