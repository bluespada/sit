package components

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/bluespada/ranch"
	"github.com/bluespada/sit/internal/state"
)

type PreviewState struct {
	Title     *ranch.Store[string]
	Stats     *ranch.Store[string]
	Lines     *ranch.Store[[]DiffLine]
	Image     *ranch.Store[string]
	ScrollPos *ranch.Store[int]
	Cursor    *ranch.Store[int]
	Anchor    *ranch.Store[int]
	Picked    *ranch.Store[map[int]bool]
	Marks     *ranch.Store[map[int]int]
	Comments  *ranch.Store[[]PreviewComment]
	Focused   *ranch.Store[bool]
}

type PreviewComment struct {
	ID       int
	Parent   int
	Path     string
	Side     byte
	Line     int
	End      int
	Severity string
	Status   string
	Body     string
}

type previewRowRef struct {
	lineIdx int
	anchor  int
	spans   []ranch.Span
	boxed   bool
	border  ranch.Color
}

type Preview struct {
	state  PreviewState
	layout *state.Layout

	mu            sync.Mutex
	cacheVersion  uint64
	cacheComments uint64
	cacheWidth    int
	cache         []DiffLine
	refsValid     bool
	refsLines     uint64
	refsComments  uint64
	refsBase      int
	refsEff       int
	refsHeight    int
	refs          []previewRowRef
	refsWrapped   []DiffLine
	rangeAll      bool
	clickMode     atomic.Bool
	lastAnchor    int
	lastCursor    int
	lastRange     bool
}

func (p *Preview) SetRangeAll(enabled bool) { p.rangeAll = enabled }

func (p *Preview) SetClickMode(enabled bool) { p.clickMode.Store(enabled) }

func (p *Preview) ClickLine(src int) {
	if !p.clickMode.Load() {
		return
	}
	lines := p.state.Lines.Get()
	if src < 0 || src >= len(lines) || !p.selectable(lines[src]) {
		return
	}
	p.SetCursor(src)
	if anchor := p.state.Anchor.Get(); anchor >= 0 {
		p.applyRange(anchor, src)
	}
}

func NewPreview(layout *state.Layout) *Preview {
	return &Preview{
		layout: layout,
		state: PreviewState{
			Title:     ranch.NewStore("Preview"),
			Stats:     ranch.NewStore(""),
			Lines:     ranch.NewStore[[]DiffLine](nil),
			Image:     ranch.NewStore(""),
			ScrollPos: ranch.NewStore(0),
			Cursor:    ranch.NewStore(-1),
			Anchor:    ranch.NewStore(-1),
			Picked:    ranch.NewStore(map[int]bool{}),
			Marks:     ranch.NewStore(map[int]int{}),
			Comments:  ranch.NewStore[[]PreviewComment](nil),
			Focused:   ranch.NewStore(false),
		},
	}
}

func (p *Preview) Title() string { return p.state.Title.Get() }

func (p *Preview) SetFocused(focused bool) {
	if p.state.Focused.Get() == focused {
		return
	}
	p.state.Focused.Set(focused)
}

func (p *Preview) Offset() int { return p.state.ScrollPos.Get() }

func (p *Preview) Lines() []DiffLine { return p.state.Lines.Get() }

func (p *Preview) LinesVersion() uint64 { return p.state.Lines.Version() }

func (p *Preview) CommentsVersion() uint64 { return p.state.Comments.Version() }

func (p *Preview) Image() string { return p.state.Image.Get() }

func (p *Preview) SetImage(title, data string) {
	if p.state.Title.Get() != title {
		p.state.Title.Set(title)
	}
	if p.state.Stats.Get() != "image" {
		p.state.Stats.Set("image")
	}
	if p.state.Image.Get() != data {
		p.state.Image.Set(data)
	}
	if len(p.state.Lines.Get()) > 0 {
		p.state.Lines.Set(nil)
	}
	if p.state.ScrollPos.Get() != 0 {
		p.state.ScrollPos.Set(0)
	}
	p.resetCursor(0)
}

func (p *Preview) resetCursor(n int) {
	if p.state.Cursor.Get() >= 0 {
		p.state.Cursor.Set(clamp(p.state.Cursor.Get(), 0, max(n-1, 0)))
	}
	p.state.Anchor.Set(-1)
	if len(p.state.Picked.Get()) > 0 {
		p.state.Picked.Set(map[int]bool{})
	}
}

