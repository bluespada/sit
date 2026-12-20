package components

import (
	"fmt"
	"strings"

	"github.com/bluespada/ranch"
	"github.com/bluespada/sit/internal/state"
)

var headerBackground = "#1F2233"

type HeaderInfo struct {
	RepoName string
	Branch   string
	Head     string
	Upstream string
	Ahead    int
	Behind   int
	Detached bool
	Unborn   bool
}

type HeaderState struct {
	Info *ranch.Store[HeaderInfo]
}

type Header struct {
	state  HeaderState
	layout *state.Layout
}

func NewHeader(layout *state.Layout) *Header {
	return &Header{
		layout: layout,
		state:  HeaderState{Info: ranch.NewStore(HeaderInfo{RepoName: "sit"})},
	}
}

func (h *Header) Set(info HeaderInfo) {
	if h.state.Info.Get() == info {
		return
	}
	h.state.Info.Set(info)
}

func (h *Header) Info() HeaderInfo { return h.state.Info.Get() }

func (h *Header) Render() ranch.Element {
	info := h.state.Info.Use()
	width := h.layout.Width.Use()
	return headerView(info, width)
}

func headerView(info HeaderInfo, width int) ranch.Element {
	name := info.RepoName
	if name == "" {
		name = "sit"
	}
	branch := info.Branch
	switch {
	case info.Detached:
		branch = "HEAD detached"
	case info.Unborn:
		branch = info.Branch + " (no commits)"
	}
	if info.Head != "" && !info.Unborn {
		branch += " @ " + info.Head
	}
	return ranch.Box{
		Style: ranch.BoxStyle{
			Flex:       ranch.StyleFlexRow,
			Gap:        2,
			Width:      width,
			Height:     1,
			Padding:    ranch.Padding{Left: 1, Right: 1},
			Background: ranch.ColorHex(headerBackground),
		},
		Children: []ranch.Element{
			ranch.Text{
				Style: clipped(ranch.TextStyle{Bold: true, Color: ranch.ColorHex("#7AA2F7")}),
				Child: name,
			},
			ranch.Text{
				Style: clipped(ranch.TextStyle{Color: ranch.ColorCyan}),
				Child: branch,
			},
			ranch.Text{
				Style: clipped(ranch.TextStyle{Color: syncColor(info)}),
				Child: syncLabel(info),
			},
		},
	}
}

func syncLabel(info HeaderInfo) string {
	switch {
	case info.Detached:
		return "detached · not tracking"
	case info.Unborn:
		return "no commits yet"
	case info.Upstream == "":
		return "no upstream"
	case info.Ahead == 0 && info.Behind == 0:
		return "synced with " + info.Upstream
	}
	var parts []string
	if info.Ahead > 0 {
		parts = append(parts, fmt.Sprintf("↑%d to push", info.Ahead))
	}
	if info.Behind > 0 {
		parts = append(parts, fmt.Sprintf("↓%d to pull", info.Behind))
	}
	return strings.Join(parts, "  ")
}

func syncColor(info HeaderInfo) ranch.Color {
	if info.Ahead == 0 && info.Behind == 0 && info.Upstream != "" {
		return ranch.ColorGreen
	}
	return ranch.ColorYellow
}
