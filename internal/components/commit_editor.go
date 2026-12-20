package components

import (
	"strings"

	"github.com/bluespada/ranch"
)

type CommitDraft struct {
	Title       string
	Description string
}

type CommitEditor struct {
	Branch      string
	Title       *ranch.Store[string]
	Description *ranch.Store[string]
	Focus       *ranch.Store[int]
	Error       *ranch.Store[string]
}

func NewCommitEditor(branch string) *CommitEditor {
	return &CommitEditor{
		Branch:      branch,
		Title:       ranch.NewStore(""),
		Description: ranch.NewStore(""),
		Focus:       ranch.NewStore(0),
		Error:       ranch.NewStore(""),
	}
}

func (c *CommitEditor) submit() {
	title := strings.TrimSpace(c.Title.Get())
	if title == "" {
		c.Error.Set("title is required")
		return
	}
	ranch.Pop(CommitDraft{Title: title, Description: strings.TrimSpace(c.Description.Get())})
}

func (c *CommitEditor) OnKey(key ranch.Key) bool {
	if isModalEscape(key) {
		ranch.Pop(nil)
		return true
	}
	if key.Mods == ranch.ModCtrl && (key.Code == ranch.KeyEnter || key.Code == 's') {
		c.submit()
		return true
	}
	if key.Code == ranch.KeyTab || (key.Mods == ranch.ModShift && key.Code == ranch.KeyTab) {
		c.Focus.Set(1 - c.Focus.Get())
		return true
	}
	if key.Mods == 0 && key.Code == ranch.KeyEnter && c.Focus.Get() == 0 {
		c.submit()
		return true
	}
	return true
}

func (c *CommitEditor) Render() ranch.Element {
	title := c.Title.Use()
	description := c.Description.Use()
	focus := c.Focus.Use()
	errText := c.Error.Use()
	fieldWidth := max(modalWidth(64)-6, 10)
	field := func(label string, focused bool, input ranch.Element) ranch.Element {
		color := ranch.ColorBrightBlack
		if focused {
			color = ranch.ColorCyan
		}
		return ranch.Box{
			Style: ranch.BoxStyle{
				Width:   fieldWidth,
				Border:  ranch.BorderOutline{BorderLabel: label, Variant: ranch.BorderVariantRounded},
				Color:   color,
				Padding: ranch.Padding{Left: 1, Right: 1},
			},
			Children: []ranch.Element{input},
		}
	}
	children := []ranch.Element{
		field("Summary", focus == 0, ranch.Input{
			Style: ranch.InputStyle{
				Color:       ranch.ColorWhite,
				Placeholder: ranch.ColorBrightBlack,
				Cursor:      ranch.ColorBrightCyan,
			},
			Value:       title,
			Placeholder: "commit title (required)",
			Focused:     focus == 0,
			OnChange: func(next string) {
				c.Title.Set(next)
				if c.Error.Get() != "" {
					c.Error.Set("")
				}
			},
		}),
		field("Description", focus == 1, ranch.Input{
			Style: ranch.InputStyle{
				Color:       ranch.ColorWhite,
				Placeholder: ranch.ColorBrightBlack,
				Cursor:      ranch.ColorBrightCyan,
				InputType:   ranch.InputTypeMultiLine,
				MaxLine:     5,
			},
			Value:       description,
			Placeholder: "optional description (enter newline)",
			Focused:     focus == 1,
			OnChange:    func(next string) { c.Description.Set(next) },
		}),
		ranch.Text{
			Style: clipped(ranch.TextStyle{Dim: true, Color: ranch.ColorBrightBlack}),
			Child: "tab switch · enter/ctrl+enter commit · esc cancel",
		},
	}
	if errText != "" {
		children = append(children, ranch.Text{
			Style: clipped(ranch.TextStyle{Bold: true, Color: ranch.ColorRed}),
			Child: "✗ " + errText,
		})
	}
	label := "Commit"
	if c.Branch != "" {
		label = "Commit · " + c.Branch
	}
	return ranch.Box{
		Style: ranch.BoxStyle{
			Flex:       ranch.StyleFlexCol,
			Width:      modalWidth(64),
			Padding:    ranch.Padding{Top: 1, Right: 2, Bottom: 1, Left: 2},
			Border:     ranch.BorderOutline{BorderLabel: label, Variant: ranch.BorderVariantRounded},
			Color:      ranch.ColorCyan,
			Background: ranch.ColorHex(helpBackground),
		},
		Children: children,
	}
}
