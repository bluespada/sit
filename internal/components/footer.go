package components

import (
	"strings"
	"sync"
	"time"

	"github.com/bluespada/ranch"
	"github.com/bluespada/sit/internal/state"
)

var (
	footerBackground = "#1e1e2e"
	hintColor        = "#a6adc8"
	chipBackground   = "#3b4252"
	modeColor        = "#f38ba8"
	noticeTimeout    = 1500 * time.Millisecond
)

type Notice struct {
	Text  string
	Error bool
}

type FooterState struct {
	Editing     *ranch.Store[bool]
	Draft       *ranch.Store[string]
	Notice      *ranch.Store[Notice]
	Hints       *ranch.Store[[]string]
	Leader      *ranch.Store[string]
	LeaderHints *ranch.Store[string]
	Mode        *ranch.Store[string]
	Info        *ranch.Store[HeaderInfo]
}

type Footer struct {
	state         FooterState
	layout        *state.Layout
	onDraftChange func(string)
	onToggleHelp  func()
	noticeMu      sync.Mutex
	noticeSeq     uint64
	noticeStop    chan struct{}
}

func (f *Footer) OnUnmount() {
	f.noticeMu.Lock()
	defer f.noticeMu.Unlock()
	if f.noticeStop != nil {
		close(f.noticeStop)
		f.noticeStop = nil
	}
	f.noticeSeq++
}

func NewFooter(layout *state.Layout, onDraftChange func(string), onToggleHelp func()) *Footer {
	return &Footer{
		layout:        layout,
		onDraftChange: onDraftChange,
		onToggleHelp:  onToggleHelp,
		state: FooterState{
			Editing:     ranch.NewStore(false),
			Draft:       ranch.NewStore(""),
			Notice:      ranch.NewStore(Notice{}),
			Hints:       ranch.NewStore([]string{}),
			Leader:      ranch.NewStore(""),
			LeaderHints: ranch.NewStore(""),
			Mode:        ranch.NewStore(""),
			Info:        ranch.NewStore(HeaderInfo{}),
		},
	}
}

func (f *Footer) Editing() bool { return f.state.Editing.Get() }

func (f *Footer) Draft() string { return f.state.Draft.Get() }

func (f *Footer) SetEditing(editing bool) {
	f.state.Editing.Set(editing)
	if editing {
		f.state.Draft.Set("")
	}
}

func (f *Footer) SetDraft(draft string) { f.state.Draft.Set(draft) }

func (f *Footer) SetNotice(text string, isError bool) {
	f.noticeMu.Lock()
	f.noticeSeq++
	seq := f.noticeSeq
	if f.noticeStop == nil {
		f.noticeStop = make(chan struct{})
	}
	stop := f.noticeStop
	timeout := noticeTimeout
	f.state.Notice.Set(Notice{Text: text, Error: isError})
	f.noticeMu.Unlock()
	if text == "" {
		return
	}
	ranch.Go(func() {
		timer := time.NewTimer(timeout)
		defer timer.Stop()
		select {
		case <-timer.C:
			f.noticeMu.Lock()
			if f.noticeSeq == seq {
				f.state.Notice.Set(Notice{})
			}
			f.noticeMu.Unlock()
		case <-stop:
		}
	})
}

func (f *Footer) Notice() Notice { return f.state.Notice.Get() }

func (f *Footer) ClearNotice() {
	f.noticeMu.Lock()
	f.noticeSeq++
	f.noticeMu.Unlock()
	f.state.Notice.Set(Notice{})
}

func (f *Footer) SetHints(hints []string) { f.state.Hints.Set(hints) }

func (f *Footer) HintsList() []string { return f.state.Hints.Get() }

func (f *Footer) SetLeader(name, hints string) {
	f.state.Leader.Set(name)
	f.state.LeaderHints.Set(hints)
}

func (f *Footer) SetMode(mode string) { f.state.Mode.Set(mode) }

func (f *Footer) SetInfo(info HeaderInfo) {
	if f.state.Info.Get() == info {
		return
	}
	f.state.Info.Set(info)
}

