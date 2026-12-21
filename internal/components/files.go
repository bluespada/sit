package components

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"

	"github.com/bluespada/ranch"
	"github.com/bluespada/sit/internal/state"
	"github.com/bluespada/sit/internal/util/git"
)

var (
	selectedBackground = "#2A2D3A"
	markedBackground   = "#2E5A44"
)

type ReviewBadge struct {
	Total    int
	Open     int
	Blockers int
}

type FilesState struct {
	Changes   *ranch.Store[[]git.Change]
	Cursor    *ranch.Store[int]
	ScrollPos *ranch.Store[int]
	Collapsed *ranch.Store[map[string]bool]
	Marks     *ranch.Store[map[string]bool]
	Anchor    *ranch.Store[int]
	Review    *ranch.Store[map[string]ReviewBadge]
}

type Files struct {
	state    FilesState
	layout   *state.Layout
	onSelect func()

	mu           sync.Mutex
	rowCache     []fileRow
	rowChanges   uint64
	rowCollapsed uint64
}

type FileSelection struct {
	Dir    bool
	Path   string
	Change git.Change
}

func NewFiles(layout *state.Layout, onSelect func()) *Files {
	return &Files{
		layout:   layout,
		onSelect: onSelect,
		state: FilesState{
			Changes:   ranch.NewStore[[]git.Change](nil),
			Cursor:    ranch.NewStore(0),
			ScrollPos: ranch.NewStore(0),
			Collapsed: ranch.NewStore(map[string]bool{}),
			Marks:     ranch.NewStore(map[string]bool{}),
			Anchor:    ranch.NewStore(-1),
			Review:    ranch.NewStore(map[string]ReviewBadge{}),
		},
	}
}

func (f *Files) Changes() []git.Change { return f.state.Changes.Get() }

func (f *Files) ChangesVersion() uint64 { return f.state.Changes.Version() }

func (f *Files) ChangesStore() *ranch.Store[[]git.Change] { return f.state.Changes }

func (f *Files) CollapsedStore() *ranch.Store[map[string]bool] { return f.state.Collapsed }

func (f *Files) SetReviewBadges(badges map[string]ReviewBadge) {
	if len(badges) == 0 && len(f.state.Review.Get()) == 0 {
		return
	}
	f.state.Review.Set(badges)
}

func (f *Files) Cursor() int { return f.state.Cursor.Get() }

func (f *Files) rows() []fileRow {
	changes := f.Changes()
	collapsed := f.state.Collapsed.Get()
	changesVersion := f.state.Changes.Version()
	collapsedVersion := f.state.Collapsed.Version()
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.rowCache != nil && f.rowChanges == changesVersion && f.rowCollapsed == collapsedVersion {
		return f.rowCache
	}
	f.rowCache = buildFileRows(changes, collapsed)
	f.rowChanges = changesVersion
	f.rowCollapsed = collapsedVersion
	return f.rowCache
}

func (f *Files) Selection() (FileSelection, bool) {
	rows := f.rows()
	cursor := f.Cursor()
	for _, row := range rows {
		if cursor == 0 {
			if row.kind == rowDir {
				return FileSelection{Dir: true, Path: row.path}, true
			}
			return FileSelection{Path: row.path, Change: row.change}, true
		}
		cursor--
	}
	return FileSelection{}, false
}

func (f *Files) IndexByPath(path string) int {
	for i, row := range f.rows() {
		if row.kind == rowFile && row.path == path {
			return i
		}
	}
	return -1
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
	f.pruneMarks()
}

func (f *Files) pruneMarks() {
	current := f.state.Marks.Get()
	if len(current) == 0 {
		return
	}
	present := make(map[string]bool, len(f.Changes()))
	for _, c := range f.Changes() {
		present[c.Path] = true
	}
	next := make(map[string]bool, len(current))
	for path := range current {
		if present[path] {
			next[path] = true
		}
	}
	if len(next) != len(current) {
		f.state.Marks.Set(next)
	}
}

func (f *Files) MarkedChanges() []git.Change {
	marks := f.state.Marks.Get()
	if len(marks) == 0 {
		return nil
	}
	out := make([]git.Change, 0, len(marks))
	for _, c := range f.Changes() {
		if marks[c.Path] {
			out = append(out, c)
		}
	}
	return out
}

