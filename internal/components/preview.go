package components

import (
	"fmt"
	"maps"
	"sync"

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
}

type Preview struct {
	state  PreviewState
	layout *state.Layout

	mu           sync.Mutex
	cacheVersion uint64
	cacheWidth   int
	cache        []DiffLine
	rangeAll     bool
}

func (p *Preview) SetRangeAll(enabled bool) { p.rangeAll = enabled }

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
		},
	}
}

func (p *Preview) Title() string { return p.state.Title.Get() }

func (p *Preview) Offset() int { return p.state.ScrollPos.Get() }

func (p *Preview) Lines() []DiffLine { return p.state.Lines.Get() }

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
	n := len(p.state.Lines.Get())
	p.state.Cursor.Set(clamp(max(p.state.Cursor.Get(), 0), 0, max(n-1, 0)))
}

func (p *Preview) ExitLineMode() {
	p.state.Cursor.Set(-1)
	p.ClearSelection()
}

func (p *Preview) MoveCursor(delta int) {
	n := len(p.state.Lines.Get())
	if n == 0 {
		return
	}
	cur := p.state.Cursor.Get()
	if cur < 0 {
		cur = 0
	} else {
		cur = clamp(cur+delta, 0, n-1)
	}
	p.state.Cursor.Set(cur)
	if anchor := p.state.Anchor.Get(); anchor >= 0 {
		p.applyRange(anchor, cur)
	}
	p.ensureVisible(cur)
}

func (p *Preview) JumpCursor(top bool) {
	n := len(p.state.Lines.Get())
	if n == 0 {
		return
	}
	cur := n - 1
	if top {
		cur = 0
	}
	p.state.Cursor.Set(cur)
	if anchor := p.state.Anchor.Get(); anchor >= 0 {
		p.applyRange(anchor, cur)
	}
	p.ensureVisible(cur)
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

func (p *Preview) ClearSelection() {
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

func (p *Preview) ensureVisible(cur int) {
	wrapped := p.wrapped(p.state.Lines.Get())
	row := -1
	for i, line := range wrapped {
		if line.Src == cur {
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
	maxOffset := max(len(WrapLines(lines, p.contentWidth(lines)))-previewInner(height), 0)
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
	lines := p.wrapped(p.state.Lines.Get())
	return max(len(lines)-previewInner(height), 0)
}

func (p *Preview) contentWidth(lines []DiffLine) int {
	width, _ := p.layout.Dimensions()
	sidebarWidth := SidebarWidth(width, p.layout.SidebarWidth.Get())
	if p.layout.Expanded.Get() {
		sidebarWidth = 0
	}
	previewWidth := max(width-sidebarWidth, 10)
	return max(previewWidth-2-1-gutterCols(gutterDigits(lines)), 1)
}

func (p *Preview) wrapped(lines []DiffLine) []DiffLine {
	width := p.contentWidth(lines)
	version := p.state.Lines.Version()
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.cache != nil && p.cacheVersion == version && p.cacheWidth == width {
		return p.cache
	}
	p.cache = WrapLines(lines, width)
	p.cacheVersion = version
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
	width := p.layout.Width.Use()
	height := p.layout.Height.Use()
	sidebarWidth := SidebarWidth(width, p.layout.SidebarWidth.Use())
	if p.layout.Expanded.Use() {
		sidebarWidth = 0
	}
	previewWidth := max(width-sidebarWidth, 10)
	inner := previewInner(height)
	wrapped := p.wrapped(lines)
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
		marks := p.state.Marks.Use()
		rowWidth := previewWidth - 2
		digits := gutterDigits(wrapped)
		child = ranch.ListView{
			Style: ranch.ScrollStyle{
				Height:    inner,
				ScrollBar: ranch.ScrollBarThin,
				HideAfter: scrollBarIdle,
			},
			Count:     len(wrapped),
			RowHeight: 1,
			Offset:    p.state.ScrollPos,
			Row: func(i int) ranch.Element {
				return diffRow(wrapped[i], rowWidth, digits, cursor, picked, marks)
			},
		}
	}
	return ranch.Box{
		Style: ranch.BoxStyle{
			Width:  previewWidth,
			Height: bodyHeight(height),
			Border: ranch.BorderOutline{
				BorderLabel: label,
				Variant:     ranch.BorderVariantRounded,
			},
			Color: ranch.ColorBrightBlack,
		},
		Children: []ranch.Element{child},
	}
}
