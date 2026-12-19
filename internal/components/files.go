package components

import (
	"fmt"
	"slices"
	"strings"

	"github.com/bluespada/ranch"
	"github.com/bluespada/sit/internal/state"
	"github.com/bluespada/sit/internal/util/git"
)

const selectedBackground = "#2A2D3A"

type FilesState struct {
	Changes   state.Signal[[]git.Change]
	Cursor    state.Signal[int]
	ScrollPos state.Signal[int]
}

type Files struct {
	state     FilesState
	layout    *state.Layout
	scrollBar *scrollBar
	onSelect  func(index int)
	onResize  func(delta int)
	scope     *ranch.Scope
}

func NewFiles(layout *state.Layout, onSelect, onResize func(int)) *Files {
	f := &Files{layout: layout, onSelect: onSelect, onResize: onResize, scrollBar: newScrollBar()}
	f.state.Changes.Init(nil)
	f.state.Cursor.Init(0)
	f.state.ScrollPos.Init(0)
	f.scope = ranch.NewScope(f.Render)
	return f
}

func (f *Files) Bind(set *ranch.StateSet) {
	set.Use(f.state.Changes.Field())
	set.Use(f.state.Cursor.Field())
	set.Use(f.state.ScrollPos.Field())
	f.scrollBar.bind(set)
}

func (f *Files) Scope() ranch.Element { return f.scope }

func (f *Files) Changes() []git.Change { return f.state.Changes.Get() }

func (f *Files) ChangesField() *ranch.Field[[]git.Change] { return f.state.Changes.Field() }

func (f *Files) Cursor() int { return f.state.Cursor.Get() }

func (f *Files) Selected() (git.Change, bool) {
	changes := f.Changes()
	cursor := f.Cursor()
	if cursor < 0 || cursor >= len(changes) {
		return git.Change{}, false
	}
	return changes[cursor], true
}

func (f *Files) HasStaged() bool {
	for _, c := range f.Changes() {
		if c.Staged {
			return true
		}
	}
	return false
}

func (f *Files) SetChanges(changes []git.Change) {
	ordered := OrderChanges(changes)
	if slices.Equal(f.state.Changes.Get(), ordered) {
		return
	}
	f.state.Changes.Set(ordered)
	f.state.Cursor.Set(clamp(f.state.Cursor.Get(), 0, max(len(ordered)-1, 0)))
	f.state.ScrollPos.Set(clamp(f.state.ScrollPos.Get(), 0, f.maxScroll(ordered)))
}

func OrderChanges(changes []git.Change) []git.Change {
	ordered := make([]git.Change, 0, len(changes))
	for _, group := range []func(git.Change) bool{
		func(c git.Change) bool { return c.Staged },
		func(c git.Change) bool { return !c.Staged && c.Code != '?' },
		func(c git.Change) bool { return c.Code == '?' },
	} {
		for _, c := range changes {
			if group(c) {
				ordered = append(ordered, c)
			}
		}
	}
	return ordered
}

func (f *Files) Select(index int) {
	changes := f.Changes()
	f.state.Cursor.Set(clamp(index, 0, max(len(changes)-1, 0)))
}

func (f *Files) Move(delta int) {
	changes := f.Changes()
	f.state.Cursor.Set(clamp(f.Cursor()+delta, 0, max(len(changes)-1, 0)))
	f.centerCursor()
}

func (f *Files) Jump(top bool) {
	changes := f.Changes()
	if top {
		f.state.Cursor.Set(0)
	} else {
		f.state.Cursor.Set(max(len(changes)-1, 0))
	}
	f.centerCursor()
}

func (f *Files) innerHeight() int { return max(f.layout.FilesHeight.Get()-2, 1) }

func (f *Files) maxScroll(changes []git.Change) int {
	_, total := fileRowPositions(changes, 0)
	return max(total-f.innerHeight(), 0)
}

func (f *Files) centerCursor() {
	changes := f.Changes()
	cursorRow, total := fileRowPositions(changes, f.Cursor())
	inner := f.innerHeight()
	scroll := clamp(cursorRow-inner/2, 0, max(total-inner, 0))
	f.state.ScrollPos.Set(scroll)
	f.scrollBar.touch()
}

func (f *Files) Scroll(delta int) {
	changes := f.Changes()
	_, total := fileRowPositions(changes, 0)
	maxOffset := max(total-f.innerHeight(), 0)
	f.state.ScrollPos.Set(clamp(f.state.ScrollPos.Get()+delta, 0, maxOffset))
	f.scrollBar.touch()
}

func (f *Files) ScrollTo(fraction float64) {
	changes := f.Changes()
	_, total := fileRowPositions(changes, 0)
	f.state.ScrollPos.Set(scrollToFraction(fraction, max(total-f.innerHeight(), 0)))
	f.scrollBar.touch()
}

func (f *Files) Render() ranch.Element {
	changes := ranch.UseField(f.state.Changes.Field())
	cursor := ranch.UseField(f.state.Cursor.Field())
	scroll := ranch.UseField(f.state.ScrollPos.Field())
	focus := ranch.UseField(f.layout.Focus.Field())
	height := ranch.UseField(f.layout.FilesHeight.Field())
	rows := fileRows(changes, cursor, focus == state.FocusFiles, f.onSelect)
	inner := max(height-2, 1)
	offset := clamp(scroll, 0, max(len(rows)-inner, 0))
	hide := !ranch.UseField(f.scrollBar.visible.Field())
	return panel(state.FocusFiles, focus, focus == state.FocusFiles, rows, offset, inner, height, hide, f.Scroll, f.ScrollTo, f.onResize)
}