func (f *Footer) Render() ranch.Element {
	editing := f.state.Editing.Use()
	draft := f.state.Draft.Use()
	notice := f.state.Notice.Use()
	hints := f.state.Hints.Use()
	leader := f.state.Leader.Use()
	leaderHints := f.state.LeaderHints.Use()
	mode := f.state.Mode.Use()
	info := f.state.Info.Use()
	focus := f.layout.Focus.Use()
	width := f.layout.Width.Use()
	var inner ranch.Element
	if editing {
		inner = commitInput(draft, f.onDraftChange)
	} else {
		label := mode
		if label == "" {
			label = strings.ToUpper(focus.Title())
		}
		bodyText := " " + strings.Join(hints, " · ")
		var content ranch.Element
		switch {
		case leader != "":
			label = "LEADER " + leader
			bodyText = " " + leaderHints
			content = hintLine(hintSpans(strings.Split(leaderHints, " · ")))
		case notice.Text != "":
			color := ranch.ColorGreen
			bodyText = " ✓ " + notice.Text
			if notice.Error {
				color = ranch.ColorRed
				bodyText = " ✗ " + notice.Text
			}
			content = ranch.Text{Style: oneLine(ranch.TextStyle{Color: color}), Child: bodyText}
		default:
			content = hintLine(hintSpans(hints))
		}
		_ = bodyText
		inner = statusRow(label, content, width, info, f.onToggleHelp)
	}
	return ranch.Box{
		Style: ranch.BoxStyle{
			Flex:    ranch.StyleFlexCol,
			Width:   width,
			Height:  footerHeight,
			Padding: ranch.Padding{Left: 1, Right: 1},
		},
		Children: []ranch.Element{inner},
	}
}

func commitInput(draft string, onDraftChange func(string)) ranch.Element {
	return ranch.Box{
		Style: ranch.BoxStyle{
			Flex: ranch.StyleFlexRow,
			Gap:  1,
		},
		Children: []ranch.Element{
			ranch.Text{
				Style: ranch.TextStyle{Bold: true, Color: ranch.ColorYellow},
				Child: "commit:",
			},
			ranch.Input{
				Style: ranch.InputStyle{
					Color:       ranch.ColorWhite,
					Placeholder: ranch.ColorBrightBlack,
					Cursor:      ranch.ColorBrightCyan,
				},
				Value:       draft,
				Placeholder: "message (enter commits, esc cancels)",
				Focused:     true,
				OnChange:    onDraftChange,
			},
		},
	}
}

const footerPaddingX = 2

func hintSpans(hints []string) []ranch.Span {
	spans := make([]ranch.Span, 0, len(hints)*3+1)
	spans = append(spans, ranch.Span{Text: " ", Style: ranch.TextStyle{Color: ranch.ColorHex(hintColor)}})
	for i, hint := range hints {
		if i > 0 {
			spans = append(spans, ranch.Span{Text: " · ", Style: ranch.TextStyle{Color: ranch.ColorHex(hintColor)}})
		}
		key, desc, ok := strings.Cut(hint, " ")
		spans = append(spans, ranch.Span{Text: key, Style: ranch.TextStyle{Bold: true, Color: ranch.ColorHex(hintColor)}})
		if ok {
			spans = append(spans, ranch.Span{Text: " " + desc, Style: ranch.TextStyle{Color: ranch.ColorHex(hintColor)}})
		}
	}
	return spans
}

func hintLine(spans []ranch.Span) ranch.Element {
	return ranch.Spans{
		Lines: [][]ranch.Span{spans},
		Style: ranch.TextStyle{Color: ranch.ColorHex(hintColor)},
	}
}

type statusPart struct {
	spans []ranch.Span
	width int
}

func textStatusPart(text string, style ranch.TextStyle) statusPart {
	return statusPart{
		spans: []ranch.Span{{Text: text, Style: style}},
		width: ranch.StringWidth(text),
	}
}

