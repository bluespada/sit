package components

import (
	"sync"

	"github.com/bluespada/ranch"
	"github.com/bluespada/sit/internal/state"
)

type PreviewState struct {
	Title     state.Signal[string]
	Lines     state.Signal[[]DiffLine]
	Image     state.Signal[string]
	ScrollPos state.Signal[int]
}

type Preview struct {
	state      PreviewState
	layout     *state.Layout
	scrollBar  *scrollBar
	onScroll   func(delta int)
	onScrollTo func(fraction float64)
	scope      *ranch.Scope

	mu           sync.Mutex
	cacheVersion uint64
	cacheWidth   int
	cache        []DiffLine
}

func NewPreview(layout *state.Layout, onScroll func(int), onScrollTo func(float64)) *Preview {
	p := &Preview{layout: layout, onScroll: onScroll, onScrollTo: onScrollTo, scrollBar: newScrollBar()}
	p.state.Title.Init("Preview")
	p.state.Lines.Init(nil)
	p.state.Image.Init("")
	p.state.ScrollPos.Init(0)
	p.scope = ranch.NewScope(p.Render)
	return p
}

func (p *Preview) Bind(set *ranch.StateSet) {
	set.Use(p.state.Title.Field())
	set.Use(p.state.Lines.Field())
	set.Use(p.state.Image.Field())
	set.Use(p.state.ScrollPos.Field())
	p.scrollBar.bind(set)
}

func (p *Preview) Scope() ranch.Element { return p.scope }

func (p *Preview) Title() string { return p.state.Title.Get() }

func (p *Preview) Offset() int { return p.state.ScrollPos.Get() }

func (p *Preview) Lines() []DiffLine { return p.state.Lines.Get() }

func (p *Preview) Image() string { return p.state.Image.Get() }

func (p *Preview) SetImage(title, data string) {
	if p.state.Title.Get() != title {
		p.state.Title.Set(title)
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
		return
	}
	if p.state.Image.Get() != "" {
		p.state.Image.Set("")
	}
	p.state.Title.Set(title)
	p.state.Lines.Set(lines)
	if reset {
		p.state.ScrollPos.Set(0)
		return
	}
	_, height := p.layout.Dimensions()
	maxOffset := max(len(WrapLines(lines, p.contentWidth()))-previewInner(height), 0)
	p.state.ScrollPos.Set(clamp(p.state.ScrollPos.Get(), 0, maxOffset))
}

func (p *Preview) Scroll(delta int) {
	p.state.ScrollPos.Set(clamp(p.state.ScrollPos.Get()+delta, 0, p.maxScroll()))
	p.scrollBar.touch()
}

func (p *Preview) ScrollTo(fraction float64) {
	p.state.ScrollPos.Set(scrollToFraction(fraction, p.maxScroll()))
	p.scrollBar.touch()
}

func (p *Preview) maxScroll() int {
	_, height := p.layout.Dimensions()
	lines := p.wrapped(p.state.Lines.Get())
	return max(len(lines)-previewInner(height), 0)
}

func (p *Preview) contentWidth() int {
	width, _ := p.layout.Dimensions()
	sidebarWidth := clamp(p.layout.SidebarWidth.Get(), minSidebarWidth, state.MaxSidebarWidth)
	if sidebarWidth > width-minPreviewWidth-1 {
		sidebarWidth = max(width-minPreviewWidth-1, 10)
	}
	previewWidth := max(width-sidebarWidth-1, 10)
	return max(previewWidth-2-1, 1)
}

func (p *Preview) wrapped(lines []DiffLine) []DiffLine {
	width := p.contentWidth()
	version := p.state.Lines.Field().Version()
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
	title := ranch.UseField(p.state.Title.Field())
	lines := ranch.UseField(p.state.Lines.Field())
	image := ranch.UseField(p.state.Image.Field())
	scroll := ranch.UseField(p.state.ScrollPos.Field())
	width := ranch.UseField(p.layout.Width.Field())
	height := ranch.UseField(p.layout.Height.Field())
	sidebarWidth := clamp(ranch.UseField(p.layout.SidebarWidth.Field()), minSidebarWidth, state.MaxSidebarWidth)
	if sidebarWidth > width-minPreviewWidth-1 {
		sidebarWidth = max(width-minPreviewWidth-1, 10)
	}
	previewWidth := max(width-sidebarWidth-1, 10)
	inner := previewInner(height)
	wrapped := p.wrapped(lines)
	offset := clamp(scroll, 0, max(len(wrapped)-inner, 0))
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
			Style:    ranch.TextStyle{Dim: true},
			Child:    "no preview",
			Overflow: ranch.TextOverflowClip,
		}
	} else {
		child = Highlighted{Lines: wrapped}
	}
	styles := ranch.ScrollStyle{
		Height:    inner,
		ScrollBar: ranch.ScrollBarThin,
	}
	hide := !ranch.UseField(p.scrollBar.visible.Field())
	return ranch.Box{
		Style: ranch.BoxStyle{
			Width:  previewWidth,
			Height: bodyHeight(height),
			Border: ranch.BorderOutline{
				BorderLabel: title,
				Variant:     ranch.BorderVariantRounded,
			},
			Color: ranch.ColorBrightBlack,
		},
		Children: []ranch.Element{
			ranch.ScrollView{
				Style:         styles,
				Offset:        offset,
				HideScrollBar: hide,
				OnScroll:      p.onScroll,
				OnScrollTo:    p.onScrollTo,
				Child:         child,
			},
		},
	}
}
