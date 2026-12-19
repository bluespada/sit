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
	Collapsed state.Signal[map[string]bool]
}

type Files struct {
	state     FilesState
	layout    *state.Layout
	scrollBar *scrollBar
	onSelect  func()
	onResize  func(delta int)
	scope     *ranch.Scope
}

type FileSelection struct {
	Dir    bool
	Path   string
	Change git.Change
}

func NewFiles(layout *state.Layout, onSelect func(), onResize func(int)) *Files {
	f := &Files{layout: layout, onSelect: onSelect, onResize: onResize, scrollBar: newScrollBar()}
	f.state.Changes.Init(nil)
	f.state.Cursor.Init(0)
	f.state.ScrollPos.Init(0)
	f.state.Collapsed.Init(map[string]bool{})
	f.scope = ranch.NewScope(f.Render)
	return f
}

func (f *Files) Bind(set *ranch.StateSet) {
	set.Use(f.state.Changes.Field())
	set.Use(f.state.Cursor.Field())
	set.Use(f.state.ScrollPos.Field())
	set.Use(f.state.Collapsed.Field())
	f.scrollBar.bind(set)
}

func (f *Files) Scope() ranch.Element { return f.scope }

func (f *Files) Changes() []git.Change { return f.state.Changes.Get() }

func (f *Files) ChangesField() *ranch.Field[[]git.Change] { return f.state.Changes.Field() }

func (f *Files) CollapsedField() *ranch.Field[map[string]bool] { return f.state.Collapsed.Field() }

func (f *Files) Cursor() int { return f.state.Cursor.Get() }

func (f *Files) rows() []fileRow {
	return buildFileRows(f.Changes(), f.state.Collapsed.Get())
}

func (f *Files) Selection() (FileSelection, bool) {
	rows := f.rows()
	cursor := f.Cursor()
	sel := 0
	for _, row := range rows {
		if row.kind == rowHeader {
			continue
		}
		if sel == cursor {
			if row.kind == rowDir {
				return FileSelection{Dir: true, Path: row.path}, true
			}
			return FileSelection{Path: row.path, Change: row.change}, true
		}
		sel++
	}
	return FileSelection{}, false
}

func (f *Files) Selected() (git.Change, bool) {
	selection, ok := f.Selection()
	if !ok || selection.Dir {
		return git.Change{}, false
	}
	return selection.Change, true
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
	f.clampCursor()
	rows := f.rows()
	f.state.ScrollPos.Set(clamp(f.state.ScrollPos.Get(), 0, max(len(rows)-f.innerHeight(), 0)))
}

func (f *Files) clampCursor() {
	rows := f.rows()
	n := selectableCount(rows)
	f.state.Cursor.Set(clamp(f.Cursor(), 0, max(n-1, 0)))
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
	f.SelectVisible(index)
}

func (f *Files) SelectVisible(index int) {
	n := selectableCount(f.rows())
	f.state.Cursor.Set(clamp(index, 0, max(n-1, 0)))
}

func (f *Files) Move(delta int) {
	n := selectableCount(f.rows())
	f.state.Cursor.Set(clamp(f.Cursor()+delta, 0, max(n-1, 0)))
	f.centerCursor()
}

func (f *Files) Jump(top bool) {
	n := selectableCount(f.rows())
	if top {
		f.state.Cursor.Set(0)
	} else {
		f.state.Cursor.Set(max(n-1, 0))
	}
	f.centerCursor()
}

func (f *Files) ToggleCollapsed(path string) {
	current := f.state.Collapsed.Get()
	next := make(map[string]bool, len(current)+1)
	for k, v := range current {
		next[k] = v
	}
	if next[path] {
		delete(next, path)
	} else {
		next[path] = true
	}
	f.state.Collapsed.Set(next)
	f.clampCursor()
	rows := f.rows()
	f.state.ScrollPos.Set(clamp(f.state.ScrollPos.Get(), 0, max(len(rows)-f.innerHeight(), 0)))
}

func (f *Files) Activate() bool {
	selection, ok := f.Selection()
	if !ok || !selection.Dir {
		return false
	}
	f.ToggleCollapsed(selection.Path)
	f.centerCursor()
	return true
}

func (f *Files) innerHeight() int { return max(f.layout.FilesHeight.Get()-2, 1) }

func (f *Files) maxScroll(rows int) int {
	return max(rows-f.innerHeight(), 0)
}

func (f *Files) centerCursor() {
	rows := f.rows()
	cursorRow := displayRow(rows, f.Cursor())
	inner := f.innerHeight()
	scroll := clamp(cursorRow-inner/2, 0, max(len(rows)-inner, 0))
	f.state.ScrollPos.Set(scroll)
	f.scrollBar.touch()
}

func (f *Files) Scroll(delta int) {
	maxOffset := f.maxScroll(len(f.rows()))
	f.state.ScrollPos.Set(clamp(f.state.ScrollPos.Get()+delta, 0, maxOffset))
	f.scrollBar.touch()
}

func (f *Files) ScrollTo(fraction float64) {
	f.state.ScrollPos.Set(scrollToFraction(fraction, f.maxScroll(len(f.rows()))))
	f.scrollBar.touch()
}

