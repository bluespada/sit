package components

import (
	"fmt"
	"slices"

	"github.com/bluespada/ranch"
	"github.com/bluespada/sit/internal/state"
)

type CommitsState struct {
	Items     *ranch.Store[[]Commit]
	Cursor    *ranch.Store[int]
	ScrollPos *ranch.Store[int]
}

type Commit struct {
	Hash    string
	Subject string
	Graph   string
	Pushed  bool
}

type Commits struct {
	state    CommitsState
	layout   *state.Layout
	onSelect func(index int)
}

func NewCommits(layout *state.Layout, onSelect func(int)) *Commits {
	return &Commits{
		layout:   layout,
		onSelect: onSelect,
		state: CommitsState{
			Items:     ranch.NewStore[[]Commit](nil),
			Cursor:    ranch.NewStore(0),
			ScrollPos: ranch.NewStore(0),
		},
	}
}

func (c *Commits) Items() []Commit { return c.state.Items.Get() }

func (c *Commits) ItemsStore() *ranch.Store[[]Commit] { return c.state.Items }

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
}

func (c *Commits) innerHeight() int { return max(c.layout.CommitsHeight.Get()-2, 1) }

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
	scroll := clamp(c.Cursor()-inner/2, 0, max(len(c.Items())-inner, 0))
	c.state.ScrollPos.Set(scroll)
}

func (c *Commits) Render() ranch.Element {
	items := c.state.Items.Use()
	cursor := c.state.Cursor.Use()
	focus := c.layout.Focus.Use()
	height := c.layout.CommitsHeight.Use()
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
					Style: clipped(style),
					Child: fmt.Sprintf("%s%s%s %s", marker, commit.Graph, commit.Hash, commit.Subject),
				},
			},
		})
	}
	return ranch.Box{
		Style:    ranch.BoxStyle{Flex: ranch.StyleFlexCol},
		Children: []ranch.Element{panel(state.FocusCommits, focus == state.FocusCommits, rows, height, c.state.ScrollPos)},
	}
}