func (f *Files) HasMarks() bool { return len(f.state.Marks.Get()) > 0 }

func (f *Files) ClearMarks() {
	if len(f.state.Marks.Get()) > 0 {
		f.state.Marks.Set(map[string]bool{})
	}
	f.state.Anchor.Set(-1)
}

func (f *Files) ToggleMark() {
	selection, ok := f.Selection()
	if !ok || selection.Dir {
		return
	}
	next := maps.Clone(f.state.Marks.Get())
	if next == nil {
		next = map[string]bool{}
	}
	if next[selection.Path] {
		delete(next, selection.Path)
	} else {
		next[selection.Path] = true
	}
	f.state.Marks.Set(next)
	f.state.Anchor.Set(-1)
}

func (f *Files) ExtendMark(delta int) {
	rows := f.rows()
	if len(rows) == 0 {
		return
	}
	anchor := f.state.Anchor.Get()
	cursor := f.Cursor()
	if anchor < 0 || anchor >= len(rows) {
		anchor = cursor
		f.state.Anchor.Set(anchor)
	}
	next := clamp(cursor+delta, 0, len(rows)-1)
	f.state.Cursor.Set(next)
	lo, hi := min(anchor, next), max(anchor, next)
	marks := maps.Clone(f.state.Marks.Get())
	if marks == nil {
		marks = map[string]bool{}
	}
	for i := lo; i <= hi; i++ {
		if rows[i].kind == rowFile {
			marks[rows[i].path] = true
		}
	}
	f.state.Marks.Set(marks)
	f.centerCursor()
}

