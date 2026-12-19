package components

import (
	"slices"

	"github.com/bluespada/ranch"
	"github.com/bluespada/sit/internal/state"
)

type BranchesState struct {
	Items     state.Signal[[]Branch]
	Cursor    state.Signal[int]
	ScrollPos state.Signal[int]
}

type Branch struct {
	Name    string
	Current bool
}

type Branches struct {
	state     BranchesState
	layout    *state.Layout
	scrollBar *scrollBar
	onSelect  func(index int)
	onResize  func(delta int)
	scope     *ranch.Scope
}

func NewBranches(layout *state.Layout, onSelect, onResize func(int)) *Branches {
	b := &Branches{layout: layout, onSelect: onSelect, onResize: onResize, scrollBar: newScrollBar()}
	b.state.Items.Init(nil)
	b.state.Cursor.Init(0)
	b.state.ScrollPos.Init(0)
	b.scope = ranch.NewScope(b.Render)
	return b
}

func (b *Branches) Bind(set *ranch.StateSet) {
	set.Use(b.state.Items.Field())
	set.Use(b.state.Cursor.Field())
	set.Use(b.state.ScrollPos.Field())
	b.scrollBar.bind(set)
}

func (b *Branches) Scope() ranch.Element { return b.scope }

func (b *Branches) Items() []Branch { return b.state.Items.Get() }

func (b *Branches) ItemsField() *ranch.Field[[]Branch] { return b.state.Items.Field() }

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
	b.state.ScrollPos.Set(clamp(b.state.ScrollPos.Get(), 0, b.maxScroll()))
}

func (b *Branches) innerHeight() int { return max(b.layout.BranchesHeight.Get()-2, 1) }

func (b *Branches) maxScroll() int {
	return max(len(b.Items())-b.innerHeight(), 0)
}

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
	cursor := b.Cursor()
	scroll := clamp(cursor-inner/2, 0, b.maxScroll())
	b.state.ScrollPos.Set(scroll)
	b.scrollBar.touch()
}

func (b *Branches) Scroll(delta int) {
	b.state.ScrollPos.Set(clamp(b.state.ScrollPos.Get()+delta, 0, b.maxScroll()))
	b.scrollBar.touch()
}

func (b *Branches) ScrollTo(fraction float64) {
	b.state.ScrollPos.Set(scrollToFraction(fraction, b.maxScroll()))
	b.scrollBar.touch()
}

func (b *Branches) Render() ranch.Element {
	items := ranch.UseField(b.state.Items.Field())
	cursor := ranch.UseField(b.state.Cursor.Field())
	scroll := ranch.UseField(b.state.ScrollPos.Field())
	focus := ranch.UseField(b.layout.Focus.Field())
	height := ranch.UseField(b.layout.BranchesHeight.Field())
	inner := max(height-2, 1)
	rows := make([]ranch.Element, 0, len(items))
	for i, branch := range items {
		rows = append(rows, listRow(i, cursor, focus == state.FocusBranches, branch.Name, branch.Current, b.onSelect))
	}
	offset := clamp(scroll, 0, max(len(rows)-inner, 0))
	hide := !ranch.UseField(b.scrollBar.visible.Field())
	return panel(state.FocusBranches, focus, focus == state.FocusBranches, rows, offset, inner, height, hide, b.Scroll, b.ScrollTo, b.onResize)
}
