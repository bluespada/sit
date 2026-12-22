package components

import (
	"strings"
	"time"

	"github.com/bluespada/ranch"
	ranchstyle "github.com/bluespada/ranch/pkg/style"
	"github.com/bluespada/sit/internal/state"
)

const (
	headerHeight    = 2
	footerHeight    = 1
	minPreviewWidth = 20
	scrollBarIdle   = 800 * time.Millisecond
)

func bodyHeight(height int) int { return max(height-headerHeight-footerHeight, 3) }

func BodyHeight(height int) int { return bodyHeight(height) }

func panelHeight(height int) int { return max((bodyHeight(height)-2)/3, 3) }

func SidebarHeights(bodyHeight, fileRows, branchRows, commitRows int) (files, branches, commits int) {
	share := panelHeight(bodyHeight + 2)
	branches = clamp(branchRows+2, 3, share)
	commits = clamp(commitRows+2, 3, share)
	files = max(bodyHeight-branches-commits, 3)
	return files, branches, commits
}

func clamp(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func panelBorder(focused bool) ranch.Color {
	if focused {
		return borderActiveColor
	}
	return borderColor
}

type pillTitle struct {
	label string
	color ranch.Color
	box   ranch.Box
}

func titledBox(label string, color ranch.Color, box ranch.Box) ranch.Element {
	if label == "" {
		return box
	}
	if outline, ok := box.Style.Border.(ranch.BorderOutline); ok {
		outline.BorderLabel = ""
		outline.BorderLabelGap = 0
		outline.Position = 0
		box.Style.Border = outline
	}
	return pillTitle{label: label, color: color, box: box}
}

func (t pillTitle) Measure(c ranch.Constraints) ranch.Size {
	return t.box.Measure(c)
}

func (t pillTitle) Paint(p *ranch.Painter) {
	size := p.Size()
	p.Child(t.box, ranch.Rect{Width: size.Width, Height: size.Height})
	text := " " + t.label + " "
	width := ranch.StringWidth(text)
	if size.Width < width+4 {
		return
	}
	p.Set(2, 0, '◖', ranchstyle.Style{Fg: t.color})
	p.Fill(ranch.Rect{X: 3, Y: 0, Width: width, Height: 1}, ' ', ranchstyle.Style{Bg: t.color})
	p.Text(3, 0, text, ranchstyle.Style{Fg: ranch.ColorHex(footerBackground), Bg: t.color, Attrs: ranchstyle.Bold})
	p.Set(3+width, 0, '◗', ranchstyle.Style{Fg: t.color})
}

func thinScrollBar() ranch.ScrollBarCustom {
	return ranch.ScrollBarCustom{
		Width: 1,
		Paint: func(p *ranch.Painter, rect ranch.Rect, metrics ranch.ScrollBarMetrics) {
			if metrics.MaxOffset <= 0 || rect.Height <= 0 {
				return
			}
			thumb := max(int(float64(rect.Height)*float64(rect.Height)/float64(max(metrics.ContentHeight, 1))+0.5), 1)
			thumb = min(thumb, rect.Height)
			travel := rect.Height - thumb
			start := 0
			if travel > 0 {
				start = int(float64(metrics.Offset)/float64(metrics.MaxOffset)*float64(travel) + 0.5)
			}
			style := ranchstyle.Style{Fg: ranch.ColorHex(hintColor)}
			for y := 0; y < thumb; y++ {
				p.Set(rect.X, start+y, '│', style)
			}
		},
	}
}

func compactWidth(width int) bool { return width < 80 }

func IsCompactWidth(width int) bool { return compactWidth(width) }

func SidebarMaxWidth(width int) int {
	if compactWidth(width) {
		return 0
	}
	limit := 30
	switch {
	case width >= 160:
		limit = 48
	case width >= 120:
		limit = 40
	}
	return min(max(width-minPreviewWidth, 10), limit)
}

func SidebarWidth(width, preferred int) int {
	if compactWidth(width) {
		return 0
	}
	sidebar := clamp(preferred, state.MinSidebarWidth, state.MaxSidebarWidth)
	if limit := SidebarMaxWidth(width); sidebar > limit {
		sidebar = limit
	}
	return sidebar
}

func clipped(style ranch.TextStyle) ranch.TextStyle {
	style.Wrap.Overflow = ranch.TextOverflowClip
	return style
}

func isModalEscape(key ranch.Key) bool {
	return key.Code == ranch.KeyEsc && (key.Mods == 0 || key.Mods == ranch.ModAlt)
}

func oneLine(style ranch.TextStyle) ranch.TextStyle {
	style.Wrap = ranch.WrapStyle{Overflow: ranch.TextOverflowClip, MaxLine: 1}
	return style
}

func codeText(code byte) string {
	if code == '?' {
		return "??"
	}
	return string(code)
}

func indent(depth int) string { return strings.Repeat("  ", depth) }

func listRow(index, cursor int, focused bool, text string, current bool, onSelect func(int)) ranch.Element {
	marker := "  "
	selected := focused && cursor == index
	if selected {
		marker = "▸ "
	}
	label := marker + text
	style := ranch.TextStyle{Color: ranch.ColorHex(defaultFg)}
	boxStyle := ranch.BoxStyle{Flex: ranch.StyleFlexRow}
	if selected {
		boxStyle.Background = ranch.ColorHex(selectedBackground)
		style.Bold = true
	}
	i := index
	children := []ranch.Element{
		ranch.Text{
			Style: clipped(style),
			Child: label,
		},
	}
	if current {
		children = append(children, ranch.Text{
			Style: ranch.TextStyle{Bold: true, Color: ranch.ColorGreen},
			Child: " *",
		})
	}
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

func paintRowFill(p *ranch.Painter, rect ranch.Rect) {
	p.Fill(rect, ' ', ranchstyle.Style{})
}
