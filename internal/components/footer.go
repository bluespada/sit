package components

import (
	"strings"

	"github.com/bluespada/ranch"
	"github.com/bluespada/sit/internal/state"
)

var (
	footerBackground = "#181B28"
	hintColor        = "#6B7280"
)

type Notice struct {
	Text  string
	Error bool
}

type FooterState struct {
	Editing *ranch.Store[bool]
	Draft   *ranch.Store[string]
	Notice  *ranch.Store[Notice]
}

type Footer struct {
	state         FooterState
	layout        *state.Layout
	onDraftChange func(string)
	onToggleHelp  func()
}

func NewFooter(layout *state.Layout, onDraftChange func(string), onToggleHelp func()) *Footer {
	return &Footer{
		layout:        layout,
		onDraftChange: onDraftChange,
		onToggleHelp:  onToggleHelp,
		state: FooterState{
			Editing: ranch.NewStore(false),
			Draft:   ranch.NewStore(""),
			Notice:  ranch.NewStore(Notice{}),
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
	f.state.Notice.Set(Notice{Text: text, Error: isError})
}

func (f *Footer) Notice() Notice { return f.state.Notice.Get() }

func (f *Footer) ClearNotice() { f.state.Notice.Set(Notice{}) }

func (f *Footer) Render() ranch.Element {
	editing := f.state.Editing.Use()
	draft := f.state.Draft.Use()
	notice := f.state.Notice.Use()
	focus := f.layout.Focus.Use()
	width := f.layout.Width.Use()
	var inner ranch.Element
	if editing {
		inner = commitInput(draft, f.onDraftChange)
	} else {
		inner = noticeRow(notice, width, focus, f.onToggleHelp)
	}
	return ranch.Box{
		Style: ranch.BoxStyle{
			Flex:       ranch.StyleFlexCol,
			Width:      width,
			Height:     footerHeight,
			Padding:    ranch.Padding{Left: 1, Right: 1},
			Background: ranch.ColorHex(footerBackground),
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

func paneHint(focus state.Focus) string {
	switch focus {
	case state.FocusBranches:
		return "j/k move · enter checkout · tab panel"
	case state.FocusCommits:
		return "j/k move · J/K scroll diff · tab panel"
	default:
		return "space stage · d discard · c commit · tab panel"
	}
}

func noticeRow(notice Notice, width int, focus state.Focus, onToggleHelp func()) ranch.Element {
	text := notice.Text
	leftStyle := ranch.TextStyle{Color: ranch.ColorGreen}
	if notice.Error {
		leftStyle.Color = ranch.ColorRed
	}
	if text == "" {
		text = paneHint(focus)
		leftStyle = ranch.TextStyle{Color: ranch.ColorHex(hintColor)}
	}
	rightText := "? shortcuts"
	spare := width - len(text) - len(rightText) - 2
	if spare < 1 {
		spare = 1
	}
	return ranch.Box{
		Style: ranch.BoxStyle{
			Flex:  ranch.StyleFlexRow,
			Width: width,
		},
		Children: []ranch.Element{
			ranch.Text{
				Style: oneLine(leftStyle),
				Child: text,
			},
			ranch.Text{Child: strings.Repeat(" ", spare)},
			ranch.Text{
				Style:   ranch.TextStyle{Color: ranch.ColorHex(hintColor)},
				Child:   rightText,
				OnClick: onToggleHelp,
			},
		},
	}
}
