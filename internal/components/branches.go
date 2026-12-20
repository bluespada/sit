package components

import (
	"fmt"
	"slices"

	"github.com/bluespada/ranch"
	"github.com/bluespada/sit/internal/state"
)

type BranchesState struct {
	Items     *ranch.Store[[]Branch]
	Cursor    *ranch.Store[int]
	ScrollPos *ranch.Store[int]
}

type Branch struct {
	Name    string
	Current bool
}

type Branches struct {
	state    BranchesState
	layout   *state.Layout
	onSelect func(index int)
}

func NewBranches(layout *state.Layout, onSelect func(int)) *Branches {
	return &Branches{
		layout:   layout,
		onSelect: onSelect,
		state: BranchesState{
			Items:     ranch.NewStore[[]Branch](nil),
			Cursor:    ranch.NewStore(0),
			ScrollPos: ranch.NewStore(0),
		},
	}
}

func (b *Branches) Items() []Branch { return b.state.Items.Get() }

func (b *Branches) ItemsStore() *ranch.Store[[]Branch] { return b.state.Items }

func (b *Branches) Cursor() int { return b.state.Cursor.Get() }

func (b *Branches) Selected() (Branch, bool) {
	items := b.Items()
	cursor := b.Cursor()
	if cursor < 0 || cursor >= len(items) {
		return Branch{}, false
	}
	return items[cursor], true
}

func (b *Branches) SetItems(items []Branch) {
	if slices.Equal(b.state.Items.Get(), items) {
		return
	}
	b.state.Items.Set(items)
	b.state.Cursor.Set(clamp(b.Cursor(), 0, max(len(items)-1, 0)))
}

func (b *Branches) innerHeight() int { return max(b.layout.BranchesHeight.Get()-2, 1) }

func (b *Branches) Select(index int) {
	b.state.Cursor.Set(clamp(index, 0, max(len(b.Items())-1, 0)))
}

func (b *Branches) Move(delta int) {
	b.state.Cursor.Set(clamp(b.Cursor()+delta, 0, max(len(b.Items())-1, 0)))
	b.centerCursor()
}

func (b *Branches) Jump(top bool) {
	if top {
		b.state.Cursor.Set(0)
	} else {
		b.state.Cursor.Set(max(len(b.Items())-1, 0))
	}
	b.centerCursor()
}

func (b *Branches) centerCursor() {
	inner := b.innerHeight()
	scroll := clamp(b.Cursor()-inner/2, 0, max(len(b.Items())-inner, 0))
	b.state.ScrollPos.Set(scroll)
}

func (b *Branches) Render() ranch.Element {
	items := b.state.Items.Use()
	cursor := b.state.Cursor.Use()
	focus := b.layout.Focus.Use()
	height := b.layout.BranchesHeight.Use()
	rows := make([]ranch.Element, 0, len(items))
	for i, branch := range items {
		rows = append(rows, listRow(i, cursor, focus == state.FocusBranches, branch.Name, branch.Current, b.onSelect))
	}
	if len(rows) == 0 {
		rows = append(rows, ranch.Text{Style: ranch.TextStyle{Dim: true, Color: ranch.ColorBrightBlack}, Child: "No branches"})
	}
	return ranch.Box{
		Style:    ranch.BoxStyle{Flex: ranch.StyleFlexCol},
		Children: []ranch.Element{panel(state.FocusBranches, focus == state.FocusBranches, fmt.Sprintf("Branches · %d", len(items)), rows, height, b.state.ScrollPos)},
	}
}
