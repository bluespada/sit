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

func (f *Footer) Render() ranch.Element {
	editing := f.state.Editing.Use()
	draft := f.state.Draft.Use()
	notice := f.state.Notice.Use()
	hints := f.state.Hints.Use()
	leader := f.state.Leader.Use()
	leaderHints := f.state.LeaderHints.Use()
	mode := f.state.Mode.Use()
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
		inner = statusRow(label, content, width, f.onToggleHelp)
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

const footerPaddingX = 2

func statusRow(label string, content ranch.Element, width int, onToggleHelp func()) ranch.Element {
	rightText := "? shortcuts"
	innerWidth := max(width-2, 1)
	modeWidth := ranch.StringWidth(label) + footerPaddingX*2
	avail := max(innerWidth-modeWidth-1-len(rightText), 1)
	return ranch.Box{
		Style: ranch.BoxStyle{
			Flex:  ranch.StyleFlexRow,
			Width: innerWidth,
		},
		Children: []ranch.Element{
			ranch.Box{
				Style: ranch.BoxStyle{
					Padding:    ranch.Padding{Left: footerPaddingX, Right: footerPaddingX},
					Background: ranch.ColorHex(chipBackground),
				},
				Children: []ranch.Element{
					ranch.Text{
						Style: ranch.TextStyle{Bold: true, Color: ranch.ColorHex(modeColor), Background: ranch.ColorHex(chipBackground)},
						Child: label,
					},
				},
			},
			ranch.Text{
				Style: ranch.TextStyle{Color: ranch.ColorHex(chipBackground)},
				Child: "\ue0b0",
			},
			ranch.Box{
				Style:    ranch.BoxStyle{Width: avail},
				Children: []ranch.Element{content},
			},
			ranch.Text{
				Style:   ranch.TextStyle{Color: ranch.ColorHex(hintColor)},
				Child:   rightText,
				OnClick: onToggleHelp,
			},
		},
	}
}
