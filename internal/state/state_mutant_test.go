package state

import "testing"

func TestFocusMutantNextPrevShouldBeInverse(t *testing.T) {
	if got := FocusFiles.Next().Prev(); got != FocusFiles {
		t.Fatalf("files Next().Prev() = %v", got)
	}
	if got := FocusBranches.Next().Prev(); got != FocusBranches {
		t.Fatalf("branches Next().Prev() = %v", got)
	}
	if got := FocusCommits.Prev().Next(); got != FocusCommits {
		t.Fatalf("commits Prev().Next() = %v", got)
	}
}

func TestClampSidebarWidthMutantShouldHoldBounds(t *testing.T) {
	if got := ClampSidebarWidth(MinSidebarWidth); got != MinSidebarWidth {
		t.Fatalf("min at bound = %d, want %d", got, MinSidebarWidth)
	}
	if got := ClampSidebarWidth(MinSidebarWidth - 1); got != MinSidebarWidth {
		t.Fatalf("below min = %d, want %d", got, MinSidebarWidth)
	}
	if got := ClampSidebarWidth(MaxSidebarWidth); got != MaxSidebarWidth {
		t.Fatalf("max at bound = %d, want %d", got, MaxSidebarWidth)
	}
	if got := ClampSidebarWidth(MaxSidebarWidth + 1); got != MaxSidebarWidth {
		t.Fatalf("above max = %d, want %d", got, MaxSidebarWidth)
	}
}

func TestSignalMutantInitShouldNotBumpVersion(t *testing.T) {
	var s Signal[int]
	s.Init(7)

	if got := s.Field().Version(); got != 0 {
		t.Fatalf("version after Init = %d, want 0", got)
	}
	if got := s.Get(); got != 7 {
		t.Fatalf("get after Init = %d, want 7", got)
	}
}