func (f *Files) Render() ranch.Element {
	changes := ranch.UseField(f.state.Changes.Field())
	cursor := ranch.UseField(f.state.Cursor.Field())
	scroll := ranch.UseField(f.state.ScrollPos.Field())
	collapsed := ranch.UseField(f.state.Collapsed.Field())
	focus := ranch.UseField(f.layout.Focus.Field())
	height := ranch.UseField(f.layout.FilesHeight.Field())
	rows := buildFileRows(changes, collapsed)
	inner := max(height-2, 1)
	offset := clamp(scroll, 0, max(len(rows)-inner, 0))
	hide := !ranch.UseField(f.scrollBar.visible.Field())
	return panel(state.FocusFiles, focus, focus == state.FocusFiles, fileRowElements(rows, cursor, focus == state.FocusFiles, f, collapsed), offset, inner, height, hide, f.Scroll, f.ScrollTo, f.onResize)
}

type fileRowKind int

const (
	rowHeader fileRowKind = iota
	rowDir
	rowFile
)

type fileRow struct {
	kind    fileRowKind
	section int
	depth   int
	name    string
	path    string
	change  git.Change
}

func buildFileRows(changes []git.Change, collapsed map[string]bool) []fileRow {
	rows := make([]fileRow, 0, len(changes)+3)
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
		rows = append(rows, fileRow{kind: rowHeader, section: section})
		nested := false
		for _, i := range indices {
			if strings.Contains(changes[i].Path, "/") {
				nested = true
				break
			}
		}
		if nested {
			rows = append(rows, fileRow{kind: rowDir, depth: 0, name: "/", path: ""})
		}
		var walk func(nodes []*treeNode, depth int, prefix string)
		walk = func(nodes []*treeNode, depth int, prefix string) {
			for _, n := range nodes {
				path := n.name
				if prefix != "" {
					path = prefix + "/" + n.name
				}
				if n.dir {
					rows = append(rows, fileRow{kind: rowDir, depth: depth, name: n.name, path: path})
					if !collapsed[path] {
						walk(n.children, depth+1, path)
					}
					continue
				}
				rows = append(rows, fileRow{kind: rowFile, depth: depth, name: n.name, path: path, change: n.change})
			}
		}
		depth := 0
		if nested {
			depth = 1
		}
		if !nested || !collapsed[""] {
			walk(buildPathTree(changes, indices), depth, "")
		}
	}
	return rows
}

func selectableCount(rows []fileRow) int {
	n := 0
	for _, row := range rows {
		if row.kind != rowHeader {
			n++
		}
	}
	return n
}

func displayRow(rows []fileRow, cursor int) int {
	sel := 0
	for i, row := range rows {
		if row.kind == rowHeader {
			continue
		}
		if sel == cursor {
			return i
		}
		sel++
	}
	return 0
}

func fileRowElements(rows []fileRow, cursor int, focused bool, f *Files, collapsed map[string]bool) []ranch.Element {
	out := make([]ranch.Element, 0, len(rows))
	sel := 0
	for _, row := range rows {
		switch row.kind {
		case rowHeader:
			out = append(out, sectionHeader(row.section))
			continue
		case rowDir:
			selected := focused && cursor == sel
			out = append(out, dirRow(row, selected, sel, collapsed[row.path], f))
		default:
			selected := focused && cursor == sel
			out = append(out, changeRowFor(row, selected, sel, f))
		}
		sel++
	}
	return out
}

func dirRow(row fileRow, selected bool, sel int, isCollapsed bool, f *Files) ranch.Element {
	arrow := "▾ "
	if isCollapsed {
		arrow = "▸ "
	}
	full := row.path
	if row.path == "" {
		full = "/"
	}
	label := indent(row.depth) + arrow + full
	if row.path != "" {
		label = indent(row.depth) + arrow + row.name + "/"
	}
	style := ranch.TextStyle{Color: ranch.ColorCyan}
	boxStyle := ranch.BoxStyle{Flex: ranch.StyleFlexRow}
	if selected {
		boxStyle.Background = ranch.ColorHex(selectedBackground)
		style.Bold = true
	}
	return ranch.Box{
		Style: boxStyle,
		OnClick: func() {
			f.SelectVisible(sel)
			if f.onSelect != nil {
				f.onSelect()
			}
		},
		Children: []ranch.Element{
			ranch.Text{Style: style, Child: label, Overflow: ranch.TextOverflowClip},
		},
	}
}

func changeRowFor(row fileRow, selected bool, sel int, f *Files) ranch.Element {
	marker := "  "
	if selected {
		marker = "▸ "
	}
	label := fmt.Sprintf("%s%s%s %s", indent(row.depth), marker, codeText(row.change.Code), row.name)
	style := ranch.TextStyle{Color: codeColor(row.change)}
	boxStyle := ranch.BoxStyle{Flex: ranch.StyleFlexRow}
	if selected {
		boxStyle.Background = ranch.ColorHex(selectedBackground)
		style.Bold = true
	}
	return ranch.Box{
		Style: boxStyle,
		OnClick: func() {
			f.SelectVisible(sel)
			if f.onSelect != nil {
				f.onSelect()
			}
		},
		Children: []ranch.Element{
			ranch.Text{Style: style, Child: label, Overflow: ranch.TextOverflowClip},
		},
	}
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
		})
	}
	return roots
}

func FileRowCount(changes []git.Change, collapsed map[string]bool) int {
	return len(buildFileRows(changes, collapsed))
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