func (p *Preview) EnterLineMode() {
	cur := p.state.Cursor.Get()
	if cur < 0 {
		cur = 0
	}
	if next := p.nearestSelectable(cur, 1); next >= 0 {
		p.state.Cursor.Set(next)
		return
	}
	if prev := p.nearestSelectable(cur, -1); prev >= 0 {
		p.state.Cursor.Set(prev)
		return
	}
	n := len(p.state.Lines.Get())
	p.state.Cursor.Set(clamp(cur, 0, max(n-1, 0)))
}

func (p *Preview) selectable(line DiffLine) bool {
	if line.Path == "" {
		return false
	}
	switch line.Kind {
	case lineAdd, lineDel:
		return true
	case lineCtx:
		return p.rangeAll
	}
	return false
}

func (p *Preview) nearestSelectable(idx, step int) int {
	lines := p.state.Lines.Get()
	n := len(lines)
	if n == 0 {
		return -1
	}
	idx = clamp(idx, 0, n-1)
	for i := idx; i >= 0 && i < n; i += step {
		if p.selectable(lines[i]) {
			return i
		}
	}
	return -1
}

func (p *Preview) ExitLineMode() {
	p.state.Cursor.Set(-1)
	p.ClearSelection()
}

func (p *Preview) MoveCursor(delta int) {
	lines := p.state.Lines.Get()
	if len(lines) == 0 {
		return
	}
	cur := p.state.Cursor.Get()
	if cur < 0 {
		cur = 0
	}
	step := 1
	remaining := delta
	if delta < 0 {
		step = -1
		remaining = -delta
	}
	target := cur
	for i := 0; i < remaining; i++ {
		next := p.nearestSelectable(target+step, step)
		if next < 0 {
			break
		}
		target = next
	}
	p.state.Cursor.Set(target)
	if anchor := p.state.Anchor.Get(); anchor >= 0 {
		p.applyRange(anchor, target)
	}
	p.ensureVisible(target)
}

func (p *Preview) JumpCursor(top bool) {
	lines := p.state.Lines.Get()
	n := len(lines)
	if n == 0 {
		return
	}
	cur := p.nearestSelectable(n-1, -1)
	if top {
		cur = p.nearestSelectable(0, 1)
	}
	if cur < 0 {
		cur = 0
	}
	p.state.Cursor.Set(cur)
	if anchor := p.state.Anchor.Get(); anchor >= 0 {
		p.applyRange(anchor, cur)
	}
	p.ensureVisible(cur)
}

func (p *Preview) SelectNearest(idx int) {
	if idx < 0 || len(p.state.Lines.Get()) == 0 {
		return
	}
	if next := p.nearestSelectable(idx, 1); next >= 0 {
		p.SetCursor(next)
		return
	}
	if prev := p.nearestSelectable(idx, -1); prev >= 0 {
		p.SetCursor(prev)
	}
}

func (p *Preview) SetCursor(idx int) {
	n := len(p.state.Lines.Get())
	if n == 0 {
		return
	}
	idx = clamp(idx, 0, n-1)
	p.state.Cursor.Set(idx)
	p.ensureVisible(idx)
}

func (p *Preview) CursorLine() int { return p.state.Cursor.Get() }

func (p *Preview) SetMarks(marks map[int]int) {
	if len(marks) == 0 && len(p.state.Marks.Get()) == 0 {
		return
	}
	p.state.Marks.Set(marks)
}

func (p *Preview) MarksList() map[int]int { return p.state.Marks.Get() }

func (p *Preview) SetComments(comments []PreviewComment) {
	if slices.Equal(comments, p.state.Comments.Get()) {
		return
	}
	p.state.Comments.Set(comments)
}

func (p *Preview) TogglePick() {
	lines := p.state.Lines.Get()
	cur := p.state.Cursor.Get()
	if cur < 0 || cur >= len(lines) {
		return
	}
	if lines[cur].Kind != lineAdd && lines[cur].Kind != lineDel {
		return
	}
	next := maps.Clone(p.state.Picked.Get())
	if next == nil {
		next = map[int]bool{}
	}
	if next[cur] {
		delete(next, cur)
	} else {
		next[cur] = true
	}
	p.state.Picked.Set(next)
	p.state.Anchor.Set(-1)
}

func (p *Preview) BeginRange() {
	if p.state.Anchor.Get() >= 0 {
		p.ClearSelection()
		return
	}
	n := len(p.state.Lines.Get())
	if n == 0 {
		return
	}
	if len(p.state.Picked.Get()) > 0 {
		p.state.Picked.Set(map[int]bool{})
	}
	p.state.Anchor.Set(clamp(p.state.Cursor.Get(), 0, n-1))
}

