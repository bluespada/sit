package components

import (
	"strings"
	"time"

	"github.com/bluespada/ranch"
	ranchstyle "github.com/bluespada/ranch/pkg/style"
	"github.com/bluespada/sit/internal/state"
)

const (
	headerHeight    = 1
	footerHeight    = 1
	minPreviewWidth = 20
	scrollBarIdle   = 800 * time.Millisecond
)

func bodyHeight(height int) int { return max(height-headerHeight-footerHeight, 3) }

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
