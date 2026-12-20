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
		parts = append(parts, fmt.Sprintf("%d staged", info.Staged))
	}
	if info.Unstaged > 0 {
		parts = append(parts, fmt.Sprintf("%d unstaged", info.Unstaged))
	}
	if info.Untracked > 0 {
		parts = append(parts, fmt.Sprintf("%d untracked", info.Untracked))
	}
	return strings.Join(parts, " · ")
}

func headerView(info HeaderInfo, width int) ranch.Element {
	name := info.RepoName
	if name == "" {
		name = "sit"
	}
	branch := branchLabel(info)
	children := []ranch.Element{
		ranch.Text{
			Style: clipped(ranch.TextStyle{Bold: true, Color: ranch.ColorHex("#7AA2F7")}),
			Child: "sit",
		},
	}
	if width >= 80 && name != "" && name != "sit" {
		children = append(children, ranch.Text{
			Style: clipped(ranch.TextStyle{Color: ranch.ColorHex(headerDim)}),
			Child: name,
		})
	}
	children = append(children, ranch.Text{
		Style: clipped(ranch.TextStyle{Bold: true, Color: ranch.ColorCyan, Background: ranch.ColorHex(branchPillBg)}),
		Child: " " + branch + " ",
	})
	if info.Head != "" && !info.Unborn && width >= 70 {
		children = append(children, ranch.Text{
			Style: clipped(ranch.TextStyle{Color: ranch.ColorHex(headerDim)}),
			Child: info.Head,
		})
	}
	children = append(children, ranch.Text{
		Style: clipped(ranch.TextStyle{Color: syncColor(info)}),
		Child: syncLabel(info),
	})
	if counts := changeCounts(info); counts != "" && width >= 110 {
		children = append(children, ranch.Text{
			Style: clipped(ranch.TextStyle{Color: ranch.ColorHex(headerDim)}),
			Child: counts,
		})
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
		Children: children,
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
		return "✓ synced with " + info.Upstream
	}
	var parts []string
	if info.Ahead > 0 {
		parts = append(parts, fmt.Sprintf("↑%d to push", info.Ahead))
	}
	if info.Behind > 0 {
		parts = append(parts, fmt.Sprintf("↓%d to pull", info.Behind))
	}
	return strings.Join(parts, " ")
}

func syncColor(info HeaderInfo) ranch.Color {
	if info.Ahead == 0 && info.Behind == 0 && info.Upstream != "" {
		return ranch.ColorGreen
	}
	return ranch.ColorYellow
}