func (p *Preview) applyRange(anchor, cur int) {
	lines := p.state.Lines.Get()
	lo, hi := min(anchor, cur), max(anchor, cur)
	next := map[int]bool{}
	for i := lo; i <= hi && i < len(lines); i++ {
		if lines[i].Kind == lineAdd || lines[i].Kind == lineDel || (p.rangeAll && lines[i].Kind == lineCtx) {
			next[i] = true
		}
	}
	p.state.Picked.Set(next)
}

func (p *Preview) SwapSelectionEnd() {
	anchor := p.state.Anchor.Get()
	if anchor < 0 {
		return
	}
	cur := p.state.Cursor.Get()
	p.state.Anchor.Set(cur)
	p.SetCursor(anchor)
	p.applyRange(cur, anchor)
}

func (p *Preview) Reselect() {
	if !p.lastRange {
		return
	}
	p.state.Anchor.Set(p.lastAnchor)
	p.SetCursor(p.lastCursor)
	p.applyRange(p.lastAnchor, p.lastCursor)
}

func (p *Preview) ClearSelection() {
	if anchor := p.state.Anchor.Get(); anchor >= 0 {
		p.lastAnchor = anchor
		p.lastCursor = p.state.Cursor.Get()
		p.lastRange = true
	}
	p.state.Anchor.Set(-1)
	if len(p.state.Picked.Get()) > 0 {
		p.state.Picked.Set(map[int]bool{})
	}
}

func (p *Preview) PickedLines() map[int]bool { return p.state.Picked.Get() }

func (p *Preview) HunkPicks() map[int]bool {
	lines := p.state.Lines.Get()
	cur := p.state.Cursor.Get()
	if cur < 0 || cur >= len(lines) {
		return nil
	}
	target := lines[cur]
	next := map[int]bool{}
	for i, line := range lines {
		if line.Path == target.Path && line.Hunk == target.Hunk && (line.Kind == lineAdd || line.Kind == lineDel) {
			next[i] = true
		}
	}
	return next
}

func previewLineNumber(line DiffLine) int {
	if line.Side() == 'L' {
		return line.Old
	}
	return line.New
}

func previewAnchorEnd(c PreviewComment) int {
	if c.End > c.Line {
		return c.End
	}
	return c.Line
}

func previewAnchorRange(c PreviewComment) (int, int) {
	lo, hi := c.Line, previewAnchorEnd(c)
	if hi < lo {
		lo, hi = hi, lo
	}
	return lo, hi
}

func wrapCommentBody(body string, width int) []string {
	width = max(width, 1)
	var out []string
	for _, paragraph := range strings.Split(body, "\n") {
		if strings.TrimSpace(paragraph) == "" {
			out = append(out, "")
			continue
		}
		line := ""
		for _, word := range strings.Fields(paragraph) {
			runes := []rune(word)
			for len(runes) > 0 && ranch.StringWidth(string(runes)) > width {
				cut := 0
				cols := 0
				for cut < len(runes) && cols+ranch.RuneWidth(runes[cut]) <= width {
					cols += ranch.RuneWidth(runes[cut])
					cut++
				}
				if cut == 0 {
					cut = 1
				}
				if line != "" {
					out = append(out, line)
					line = ""
				}
				out = append(out, string(runes[:cut]))
				runes = runes[cut:]
			}
			if len(runes) == 0 {
				continue
			}
			word = string(runes)
			if line == "" {
				line = word
				continue
			}
			if ranch.StringWidth(line)+1+ranch.StringWidth(word) <= width {
				line += " " + word
				continue
			}
			out = append(out, line)
			line = word
		}
		if line != "" {
			out = append(out, line)
		}
	}
	if len(out) == 0 {
		out = append(out, "")
	}
	return out
}

var (
	commentMajorColor  = "#F9E2AF"
	commentMinorColor  = "#89DCEB"
	commentNitColor    = "#A6ADC8"
	commentOkColor     = "#A6E3A1"
	commentReplyColor  = "#CBA6F7"
	commentBorderColor = "#45475A"
)