func panel(
	focus state.Focus,
	active state.Focus,
	focused bool,
	rows []ranch.Element,
	offset, inner, height int,
	hideScrollBar bool,
	onScroll func(delta int),
	onScrollTo func(fraction float64),
	onResize func(delta int),
) ranch.Element {
	border := ranch.BorderOutline{BorderLabel: focus.Title(), Variant: ranch.BorderVariantRounded}
	color := ranch.ColorBrightBlack
	if focused {
		color = ranch.ColorCyan
	}
	return ranch.Box{
		Style: ranch.BoxStyle{
			Height: height,
			Border: border,
			Color:  color,
		},
		Resize: ranch.ResizeRight,
		OnResize: func(delta ranch.Size) {
			if onResize != nil {
				onResize(delta.Width)
			}
		},
		Children: []ranch.Element{
			ranch.ScrollView{
				Style: ranch.ScrollStyle{
					Height:    inner,
					ScrollBar: ranch.ScrollBarThin,
				},
				Offset:        offset,
				HideScrollBar: hideScrollBar,
				OnScroll:      onScroll,
				OnScrollTo:    onScrollTo,
				Child: ranch.Box{
					Style:    ranch.BoxStyle{Flex: ranch.StyleFlexCol},
					Children: rows,
				},
			},
		},
	}
}

type treeNode struct {
	name     string
	dir      bool
	children []*treeNode
	change   git.Change
	index    int
}

func buildPathTree(changes []git.Change, indices []int) []*treeNode {
	var roots []*treeNode
	for _, index := range indices {
		c := changes[index]
		parts := strings.Split(c.Path, "/")
		nodes := &roots
		for _, part := range parts[:len(parts)-1] {
			var next *treeNode
			for _, n := range *nodes {
				if n.dir && n.name == part {
					next = n
					break
				}
			}
			if next == nil {
				next = &treeNode{name: part, dir: true}
				*nodes = append(*nodes, next)
			}
			nodes = &next.children
		}
		*nodes = append(*nodes, &treeNode{
			name:   parts[len(parts)-1],
			change: c,
			index:  index,
		})
	}
	return roots
}

func renderPathTree(nodes []*treeNode, depth int, changes []git.Change, cursor int, focused bool, onSelect func(int), rows *[]ranch.Element) {
	prefix := indent(depth)
	for _, n := range nodes {
		if n.dir {
			*rows = append(*rows, ranch.Text{
				Style:    ranch.TextStyle{Color: ranch.ColorCyan},
				Child:    prefix + "▾ " + n.name + "/",
				Overflow: ranch.TextOverflowClip,
			})
			renderPathTree(n.children, depth+1, changes, cursor, focused, onSelect, rows)
			continue
		}
		*rows = append(*rows, changeRow(n.change, n.name, n.index, cursor, focused, prefix, onSelect))
	}
}

func fileRows(changes []git.Change, cursor int, focused bool, onSelect func(int)) []ranch.Element {
	rows := make([]ranch.Element, 0, len(changes)+3)
	for _, section := range []int{sectionStaged, sectionUnstaged, sectionUntracked} {
		var indices []int
		for i, c := range changes {
			if sectionOf(c) == section {
				indices = append(indices, i)
			}
		}
		if len(indices) == 0 {
			continue
		}
		rows = append(rows, sectionHeader(section))
		renderPathTree(buildPathTree(changes, indices), 0, changes, cursor, focused, onSelect, &rows)
	}
	return rows
}

func FileRowCount(changes []git.Change) int {
	_, total := fileRowPositions(changes, 0)
	return total
}

func fileRowPositions(changes []git.Change, cursor int) (cursorRow, total int) {
	for _, section := range []int{sectionStaged, sectionUnstaged, sectionUntracked} {
		var indices []int
		for i, c := range changes {
			if sectionOf(c) == section {
				indices = append(indices, i)
			}
		}
		if len(indices) == 0 {
			continue
		}
		total++
		var walk func(nodes []*treeNode)
		walk = func(nodes []*treeNode) {
			for _, n := range nodes {
				if n.dir {
					total++
					walk(n.children)
					continue
				}
				if n.index == cursor {
					cursorRow = total
				}
				total++
			}
		}
		walk(buildPathTree(changes, indices))
	}
	return cursorRow, total
}

func changeRow(c git.Change, name string, index, cursor int, focused bool, prefix string, onSelect func(int)) ranch.Element {
	marker := "  "
	selected := focused && cursor == index
	if selected {
		marker = "▸ "
	}
	label := fmt.Sprintf("%s%s%s %s", prefix, marker, codeText(c.Code), name)
	style := ranch.TextStyle{Color: codeColor(c)}
	boxStyle := ranch.BoxStyle{Flex: ranch.StyleFlexRow}
	if selected {
		boxStyle.Background = ranch.ColorHex(selectedBackground)
		style.Bold = true
	}
	i := index
	return ranch.Box{
		Style: boxStyle,
		OnClick: func() {
			if onSelect != nil {
				onSelect(i)
			}
		},
		Children: []ranch.Element{
			ranch.Text{
				Style:    style,
				Child:    label,
				Overflow: ranch.TextOverflowClip,
			},
		},
	}
}

func codeColor(c git.Change) ranch.Color {
	switch {
	case c.Staged:
		return ranch.ColorGreen
	case c.Code == '?':
		return ranch.ColorBrightBlack
	case c.Code == 'D':
		return ranch.ColorRed
	default:
		return ranch.ColorYellow
	}
}
