package state

import "github.com/bluespada/ranch"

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
	Focus          *ranch.Store[Focus]
	SidebarWidth   *ranch.Store[int]
	FilesHeight    *ranch.Store[int]
	BranchesHeight *ranch.Store[int]
	CommitsHeight  *ranch.Store[int]
	Width          *ranch.Store[int]
	Height         *ranch.Store[int]
	Expanded       *ranch.Store[bool]
}

func NewLayout() *Layout {
	return &Layout{
		Focus:          ranch.NewStore(FocusFiles),
		SidebarWidth:   ranch.NewStore(DefaultSidebarWidth),
		FilesHeight:    ranch.NewStore(8),
		BranchesHeight: ranch.NewStore(8),
		CommitsHeight:  ranch.NewStore(8),
		Width:          ranch.NewStore(100),
		Height:         ranch.NewStore(30),
		Expanded:       ranch.NewStore(false),
	}
}

func (l *Layout) Dimensions() (int, int) { return l.Width.Get(), l.Height.Get() }