func commentGlyph(c PreviewComment) (string, ranch.Color) {
	switch strings.ToLower(c.Status) {
	case "resolved":
		return "✓", ranch.ColorHex(commentOkColor)
	case "wontfix":
		return "⊘", ranch.ColorHex(headerDim)
	}
	switch strings.ToLower(c.Severity) {
	case "blocker":
		return "✗", ranch.ColorHex(removedColor)
	case "major":
		return "▲", ranch.ColorHex(commentMajorColor)
	case "minor":
		return "◆", ranch.ColorHex(commentMinorColor)
	default:
		return "·", ranch.ColorHex(commentNitColor)
	}
}

func commentSeverityColor(severity string) ranch.Color {
	switch strings.ToLower(severity) {
	case "blocker":
		return ranch.ColorHex(removedColor)
	case "major":
		return ranch.ColorHex(commentMajorColor)
	case "minor":
		return ranch.ColorHex(commentMinorColor)
	default:
		return ranch.ColorHex(commentNitColor)
	}
}

func commentStatusColor(c PreviewComment) ranch.Color {
	switch strings.ToLower(c.Status) {
	case "resolved":
		return ranch.ColorHex(commentOkColor)
	case "wontfix":
		return ranch.ColorHex(headerDim)
	default:
		return commentSeverityColor(c.Severity)
	}
}

func boxBorderColor(comments []PreviewComment) ranch.Color {
	openBlocker := false
	allSettled := len(comments) > 0
	for _, c := range comments {
		status := strings.ToLower(c.Status)
		if status == "" {
			status = "open"
		}
		if status != "open" {
			continue
		}
		allSettled = false
		if strings.EqualFold(c.Severity, "blocker") {
			openBlocker = true
		}
	}
	switch {
	case openBlocker:
		return ranch.ColorHex(removedColor)
	case allSettled:
		return ranch.ColorHex(headerDim)
	default:
		return ranch.ColorHex(commentBorderColor)
	}
}

type previewBoxes struct {
	byLine []bool
	ofLine []int
	groups [][]PreviewComment
}

func buildBoxes(lines []DiffLine, comments []PreviewComment) previewBoxes {
	out := previewBoxes{byLine: make([]bool, len(lines)), ofLine: make([]int, len(lines))}
	for i := range out.ofLine {
		out.ofLine[i] = -1
	}
	if len(comments) == 0 || len(lines) == 0 {
		return out
	}
	type anchor struct {
		lo, hi  int
		comment PreviewComment
	}
	anchors := make([]anchor, 0, len(comments))
	for _, c := range comments {
		lo, hi := previewAnchorRange(c)
		start, end := -1, -1
		for i, line := range lines {
			if line.Kind != lineAdd && line.Kind != lineDel && line.Kind != lineCtx {
				continue
			}
			if line.Path != c.Path || line.Side() != c.Side {
				continue
			}
			n := previewLineNumber(line)
			if n == lo && start < 0 {
				start = i
			}
			if n == hi {
				end = i
			}
		}
		if end < 0 {
			end = start
		}
		if start < 0 {
			start = end
		}
		if start < 0 || end < 0 {
			continue
		}
		if end < start {
			start, end = end, start
		}
		anchors = append(anchors, anchor{lo: start, hi: end, comment: c})
		for i := start; i <= end; i++ {
			out.byLine[i] = true
		}
	}
	box := -1
	for i := range lines {
		if !out.byLine[i] {
			box = -1
			continue
		}
		if box < 0 {
			box = len(out.groups)
			out.groups = append(out.groups, nil)
		}
		out.ofLine[i] = box
	}
	for _, a := range anchors {
		b := out.ofLine[a.hi]
		if b < 0 {
			b = out.ofLine[a.lo]
		}
		if b >= 0 {
			out.groups[b] = append(out.groups[b], a.comment)
		}
	}
	return out
}

type threadedComment struct {
	comment PreviewComment
	depth   int
}

func commentThreads(comments []PreviewComment) [][]threadedComment {
	ids := make(map[int]bool, len(comments))
	for _, c := range comments {
		ids[c.ID] = true
	}
	children := map[int][]PreviewComment{}
	var roots []PreviewComment
	for _, c := range comments {
		if c.Parent != 0 && ids[c.Parent] {
			children[c.Parent] = append(children[c.Parent], c)
			continue
		}
		roots = append(roots, c)
	}
	seen := make(map[int]bool, len(comments))
	var walk func(c PreviewComment, depth int, out *[]threadedComment)
	walk = func(c PreviewComment, depth int, out *[]threadedComment) {
		if seen[c.ID] {
			return
		}
		seen[c.ID] = true
		*out = append(*out, threadedComment{comment: c, depth: depth})
		for _, child := range children[c.ID] {
			walk(child, depth+1, out)
		}
	}
	threads := make([][]threadedComment, 0, len(roots))
	for _, root := range roots {
		thread := make([]threadedComment, 0, 1)
		walk(root, 0, &thread)
		threads = append(threads, thread)
	}
	return threads
}

