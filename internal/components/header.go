package components

import (
	"fmt"
	"strings"

	"github.com/bluespada/ranch"
	"github.com/bluespada/sit/internal/state"
)

var (
	headerBackground = "#1F2233"
	branchPillBg     = "#313244"
)

type HeaderInfo struct {
	RepoName  string
	Branch    string
	Head      string
	Upstream  string
	Ahead     int
	Behind    int
	Detached  bool
	Unborn    bool
	Staged    int
	Unstaged  int
	Untracked int
}

type HeaderTab struct {
	Name   string
	Active bool
}

type HeaderState struct {
	Info *ranch.Store[HeaderInfo]
	Tabs *ranch.Store[[]HeaderTab]
}

type Header struct {
	state    HeaderState
	layout   *state.Layout
	onSelect func(int)
}

func NewHeader(layout *state.Layout) *Header {
	return &Header{
		layout: layout,
		state: HeaderState{
			Info: ranch.NewStore(HeaderInfo{RepoName: "sit"}),
			Tabs: ranch.NewStore([]HeaderTab(nil)),
		},
	}
}

func (h *Header) SetTabs(tabs []HeaderTab) {
	h.state.Tabs.Set(tabs)
}

func (h *Header) SetOnSelect(onSelect func(int)) {
	h.onSelect = onSelect
}

func (h *Header) Set(info HeaderInfo) {
	if h.state.Info.Get() == info {
		return
	}
	h.state.Info.Set(info)
}

func (h *Header) Info() HeaderInfo { return h.state.Info.Get() }

func (h *Header) Render() ranch.Element {
	width := h.layout.Width.Use()
	info := h.state.Info.Use()
	tabs := h.state.Tabs.Use()
	if len(tabs) == 0 {
		tabs = []HeaderTab{{Name: nameOr(info.RepoName), Active: true}}
	}
	strip := ranch.ColorHex(headerBackground)
	children := make([]ranch.Element, 0, len(tabs)*2+1)
	spacer := ranch.Box{Style: ranch.BoxStyle{Width: 1, Background: strip}}
	children = append(children, spacer)
	for i, tab := range tabs {
		if i > 0 {
			children = append(children, spacer)
		}
		var element ranch.Element = tabPill(tab)
		if h.onSelect != nil {
			index := i
			element = ranch.PointerRegion{Child: element, OnClick: func() { h.onSelect(index) }}
		}
		children = append(children, element)
	}
	return ranch.Box{
		Style: ranch.BoxStyle{
			Flex:       ranch.StyleFlexCol,
			Width:      width,
			Height:     headerHeight,
			Background: strip,
		},
		Children: []ranch.Element{
			ranch.Box{
				Style: ranch.BoxStyle{
					Flex:       ranch.StyleFlexRow,
					Width:      width,
					Height:     1,
					Background: strip,
				},
				Children: children,
			},
			ranch.Text{Style: ranch.TextStyle{Background: strip}, Child: ""},
		},
	}
}

func tabPill(tab HeaderTab) ranch.Element {
	strip := ranch.ColorHex(headerBackground)
	caps := borderColor
	body := ranch.TextStyle{Bold: true, Color: ranch.ColorHex(headerDim), Background: strip}
	if tab.Active {
		caps = borderActiveColor
		body = ranch.TextStyle{Bold: true, Color: ranch.ColorHex(footerBackground), Background: borderActiveColor}
	}
	return ranch.Spans{Lines: [][]ranch.Span{{
		{Text: "◖", Style: ranch.TextStyle{Color: caps, Background: strip}},
		{Text: " " + tab.Name + " ", Style: body},
		{Text: "◗", Style: ranch.TextStyle{Color: caps, Background: strip}},
	}}}
}

func nameOr(name string) string {
	if name == "" {
		return "sit"
	}
	return name
}

func branchLabel(info HeaderInfo) string {
	switch {
	case info.Detached:
		return "HEAD detached"
	case info.Unborn:
		return info.Branch + " (no commits)"
	default:
		return info.Branch
	}
}

func changeCounts(info HeaderInfo) string {
	parts := make([]string, 0, 3)
	if info.Staged > 0 {
		parts = append(parts, fmt.Sprintf("●%d", info.Staged))
	}
	if info.Unstaged > 0 {
		parts = append(parts, fmt.Sprintf("○%d", info.Unstaged))
	}
	if info.Untracked > 0 {
		parts = append(parts, fmt.Sprintf("?%d", info.Untracked))
	}
	return strings.Join(parts, " ")
}

func syncLabel(info HeaderInfo) string {
	switch {
	case info.Detached:
		return "⎇"
	case info.Unborn:
		return "∅"
	case info.Upstream == "":
		return "∅"
	case info.Ahead == 0 && info.Behind == 0:
		return "✓"
	}
	var parts []string
	if info.Ahead > 0 {
		parts = append(parts, fmt.Sprintf("↑%d", info.Ahead))
	}
	if info.Behind > 0 {
		parts = append(parts, fmt.Sprintf("↓%d", info.Behind))
	}
	return strings.Join(parts, " ")
}

func syncColor(info HeaderInfo) ranch.Color {
	if info.Ahead == 0 && info.Behind == 0 && info.Upstream != "" {
		return ranch.ColorGreen
	}
	return ranch.ColorYellow
}
