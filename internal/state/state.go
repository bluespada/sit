package state

import (
	"sync"

	"github.com/bluespada/ranch"
)

type Signal[T any] struct {
	mu    sync.RWMutex
	value T
	field ranch.Field[T]
}

func (s *Signal[T]) Init(value T) {
	s.mu.Lock()
	s.value = value
	s.mu.Unlock()
	s.field.Init(value)
}

func (s *Signal[T]) Get() T {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.value
}

func (s *Signal[T]) Set(value T) {
	s.mu.Lock()
	s.value = value
	s.field.Set(value)
	s.mu.Unlock()
}

func (s *Signal[T]) Field() *ranch.Field[T] { return &s.field }

func (s *Signal[T]) BindWake(wake func()) { s.field.BindWake(wake) }

const (
	DefaultSidebarWidth = 36
	MinSidebarWidth     = 24
	MaxSidebarWidth     = 72
)

func ClampSidebarWidth(width int) int {
	if width < MinSidebarWidth {
		return MinSidebarWidth
	}
	if width > MaxSidebarWidth {
		return MaxSidebarWidth
	}
	return width
}

type Focus int

const (
	FocusFiles Focus = iota
	FocusBranches
	FocusCommits
	FocusCount
)

func (f Focus) Next() Focus { return (f + 1) % FocusCount }

func (f Focus) Prev() Focus { return (f + FocusCount - 1) % FocusCount }

func (f Focus) Title() string {
	switch f {
	case FocusBranches:
		return "Branches"
	case FocusCommits:
		return "Commits"
	default:
		return "Files"
	}
}

type Layout struct {
	Focus          Signal[Focus]
	SidebarWidth   Signal[int]
	FilesHeight    Signal[int]
	BranchesHeight Signal[int]
	CommitsHeight  Signal[int]
	Width          Signal[int]
	Height         Signal[int]
}

func NewLayout() *Layout {
	l := &Layout{}
	l.Focus.Init(FocusFiles)
	l.SidebarWidth.Init(DefaultSidebarWidth)
	l.FilesHeight.Init(8)
	l.BranchesHeight.Init(8)
	l.CommitsHeight.Init(8)
	l.Width.Init(100)
	l.Height.Init(30)
	return l
}

func (l *Layout) PanelHeight(focus Focus) int {
	switch focus {
	case FocusBranches:
		return l.BranchesHeight.Get()
	case FocusCommits:
		return l.CommitsHeight.Get()
	default:
		return l.FilesHeight.Get()
	}
}

func (l *Layout) setPanelHeight(focus Focus, height int) {
	switch focus {
	case FocusBranches:
		if l.BranchesHeight.Get() != height {
			l.BranchesHeight.Set(height)
		}
	case FocusCommits:
		if l.CommitsHeight.Get() != height {
			l.CommitsHeight.Set(height)
		}
	default:
		if l.FilesHeight.Get() != height {
			l.FilesHeight.Set(height)
		}
	}
}

func (l *Layout) Dimensions() (int, int) { return l.Width.Get(), l.Height.Get() }