type boxEdge uint8

const (
	boxEdgeTop boxEdge = iota
	boxEdgeSep
	boxEdgeBottom
)

func boxBorderRow(edge boxEdge, width int, color ranch.Color) []ranch.Span {
	left, right := "┌", "┐"
	switch edge {
	case boxEdgeSep:
		left, right = "├", "┤"
	case boxEdgeBottom:
		left, right = "└", "┘"
	}
	style := ranch.TextStyle{Color: color}
	return []ranch.Span{
		{Text: left, Style: style},
		{Text: strings.Repeat("─", max(width-2, 0)), Style: style},
		{Text: right, Style: style},
	}
}

func boxContentRow(spans []ranch.Span, rowWidth int, border ranch.Color) []ranch.Span {
	inner := max(rowWidth-4, 1)
	used := 0
	for _, span := range spans {
		used += ranch.StringWidth(span.Text)
	}
	edge := ranch.TextStyle{Color: border}
	out := make([]ranch.Span, 0, len(spans)+3)
	out = append(out, ranch.Span{Text: "│ ", Style: edge})
	out = append(out, spans...)
	if used < inner {
		out = append(out, ranch.Span{Text: strings.Repeat(" ", inner-used)})
	}
	out = append(out, ranch.Span{Text: " │", Style: edge})
	return out
}

func threadRows(thread []threadedComment, rowWidth int, border ranch.Color) [][]ranch.Span {
	inner := max(rowWidth-4, 1)
	dim := ranch.TextStyle{Color: ranch.ColorHex(headerDim)}
	bodyStyle := ranch.TextStyle{Color: ranch.ColorHex(defaultFg)}
	rows := make([][]ranch.Span, 0, len(thread))
	for _, tc := range thread {
		c := tc.comment
		status := strings.ToLower(c.Status)
		if status == "" {
			status = "open"
		}
		severity := strings.ToLower(c.Severity)
		if severity == "" {
			severity = "nit"
		}
		glyph, glyphColor := commentGlyph(c)
		prefixWidth := tc.depth * 2
		header := make([]ranch.Span, 0, 7)
		if tc.depth > 0 {
			header = append(header, ranch.Span{
				Text:  strings.Repeat("  ", tc.depth) + "↳ ",
				Style: ranch.TextStyle{Color: ranch.ColorHex(commentReplyColor)},
			})
			prefixWidth += 2
		}
		header = append(header,
			ranch.Span{Text: glyph + " ", Style: ranch.TextStyle{Bold: true, Color: glyphColor}},
			ranch.Span{Text: fmt.Sprintf("#%d ", c.ID), Style: ranch.TextStyle{Bold: true, Color: ranch.ColorHex(hashColor)}},
			ranch.Span{Text: severity + " ", Style: ranch.TextStyle{Bold: true, Color: commentSeverityColor(severity)}},
			ranch.Span{Text: "· ", Style: dim},
			ranch.Span{Text: status, Style: ranch.TextStyle{Color: commentStatusColor(c)}},
		)
		headerWidth := 0
		for _, span := range header {
			headerWidth += ranch.StringWidth(span.Text)
		}
		if status == "resolved" || status == "wontfix" {
			folded := ranch.TextStyle{Color: ranch.ColorHex(commentNitColor)}
			lines := wrapCommentBody(c.Body, max(inner-headerWidth-3, 10))
			row := append(slices.Clone(header),
				ranch.Span{Text: " · ", Style: dim},
				ranch.Span{Text: lines[0], Style: folded},
			)
			rows = append(rows, boxContentRow(row, rowWidth, border))
			indent := strings.Repeat(" ", prefixWidth+2)
			for _, extra := range lines[1:] {
				rows = append(rows, boxContentRow([]ranch.Span{{Text: indent + extra, Style: folded}}, rowWidth, border))
			}
			continue
		}
		rows = append(rows, boxContentRow(header, rowWidth, border))
		indent := strings.Repeat(" ", prefixWidth)
		for _, line := range wrapCommentBody(c.Body, max(inner-prefixWidth, 10)) {
			rows = append(rows, boxContentRow([]ranch.Span{{Text: indent + line, Style: bodyStyle}}, rowWidth, border))
		}
	}
	return rows
}

