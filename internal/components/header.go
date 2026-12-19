package components

import (
	"fmt"
	"strings"

	"github.com/bluespada/ranch"
	"github.com/bluespada/sit/internal/state"
)

const headerBackground = "#1F2233"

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
	Info state.Signal[HeaderInfo]
}

type Header struct {
	state  HeaderState
	layout *state.Layout
	scope  *ranch.Scope
}

func NewHeader(layout *state.Layout) *Header {
	h := &Header{layout: layout}
	h.state.Info.Init(HeaderInfo{RepoName: "sit"})
	h.scope = ranch.NewScope(h.Render)
	return h
}

func (h *Header) Bind(set *ranch.StateSet) { set.Use(h.state.Info.Field()) }

func (h *Header) Scope() ranch.Element { return h.scope }

func (h *Header) Set(info HeaderInfo) {
	if h.state.Info.Get() == info {
		return
	}
	h.state.Info.Set(info)
}

func (h *Header) Info() HeaderInfo { return h.state.Info.Get() }

func (h *Header) Render() ranch.Element {
	info := ranch.UseField(h.state.Info.Field())
	width := ranch.UseField(h.layout.Width.Field())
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
			Padding:    ranch.StylePadding{Left: 1, Right: 1},
			Background: ranch.ColorHex(headerBackground),
		},
		Children: []ranch.Element{
			ranch.Text{
				Style:    ranch.TextStyle{Bold: true, Color: ranch.ColorHex("#7AA2F7")},
				Child:    name,
				Overflow: ranch.TextOverflowClip,
			},
			ranch.Text{
				Style:    ranch.TextStyle{Color: ranch.ColorCyan},
				Child:    branch,
				Overflow: ranch.TextOverflowClip,
			},
			ranch.Text{
				Style:    ranch.TextStyle{Color: syncColor(info)},
				Child:    syncLabel(info),
				Overflow: ranch.TextOverflowClip,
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
