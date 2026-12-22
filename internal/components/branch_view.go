package components

import (
	"fmt"
	"slices"

	"github.com/bluespada/ranch"
	"github.com/bluespada/sit/internal/state"
)

type BranchView struct {
	layout   *state.Layout
	Items    *ranch.Store[[]Branch]
	Cursor   *ranch.Store[int]
	Scroll   *ranch.Store[int]
	Filter   *ranch.Store[string]
	onSelect func(int)
}

func NewBranchView(layout *state.Layout, onSelect func(int)) *BranchView {
	return &BranchView{
		layout:   layout,
		onSelect: onSelect,
		Items:    ranch.NewStore[[]Branch](nil),
		Cursor:   ranch.NewStore(0),
		Scroll:   ranch.NewStore(0),
		Filter:   ranch.NewStore(""),
	}
}

func (v *BranchView) SetItems(items []Branch) {
	if slices.Equal(v.Items.Get(), items) {
		return
	}
	v.Items.Set(items)
	v.Cursor.Set(clamp(v.Cursor.Get(), 0, max(len(items)-1, 0)))
}

func (v *BranchView) SetFilter(filter string) { v.Filter.Set(filter) }

func (v *BranchView) CursorIndex() int { return v.Cursor.Get() }

func (v *BranchView) Select(index int) {
	v.Cursor.Set(clamp(index, 0, max(len(v.Items.Get())-1, 0)))
}

func (v *BranchView) Selected() (Branch, bool) {
	items := v.Items.Get()
	cursor := v.Cursor.Get()
	if cursor < 0 || cursor >= len(items) {
		return Branch{}, false
	}
	return items[cursor], true
}

func (v *BranchView) Move(delta int) {
	v.Cursor.Set(clamp(v.Cursor.Get()+delta, 0, max(len(v.Items.Get())-1, 0)))
	v.center()
}

func (v *BranchView) Jump(top bool) {
	if top {
		v.Cursor.Set(0)
	} else {
		v.Cursor.Set(max(len(v.Items.Get())-1, 0))
	}
	v.center()
}

type branchViewItem struct {
	index  int
	branch Branch
	child  bool
	last   bool
}

func branchViewItems(items []Branch) []branchViewItem {
	rows := make([]branchViewItem, 0, len(items)+2)
	for i, branch := range items {
		rows = append(rows, branchViewItem{index: i, branch: branch})
		if branch.Worktree != "" {
			rows = append(rows, branchViewItem{index: i, branch: branch, child: true, last: i == len(items)-1})
		}
	}
	return rows
}

func (v *BranchView) rowCount() int { return len(branchViewItems(v.Items.Get())) }

func (v *BranchView) center() {
	_, height := v.layout.Dimensions()
	inner := max(bodyHeight(height)-3, 1)
	cursor := v.Cursor.Get()
	row := 0
	for i, r := range branchViewItems(v.Items.Get()) {
		if !r.child && r.index == cursor {
			row = i
			break
		}
	}
	scroll := clamp(row-inner/2, 0, max(v.rowCount()-inner, 0))
	v.Scroll.Set(scroll)
}