func boxedDiffRow(line DiffLine, width, digits, cursor int, picked map[int]bool, border ranch.Color) ranch.Element {
	inner := max(width-4, 1)
	spans := diffRowSpans(line, inner, digits, cursor, picked)
	used := 0
	for _, span := range spans {
		used += ranch.StringWidth(span.Text)
	}
	edge := ranch.TextStyle{Color: border}
	out := make([]ranch.Span, 0, len(spans)+3)
	out = append(out, ranch.Span{Text: "│ ", Style: edge})
	out = append(out, spans...)
	if used < inner {
		out = append(out, ranch.Span{Text: strings.Repeat(" ", inner-used)})
	}
	out = append(out, ranch.Span{Text: " │", Style: edge})
	return ranch.Spans{Lines: [][]ranch.Span{out}, Style: ranch.TextStyle{Color: ranch.ColorHex(defaultFg)}}
}

func buildPreviewRefs(wrapped []DiffLine, boxes previewBoxes, rowWidth int) []previewRowRef {
	refs := make([]previewRowRef, 0, len(wrapped))
	if len(boxes.groups) == 0 {
		for i := range wrapped {
			refs = append(refs, previewRowRef{lineIdx: i})
		}
		return refs
	}
	boxAt := func(src int) int {
		if src < 0 || src >= len(boxes.ofLine) {
			return -1
		}
		return boxes.ofLine[src]
	}
	for i := 0; i < len(wrapped); {
		box := boxAt(wrapped[i].Src)
		if box < 0 {
			refs = append(refs, previewRowRef{lineIdx: i})
			i++
			continue
		}
		comments := boxes.groups[box]
		border := boxBorderColor(comments)
		anchor := wrapped[i].Src
		refs = append(refs, previewRowRef{lineIdx: -1, anchor: anchor, spans: boxBorderRow(boxEdgeTop, rowWidth, border)})
		for i < len(wrapped) && boxAt(wrapped[i].Src) == box {
			refs = append(refs, previewRowRef{lineIdx: i, boxed: true, border: border})
			i++
		}
		for _, thread := range commentThreads(comments) {
			refs = append(refs, previewRowRef{lineIdx: -1, anchor: anchor, spans: boxBorderRow(boxEdgeSep, rowWidth, border)})
			for _, row := range threadRows(thread, rowWidth, border) {
				refs = append(refs, previewRowRef{lineIdx: -1, anchor: anchor, spans: row})
			}
		}
		refs = append(refs, previewRowRef{lineIdx: -1, anchor: anchor, spans: boxBorderRow(boxEdgeBottom, rowWidth, border)})
	}
	return refs
}

func (p *Preview) ContentWidth() int {
	return max(p.previewWidth()-3, 4)
}

func (p *Preview) previewWidth() int {
	width, _ := p.layout.Dimensions()
	sidebarWidth := SidebarWidth(width, p.layout.SidebarWidth.Get())
	if p.layout.Expanded.Get() {
		sidebarWidth = 0
	}
	return max(width-sidebarWidth, 10)
}

func (p *Preview) rows(lines []DiffLine, comments []PreviewComment) ([]DiffLine, []previewRowRef, int) {
	_, height := p.layout.Dimensions()
	inner := previewInner(height)
	rowWidth := max(p.previewWidth()-2, 4)
	linesVersion := p.state.Lines.Version()
	commentsVersion := p.state.Comments.Version()
	p.mu.Lock()
	if p.refsValid && p.refsLines == linesVersion && p.refsComments == commentsVersion && p.refsBase == rowWidth && p.refsHeight == inner {
		wrapped, refs, eff := p.refsWrapped, p.refs, p.refsEff
		p.mu.Unlock()
		return wrapped, refs, eff
	}
	p.mu.Unlock()
	baseWidth := rowWidth
	boxes := buildBoxes(lines, comments)
	wrapped := p.wrapped(lines, rowWidth, comments)
	refs := buildPreviewRefs(wrapped, boxes, rowWidth)
	if len(refs) > inner && rowWidth > 8 {
		rowWidth--
		wrapped = p.wrapped(lines, rowWidth, comments)
		refs = buildPreviewRefs(wrapped, boxes, rowWidth)
	}
	p.mu.Lock()
	p.refs, p.refsWrapped, p.refsLines, p.refsComments, p.refsBase, p.refsEff, p.refsHeight, p.refsValid = refs, wrapped, linesVersion, commentsVersion, baseWidth, rowWidth, inner, true
	p.mu.Unlock()
	return wrapped, refs, rowWidth
}