func (f *Files) clampCursor() {
	rows := f.rows()
	f.state.Cursor.Set(clamp(f.Cursor(), 0, max(len(rows)-1, 0)))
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

func (f *Files) SelectVisible(index int) {
	n := len(f.rows())
	f.state.Cursor.Set(clamp(index, 0, max(n-1, 0)))
	f.state.Anchor.Set(-1)
}

func (f *Files) Move(delta int) {
	n := len(f.rows())
	f.state.Cursor.Set(clamp(f.Cursor()+delta, 0, max(n-1, 0)))
	f.state.Anchor.Set(-1)
	f.centerCursor()
}

func (f *Files) Jump(top bool) {
	n := len(f.rows())
	if top {
		f.state.Cursor.Set(0)
	} else {
		f.state.Cursor.Set(max(n-1, 0))
	}
	f.state.Anchor.Set(-1)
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

func (f *Files) centerCursor() {
	rows := f.rows()
	cursorRow := clamp(f.Cursor(), 0, max(len(rows)-1, 0))
	inner := f.innerHeight()
	scroll := clamp(cursorRow-inner/2, 0, max(len(rows)-inner, 0))
	f.state.ScrollPos.Set(scroll)
}

func (f *Files) Render() ranch.Element {
	changes := f.state.Changes.Use()
	cursor := f.state.Cursor.Use()
	collapsed := f.state.Collapsed.Use()
	marks := f.state.Marks.Use()
	review := f.state.Review.Use()
	focus := f.layout.Focus.Use()
	height := f.layout.FilesHeight.Use()
	focused := focus == state.FocusFiles
	rows := f.rows()
	count := len(rows)
	if count == 0 {
		count = 1
	}
	row := func(i int) ranch.Element {
		if len(rows) == 0 {
			return ranch.Text{Style: ranch.TextStyle{Dim: true, Color: ranch.ColorBrightBlack}, Child: "Working tree clean"}
		}
		r := rows[i]
		selected := focused && cursor == i
		if r.kind == rowDir {
			return dirRow(r, selected, i, collapsed[r.path], f)
		}
		return changeRowFor(r, selected, i, marks[r.path], review[r.path], f)
	}
	return ranch.Box{
		Style:    ranch.BoxStyle{Flex: ranch.StyleFlexCol},
		Children: []ranch.Element{panel(state.FocusFiles, focused, fmt.Sprintf("Files · %d", len(changes)), count, row, height, f.state.ScrollPos)},
	}
}

type fileRowKind int

const (
	rowDir fileRowKind = iota
	rowFile
)

type fileRow struct {
	kind   fileRowKind
	depth  int
	name   string
	path   string
	change git.Change
}

func buildFileRows(changes []git.Change, collapsed map[string]bool) []fileRow {
	rows := make([]fileRow, 0, len(changes)+2)
	indices := make([]int, 0, len(changes))
	nested := false
	for i, c := range changes {
		indices = append(indices, i)
		if strings.Contains(c.Path, "/") {
			nested = true
		}
	}
	if len(indices) == 0 {
		return rows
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
	return rows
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
		Draw:  paintRowFill,
		OnClick: func() {
			f.SelectVisible(sel)
			if f.onSelect != nil {
				f.onSelect()
			}
		},
		Children: []ranch.Element{
			ranch.Text{Style: clipped(style), Child: label},
		},
	}
}

func changeRowFor(row fileRow, selected bool, sel int, marked bool, badge ReviewBadge, f *Files) ranch.Element {
	marker := "  "
	if selected {
		marker = "▸ "
	}
	codeStyle := fileCodeStyle(row.change, badge)
	nameStyle := ranch.TextStyle{Color: ranch.ColorHex(defaultFg)}
	boxStyle := ranch.BoxStyle{Flex: ranch.StyleFlexRow}
	if marked {
		boxStyle.Background = ranch.ColorHex(markedBackground)
		codeStyle = ranch.TextStyle{Color: ranch.ColorDefault}
		nameStyle = ranch.TextStyle{Color: ranch.ColorDefault}
	}
	if selected {
		if !marked {
			boxStyle.Background = ranch.ColorHex(selectedBackground)
		}
		codeStyle.Bold = true
		nameStyle.Bold = true
		if codeStyle.Dim {
			codeStyle.Dim = false
			codeStyle.Color = ranch.ColorDefault
		}
	}
	return fileRowCells(f, sel, boxStyle, indent(row.depth)+marker+rowCode(row.change.Code, badge), row.name, codeStyle, nameStyle)
}

func fileRowCells(f *Files, sel int, boxStyle ranch.BoxStyle, code, name string, codeStyle, nameStyle ranch.TextStyle) ranch.Element {
	return ranch.Box{
		Style: boxStyle,
		Draw:  paintRowFill,
		OnClick: func() {
			f.SelectVisible(sel)
			if f.onSelect != nil {
				f.onSelect()
			}
		},
		Children: []ranch.Element{
			ranch.Text{Style: clipped(codeStyle), Child: code},
			ranch.Text{Style: clipped(nameStyle), Child: " " + name},
		},
	}
}

func fileCodeStyle(c git.Change, badge ReviewBadge) ranch.TextStyle {
	if badge.Total > 0 {
		switch {
		case badge.Blockers > 0:
			return ranch.TextStyle{Color: ranch.ColorRed, Bold: true}
		case badge.Open > 0:
			return ranch.TextStyle{Color: ranch.ColorYellow, Bold: true}
		default:
			return ranch.TextStyle{Color: ranch.ColorGreen, Bold: true}
		}
	}
	if c.Code == '?' {
		return ranch.TextStyle{Dim: true, Color: ranch.ColorBrightBlack}
	}
	return ranch.TextStyle{Color: codeColor(c)}
}

func rowCode(code byte, badge ReviewBadge) string {
	if badge.Total == 0 {
		return codeText(code)
	}
	if code == '?' {
		return "R?"
	}
	return "R" + codeText(code)
}

func panel(focus state.Focus, focused bool, label string, count int, row func(int) ranch.Element, height int, offset *ranch.Store[int]) ranch.Element {
	if label == "" {
		label = focus.Title()
	}
	if focused {
		label = "▸ " + label
	}
	border := ranch.BorderOutline{BorderLabel: label, Variant: ranch.BorderVariantRounded}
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
		Children: []ranch.Element{
			ranch.ListView{
				Style: ranch.ScrollStyle{
					Height:    max(height-2, 1),
					ScrollBar: ranch.ScrollBarThin,
					HideAfter: scrollBarIdle,
				},
				Count:     count,
				RowHeight: 1,
				Offset:    offset,
				Row:       row,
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
	case c.Code == 'D':
		return ranch.ColorRed
	default:
		return ranch.ColorYellow
	}
}
