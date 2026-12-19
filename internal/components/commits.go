package components

import (
	"fmt"
	"slices"

	"github.com/bluespada/ranch"
	"github.com/bluespada/sit/internal/state"
)

type CommitsState struct {
	Items     state.Signal[[]Commit]
	Cursor    state.Signal[int]
	ScrollPos state.Signal[int]
}

type Commit struct {
	Hash    string
	Subject string
	Pushed  bool
}

type Commits struct {
	state     CommitsState
	layout    *state.Layout
	scrollBar *scrollBar
	onSelect  func(index int)
	onResize  func(delta int)
	scope     *ranch.Scope
}

func NewCommits(layout *state.Layout, onSelect, onResize func(int)) *Commits {
	c := &Commits{layout: layout, onSelect: onSelect, onResize: onResize, scrollBar: newScrollBar()}
	c.state.Items.Init(nil)
	c.state.Cursor.Init(0)
	c.state.ScrollPos.Init(0)
	c.scope = ranch.NewScope(c.Render)
	return c
}

func (c *Commits) Bind(set *ranch.StateSet) {
	set.Use(c.state.Items.Field())
	set.Use(c.state.Cursor.Field())
	set.Use(c.state.ScrollPos.Field())
	c.scrollBar.bind(set)
}

func (c *Commits) Scope() ranch.Element { return c.scope }

func (c *Commits) Items() []Commit { return c.state.Items.Get() }

func (c *Commits) ItemsField() *ranch.Field[[]Commit] { return c.state.Items.Field() }

func (c *Commits) Cursor() int { return c.state.Cursor.Get() }

func (c *Commits) Selected() (Commit, bool) {
	items := c.Items()
	cursor := c.Cursor()
	if cursor < 0 || cursor >= len(items) {
		return Commit{}, false
	}
	return items[cursor], true
}

func (c *Commits) SetItems(items []Commit) {
	if slices.Equal(c.state.Items.Get(), items) {
		return
	}
	c.state.Items.Set(items)
	c.state.Cursor.Set(clamp(c.Cursor(), 0, max(len(items)-1, 0)))
	c.state.ScrollPos.Set(clamp(c.state.ScrollPos.Get(), 0, c.maxScroll()))
}

func (c *Commits) innerHeight() int { return max(c.layout.CommitsHeight.Get()-2, 1) }

func (c *Commits) maxScroll() int {
	return max(len(c.Items())-c.innerHeight(), 0)
}

func (c *Commits) Select(index int) {
	c.state.Cursor.Set(clamp(index, 0, max(len(c.Items())-1, 0)))
}

func (c *Commits) Move(delta int) {
	c.state.Cursor.Set(clamp(c.Cursor()+delta, 0, max(len(c.Items())-1, 0)))
	c.centerCursor()
}

func (c *Commits) Jump(top bool) {
	if top {
		c.state.Cursor.Set(0)
	} else {
		c.state.Cursor.Set(max(len(c.Items())-1, 0))
	}
	c.centerCursor()
}

func (c *Commits) centerCursor() {
	inner := c.innerHeight()
	scroll := clamp(c.Cursor()-inner/2, 0, c.maxScroll())
	c.state.ScrollPos.Set(scroll)
	c.scrollBar.touch()
}

func (c *Commits) Scroll(delta int) {
	c.state.ScrollPos.Set(clamp(c.state.ScrollPos.Get()+delta, 0, c.maxScroll()))
	c.scrollBar.touch()
}

func (c *Commits) ScrollTo(fraction float64) {
	c.state.ScrollPos.Set(scrollToFraction(fraction, c.maxScroll()))
	c.scrollBar.touch()
}

func (c *Commits) Render() ranch.Element {
	items := ranch.UseField(c.state.Items.Field())
	cursor := ranch.UseField(c.state.Cursor.Field())
	scroll := ranch.UseField(c.state.ScrollPos.Field())
	focus := ranch.UseField(c.layout.Focus.Field())
	height := ranch.UseField(c.layout.CommitsHeight.Field())
	inner := max(height-2, 1)
	rows := make([]ranch.Element, 0, len(items))
	for i, commit := range items {
		marker := "  "
		selected := focus == state.FocusCommits && cursor == i
		if selected {
			marker = "▸ "
		}
		color := ranch.ColorYellow
		if commit.Pushed {
			color = ranch.ColorGreen
		}
		style := ranch.TextStyle{Color: color}
		boxStyle := ranch.BoxStyle{Flex: ranch.StyleFlexRow}
		if selected {
			boxStyle.Background = ranch.ColorHex(selectedBackground)
			style.Bold = true
		}
		index := i
		rows = append(rows, ranch.Box{
			Style: boxStyle,
			OnClick: func() {
				if c.onSelect != nil {
					c.onSelect(index)
				}
			},
			Children: []ranch.Element{
				ranch.Text{
					Style:    style,
					Child:    fmt.Sprintf("%s%s %s", marker, commit.Hash, commit.Subject),
					Overflow: ranch.TextOverflowClip,
				},
			},
		})
	}
	offset := clamp(scroll, 0, max(len(rows)-inner, 0))
	hide := !ranch.UseField(c.scrollBar.visible.Field())
	return panel(state.FocusCommits, focus, focus == state.FocusCommits, rows, offset, inner, height, hide, c.Scroll, c.ScrollTo, c.onResize)
}