func (v *BranchView) Render() ranch.Element {
	items := v.Items.Use()
	cursor := v.Cursor.Use()
	filter := v.Filter.Use()
	width := v.layout.Width.Use()
	height := v.layout.Height.Use()
	bodyH := bodyHeight(height)
	rows := branchViewItems(items)
	count := len(rows)
	if count == 0 {
		count = 1
	}
	row := func(i int) ranch.Element {
		if len(rows) == 0 {
			return ranch.Text{
				Style: ranch.TextStyle{Dim: true, Color: ranch.ColorBrightBlack},
				Child: "No branches",
			}
		}
		r := rows[i]
		if r.child {
			return worktreeChildRow(r.branch, r.last)
		}
		return branchViewRow(r.index, cursor == r.index, r.branch, v.onSelect)
	}
	filterLine := ranch.Text{
		Style: clipped(ranch.TextStyle{Dim: true, Color: ranch.ColorBrightBlack}),
		Child: " / filter",
	}
	if filter != "" {
		filterLine = ranch.Text{
			Style: clipped(ranch.TextStyle{Color: ranch.ColorHex(hashColor)}),
			Child: " filter: " + filter,
		}
	}
	box := ranch.Box{
		Style: ranch.BoxStyle{
			Flex:   ranch.StyleFlexCol,
			Width:  width,
			Height: bodyH,
			Border: ranch.BorderOutline{
				Variant: ranch.BorderVariantRounded,
			},
			Color: borderActiveColor,
		},
		Children: []ranch.Element{
			filterLine,
			ranch.ListView{
				Style: ranch.ScrollStyle{
					Height:          max(bodyH-3, 1),
					ScrollBarCustom: thinScrollBar(),
					HideAfter:       scrollBarIdle,
				},
				Count:     count,
				RowHeight: 1,
				Offset:    v.Scroll,
				Row:       row,
			},
		},
	}
	return titledBox(fmt.Sprintf("Branches · %d", len(items)), borderActiveColor, box)
}

func branchViewRow(index int, selected bool, branch Branch, onSelect func(int)) ranch.Element {
	boxStyle := ranch.BoxStyle{Flex: ranch.StyleFlexRow}
	nameStyle := ranch.TextStyle{Color: ranch.ColorHex(defaultFg)}
	marker := "  "
	if selected {
		boxStyle.Background = ranch.ColorHex(selectedBackground)
		marker = "▸ "
		nameStyle.Bold = true
	}
	node := "○"
	nodeStyle := ranch.TextStyle{Color: ranch.ColorHex(defaultFg)}
	if branch.Current {
		node = "◉"
		nodeStyle = ranch.TextStyle{Bold: true, Color: ranch.ColorGreen}
	}
	children := []ranch.Element{
		ranch.Text{Style: clipped(ranch.TextStyle{Color: ranch.ColorHex(defaultFg)}), Child: marker},
		ranch.Text{Style: clipped(nodeStyle), Child: node},
		ranch.Text{Style: clipped(nameStyle), Child: "  " + branch.Name},
	}
	if branch.Ahead > 0 {
		children = append(children, ranch.Text{
			Style: clipped(ranch.TextStyle{Color: ranch.ColorHex(hashColor)}),
			Child: fmt.Sprintf(" ↑%d", branch.Ahead),
		})
	}
	if branch.Behind > 0 {
		children = append(children, ranch.Text{
			Style: clipped(ranch.TextStyle{Color: ranch.ColorHex(removedColor)}),
			Child: fmt.Sprintf(" ↓%d", branch.Behind),
		})
	}
	if branch.Age != "" && !branch.Current {
		children = append(children, ranch.Text{
			Style: clipped(ranch.TextStyle{Color: ranch.ColorHex(headerDim)}),
			Child: "  " + branch.Age,
		})
	}
	i := index
	return ranch.Box{
		Style: boxStyle,
		Draw:  paintRowFill,
		OnClick: func() {
			if onSelect != nil {
				onSelect(i)
			}
		},
		Children: children,
	}
}

func worktreeChildRow(branch Branch, last bool) ranch.Element {
	connector := "├─ "
	if last {
		connector = "╰─ "
	}
	path := branch.Worktree
	if path == "." {
		path = "(main worktree)"
	}
	return ranch.Box{
		Style: ranch.BoxStyle{Flex: ranch.StyleFlexRow},
		Children: []ranch.Element{
			ranch.Text{Style: clipped(ranch.TextStyle{Color: ranch.ColorHex(headerDim)}), Child: "  " + connector},
			ranch.Text{Style: clipped(ranch.TextStyle{Color: ranch.ColorHex(commentMinorColor)}), Child: "●"},
			ranch.Text{Style: clipped(ranch.TextStyle{Color: ranch.ColorHex(headerDim)}), Child: "  " + path},
		},
	}
}