func (p *Preview) ensureVisible(cur int) {
	wrapped, refs, _ := p.rows(p.state.Lines.Get(), p.state.Comments.Get())
	row := -1
	for i, ref := range refs {
		if ref.lineIdx >= 0 && wrapped[ref.lineIdx].Src == cur {
			row = i
			break
		}
	}
	if row < 0 {
		return
	}
	_, height := p.layout.Dimensions()
	inner := previewInner(height)
	offset := p.state.ScrollPos.Get()
	if row < offset {
		p.state.ScrollPos.Set(row)
		return
	}
	if row >= offset+inner {
		p.state.ScrollPos.Set(row - inner + 1)
	}
}

func (p *Preview) Set(title string, lines []DiffLine, reset bool) {
	again := p.state.Title.Get() == title && linesEqual(p.state.Lines.Get(), lines)
	if again {
		if reset && p.state.ScrollPos.Get() != 0 {
			p.state.ScrollPos.Set(0)
		}
		if p.state.Image.Get() != "" {
			p.state.Image.Set("")
		}
		p.resetCursor(len(lines))
		return
	}
	if p.state.Image.Get() != "" {
		p.state.Image.Set("")
	}
	p.state.Title.Set(title)
	p.state.Stats.Set(diffStats(lines))
	p.state.Lines.Set(lines)
	p.resetCursor(len(lines))
	if reset {
		p.state.ScrollPos.Set(0)
		return
	}
	_, height := p.layout.Dimensions()
	_, refs, _ := p.rows(lines, p.state.Comments.Get())
	maxOffset := max(len(refs)-previewInner(height), 0)
	p.state.ScrollPos.Set(clamp(p.state.ScrollPos.Get(), 0, maxOffset))
}

func diffStats(lines []DiffLine) string {
	added, removed := 0, 0
	for _, line := range lines {
		switch line.Kind {
		case lineAdd:
			added++
		case lineDel:
			removed++
		}
	}
	if added == 0 && removed == 0 {
		return ""
	}
	return fmt.Sprintf("+%d −%d", added, removed)
}

func (p *Preview) Scroll(delta int) {
	p.state.ScrollPos.Set(clamp(p.state.ScrollPos.Get()+delta, 0, p.maxScroll()))
}

func (p *Preview) maxScroll() int {
	_, height := p.layout.Dimensions()
	_, refs, _ := p.rows(p.state.Lines.Get(), p.state.Comments.Get())
	return max(len(refs)-previewInner(height), 0)
}

func (p *Preview) VisibleRows() int {
	_, height := p.layout.Dimensions()
	return max(previewInner(height), 1)
}

func (p *Preview) ViewportLine(where int) int {
	wrapped, refs, _ := p.rows(p.state.Lines.Get(), p.state.Comments.Get())
	if len(refs) == 0 {
		return -1
	}
	inner := p.VisibleRows()
	offset := clamp(p.state.ScrollPos.Get(), 0, max(len(refs)-inner, 0))
	row := offset
	switch where {
	case 1:
		row += inner / 2
	case 2:
		row += inner - 1
	}
	row = clamp(row, 0, len(refs)-1)
	for i := row; i < len(refs); i++ {
		if refs[i].lineIdx >= 0 && p.selectable(wrapped[refs[i].lineIdx]) {
			return wrapped[refs[i].lineIdx].Src
		}
	}
	for i := row; i >= 0; i-- {
		if refs[i].lineIdx >= 0 && p.selectable(wrapped[refs[i].lineIdx]) {
			return wrapped[refs[i].lineIdx].Src
		}
	}
	return -1
}

func (p *Preview) PlaceCursor(where int) {
	wrapped, refs, _ := p.rows(p.state.Lines.Get(), p.state.Comments.Get())
	cur := p.state.Cursor.Get()
	if cur < 0 {
		return
	}
	row := -1
	for i, ref := range refs {
		if ref.lineIdx >= 0 && wrapped[ref.lineIdx].Src == cur {
			row = i
			break
		}
	}
	if row < 0 {
		return
	}
	inner := p.VisibleRows()
	offset := row
	switch where {
	case 1:
		offset = row - inner/2
	case 2:
		offset = row - inner + 1
	}
	p.state.ScrollPos.Set(clamp(offset, 0, max(len(refs)-inner, 0)))
}

