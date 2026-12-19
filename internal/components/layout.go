package components

import (
	"math"
	"strings"

	"github.com/bluespada/ranch"
	"github.com/bluespada/sit/internal/state"
	"github.com/bluespada/sit/internal/util/git"
)

const (
	headerHeight    = 1
	footerHeight    = 1
	minPreviewWidth = 20
	minSidebarWidth = state.MinSidebarWidth
)

func bodyHeight(height int) int { return max(height-headerHeight-footerHeight, 3) }

func panelHeight(height int) int { return max((bodyHeight(height)-2)/3, 3) }

func panelInner(height int) int { return max(panelHeight(height)-2, 1) }

func clamp(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func scrollToFraction(fraction float64, maxOffset int) int {
	return clamp(int(math.Round(fraction*float64(maxOffset))), 0, maxOffset)
}

func sectionHeader(section int) ranch.Element {
	title := "Changes"
	switch section {
	case sectionStaged:
		title = "Staged"
	case sectionUnstaged:
		title = "Unstaged"
	case sectionUntracked:
		title = "Untracked"
	}
	return ranch.Text{
		Style:    ranch.TextStyle{Bold: true, Color: ranch.ColorBrightBlack},
		Child:    "── " + title + " ",
		Overflow: ranch.TextOverflowClip,
	}
}

const (
	sectionStaged = iota
	sectionUnstaged
	sectionUntracked
)

func sectionOf(c git.Change) int {
	switch {
	case c.Staged:
		return sectionStaged
	case c.Code == '?':
		return sectionUntracked
	default:
		return sectionUnstaged
	}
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
	style := ranch.TextStyle{}
	if current {
		label += " *"
		style.Color = ranch.ColorGreen
	}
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
