package components

import (
	"strings"

	"github.com/bluespada/ranch"
)

type CommentEditor struct {
	Title string
	Body  *ranch.Store[string]
	Error *ranch.Store[string]
}

func NewCommentEditor(title string) *CommentEditor {
	return &CommentEditor{
		Title: title,
		Body:  ranch.NewStore(""),
		Error: ranch.NewStore(""),
	}
}

func (c *CommentEditor) submit() {
	body := strings.TrimSpace(c.Body.Get())
	if body == "" {
		c.Error.Set("comment body is required")
		return
	}
	ranch.Pop(body)
}

func (c *CommentEditor) OnKey(key ranch.Key) bool {
	if isModalEscape(key) {
		ranch.Pop(nil)
		return true
	}
	if key.Mods == ranch.ModCtrl && (key.Code == ranch.KeyEnter || key.Code == 's') {
		c.submit()
		return true
	}
	if key.Mods == 0 && key.Code == ranch.KeyTab {
		c.submit()
		return true
	}
	return true
}

func (c *CommentEditor) Render() ranch.Element {
	body := c.Body.Use()
	errText := c.Error.Use()
	children := []ranch.Element{
		ranch.Box{
			Style: ranch.BoxStyle{
				Width:   max(modalWidth(64)-6, 10),
				Border:  ranch.BorderOutline{BorderLabel: "Comment", Variant: ranch.BorderVariantRounded},
				Color:   borderActiveColor,
				Padding: ranch.Padding{Left: 1, Right: 1},
			},
			Children: []ranch.Element{
				ranch.Input{
					Style: ranch.InputStyle{
						Color:       ranch.ColorWhite,
						Placeholder: ranch.ColorBrightBlack,
						Cursor:      ranch.ColorBrightCyan,
						InputType:   ranch.InputTypeMultiLine,
						MaxLine:     6,
					},
					Value:       body,
					Placeholder: "comment body (enter newline)",
					Focused:     true,
					OnChange: func(next string) {
						c.Body.Set(next)
						if c.Error.Get() != "" {
							c.Error.Set("")
						}
					},
				},
			},
		},
		ranch.Text{
			Style: clipped(ranch.TextStyle{Dim: true, Color: ranch.ColorBrightBlack}),
			Child: "enter newline · tab or ctrl+enter save · esc cancel",
		},
	}
	if errText != "" {
		children = append(children, ranch.Text{
			Style: clipped(ranch.TextStyle{Bold: true, Color: ranch.ColorRed}),
			Child: "✗ " + errText,
		})
	}
	return ranch.Box{
		Style: ranch.BoxStyle{
			Flex:       ranch.StyleFlexCol,
			Width:      modalWidth(64),
			Padding:    ranch.Padding{Top: 1, Right: 2, Bottom: 1, Left: 2},
			Border:     ranch.BorderOutline{BorderLabel: c.Title, Variant: ranch.BorderVariantRounded},
			Color:      borderActiveColor,
			Background: ranch.ColorHex(helpBackground),
		},
		Children: children,
	}
}