func (p *Preview) contentWidth(lines []DiffLine) int {
	return max(p.previewWidth()-2-gutterCols(gutterDigits(lines)), 1)
}

func (p *Preview) wrapped(lines []DiffLine, rowWidth int, comments []PreviewComment) []DiffLine {
	width := max(rowWidth-gutterCols(gutterDigits(lines)), 1)
	boxes := buildBoxes(lines, comments)
	version := p.state.Lines.Version()
	commentVersion := p.state.Comments.Version()
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.cache != nil && p.cacheVersion == version && p.cacheComments == commentVersion && p.cacheWidth == width {
		return p.cache
	}
	out := make([]DiffLine, 0, len(lines))
	for _, line := range lines {
		lineWidth := width
		if line.Src >= 0 && line.Src < len(boxes.byLine) && boxes.byLine[line.Src] {
			lineWidth = max(width-4, 1)
		}
		out = append(out, wrapLine(line, lineWidth)...)
	}
	p.cache = out
	p.cacheVersion = version
	p.cacheComments = commentVersion
	p.cacheWidth = width
	return p.cache
}

func linesEqual(a, b []DiffLine) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].Bg != b[i].Bg || len(a[i].Spans) != len(b[i].Spans) {
			return false
		}
		for j := range a[i].Spans {
			if a[i].Spans[j] != b[i].Spans[j] {
				return false
			}
		}
	}
	return true
}

func previewInner(height int) int { return max(bodyHeight(height)-2, 1) }

func (p *Preview) Render() ranch.Element {
	title := p.state.Title.Use()
	stats := p.state.Stats.Use()
	lines := p.state.Lines.Use()
	image := p.state.Image.Use()
	focused := p.state.Focused.Use()
	width := p.layout.Width.Use()
	height := p.layout.Height.Use()
	sidebarWidth := SidebarWidth(width, p.layout.SidebarWidth.Use())
	if p.layout.Expanded.Use() {
		sidebarWidth = 0
	}
	previewWidth := max(width-sidebarWidth, 10)
	inner := previewInner(height)
	comments := p.state.Comments.Use()
	wrapped, refs, rowWidth := p.rows(lines, comments)
	label := title
	if stats != "" {
		label = title + " · " + stats
	}
	var child ranch.Element
	if image != "" {
		child = ranch.Image{
			Source: ranch.ImageBinary(image),
			Width:  max(previewWidth-2, 1),
			Height: inner,
			Style:  ranch.ImageStyle{Alignment: ranch.AlignmentCenter},
		}
	} else if len(wrapped) == 0 {
		child = ranch.Text{
			Style: ranch.TextStyle{Dim: true, Wrap: ranch.WrapStyle{Overflow: ranch.TextOverflowClip}},
			Child: "no preview — select a file to inspect its diff",
		}
	} else {
		cursor := p.state.Cursor.Use()
		picked := p.state.Picked.Use()
		digits := gutterDigits(wrapped)
		child = ranch.ListView{
			Style: ranch.ScrollStyle{
				Height:          inner,
				ScrollBarCustom: thinScrollBar(),
				HideAfter:       scrollBarIdle,
			},
			Count:     len(refs),
			RowHeight: 1,
			Offset:    p.state.ScrollPos,
			Row: func(i int) ranch.Element {
				ref := refs[i]
				var row ranch.Element
				target := ref.anchor
				switch {
				case ref.lineIdx < 0:
					row = ranch.Spans{
						Lines: [][]ranch.Span{ref.spans},
						Style: ranch.TextStyle{Color: ranch.ColorHex(defaultFg)},
					}
				case ref.boxed:
					target = wrapped[ref.lineIdx].Src
					row = boxedDiffRow(wrapped[ref.lineIdx], rowWidth, digits, cursor, picked, ref.border)
				default:
					target = wrapped[ref.lineIdx].Src
					row = diffRow(wrapped[ref.lineIdx], rowWidth, digits, cursor, picked)
				}
				if p.clickMode.Load() && target >= 0 {
					row = ranch.PointerRegion{Child: row, OnClick: func() { p.ClickLine(target) }}
				}
				return row
			},
		}
	}
	box := ranch.Box{
		Style: ranch.BoxStyle{
			Width:  previewWidth,
			Height: bodyHeight(height),
			Border: ranch.BorderOutline{
				Variant: ranch.BorderVariantRounded,
			},
			Color: panelBorder(focused),
		},
		Children: []ranch.Element{child},
	}
	return titledBox(label, panelBorder(focused), box)
}