func branchStatusPart(info HeaderInfo) statusPart {
	pill := ranch.ColorHex(branchPillBg)
	label := truncateText(branchLabel(info), 6)
	return statusPart{
		spans: []ranch.Span{
			{Text: "◖", Style: ranch.TextStyle{Color: pill}},
			{Text: " " + label + " ", Style: ranch.TextStyle{Bold: true, Color: ranch.ColorCyan, Background: pill}},
			{Text: "◗", Style: ranch.TextStyle{Color: pill}},
		},
		width: ranch.StringWidth(label) + 4,
	}
}

func truncateText(text string, limit int) string {
	if limit <= 0 {
		return ""
	}
	if ranch.StringWidth(text) <= limit {
		return text
	}
	runes := []rune(text)
	for len(runes) > 0 && ranch.StringWidth(string(runes))+1 > limit {
		runes = runes[:len(runes)-1]
	}
	return string(runes) + "…"
}

func statusInfo(info HeaderInfo, budget int) (ranch.Element, int) {
	if budget <= 0 || info == (HeaderInfo{}) {
		return nil, 0
	}
	parts := make([]statusPart, 0, 4)
	parts = append(parts, branchStatusPart(info))
	if info.Head != "" && !info.Unborn {
		parts = append(parts, textStatusPart(truncateText(info.Head, 6), ranch.TextStyle{Color: ranch.ColorHex(headerDim)}))
	}
	parts = append(parts, textStatusPart(truncateText(syncLabel(info), 6), ranch.TextStyle{Color: syncColor(info)}))
	if counts := changeCounts(info); counts != "" {
		parts = append(parts, textStatusPart(counts, ranch.TextStyle{Color: ranch.ColorHex(headerDim)}))
	}
	chosen := make([]bool, len(parts))
	used := 0
	for _, index := range []int{0, 2, 1, 3} {
		if index >= len(parts) {
			continue
		}
		gap := 0
		if used > 0 {
			gap = 2
		}
		if used+gap+parts[index].width > budget {
			continue
		}
		chosen[index] = true
		used += gap + parts[index].width
	}
	if used == 0 {
		return nil, 0
	}
	spans := make([]ranch.Span, 0, len(parts)*3)
	for i, part := range parts {
		if !chosen[i] {
			continue
		}
		if len(spans) > 0 {
			spans = append(spans, ranch.Span{Text: "  "})
		}
		spans = append(spans, part.spans...)
	}
	return ranch.Spans{Lines: [][]ranch.Span{spans}}, used
}

func statusRow(label string, content ranch.Element, width int, info HeaderInfo, onToggleHelp func()) ranch.Element {
	rightText := "? shortcuts"
	innerWidth := max(width-2, 1)
	modeWidth := ranch.StringWidth(label) + footerPaddingX*2
	remaining := max(innerWidth-modeWidth-1-len(rightText)-2, 0)
	infoView, infoWidth := statusInfo(info, max(remaining-30, 0))
	avail := max(remaining-infoWidth, 1)
	children := []ranch.Element{
		ranch.Spans{
			Lines: [][]ranch.Span{{{
				Text:  "◖",
				Style: ranch.TextStyle{Color: ranch.ColorHex(chipBackground)},
			}, {
				Text:  " " + label + " ",
				Style: ranch.TextStyle{Bold: true, Color: ranch.ColorHex(modeColor), Background: ranch.ColorHex(chipBackground)},
			}, {
				Text:  "◗",
				Style: ranch.TextStyle{Color: ranch.ColorHex(chipBackground)},
			}}},
		},
		ranch.Box{
			Style:    ranch.BoxStyle{Width: avail},
			Children: []ranch.Element{content},
		},
	}
	rightChildren := make([]ranch.Element, 0, 2)
	if infoView != nil {
		rightChildren = append(rightChildren, infoView)
	}
	rightChildren = append(rightChildren, ranch.Text{
		Style:   ranch.TextStyle{Color: ranch.ColorHex(hintColor)},
		Child:   rightText,
		OnClick: onToggleHelp,
	})
	children = append(children, ranch.Box{
		Style:    ranch.BoxStyle{Flex: ranch.StyleFlexRow, Gap: 2},
		Children: rightChildren,
	})
	return ranch.Box{
		Style: ranch.BoxStyle{
			Flex:  ranch.StyleFlexRow,
			Width: innerWidth,
		},
		Children: children,
	}
}
