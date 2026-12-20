package components

import (
	"strings"

	"github.com/bluespada/ranch"
)

type Prompt struct {
	Title string
	Value *ranch.Store[string]
}

func NewPrompt(title, initial string) *Prompt {
	return &Prompt{Title: title, Value: ranch.NewStore(initial)}
}

func (p *Prompt) Render() ranch.Element {
	value := p.Value.Use()
	return ranch.Box{
		Style: ranch.BoxStyle{
			Flex:       ranch.StyleFlexCol,
			Width:      56,
			Padding:    ranch.Padding{Top: 1, Right: 2, Bottom: 1, Left: 2},
			Border:     ranch.BorderOutline{BorderLabel: p.Title, Variant: ranch.BorderVariantRounded},
			Color:      ranch.ColorCyan,
			Background: ranch.ColorHex(helpBackground),
		},
		Children: []ranch.Element{
			ranch.Input{
				Style: ranch.InputStyle{
					Color:       ranch.ColorWhite,
					Placeholder: ranch.ColorBrightBlack,
					Cursor:      ranch.ColorBrightCyan,
				},
				Value:       value,
				Placeholder: "enter confirm · esc cancel",
				Focused:     true,
				OnChange:    func(next string) { p.Value.Set(next) },
			},
		},
	}
}

func (p *Prompt) OnKey(key ranch.Key) bool {
	if isModalEscape(key) {
		ranch.Pop(nil)
		return true
	}
	if key.Mods != 0 {
		return false
	}
	if key.Code == ranch.KeyEnter {
		ranch.Pop(strings.TrimSpace(p.Value.Get()))
	}
	return true
}

type Confirm struct {
	Title   string
	Message string
}

func NewConfirm(title, message string) *Confirm {
	return &Confirm{Title: title, Message: message}
}

func (c *Confirm) Render() ranch.Element {
	return ranch.Box{
		Style: ranch.BoxStyle{
			Flex:       ranch.StyleFlexCol,
			Width:      56,
			Padding:    ranch.Padding{Top: 1, Right: 2, Bottom: 1, Left: 2},
			Border:     ranch.BorderOutline{BorderLabel: c.Title, Variant: ranch.BorderVariantRounded},
			Color:      ranch.ColorCyan,
			Background: ranch.ColorHex(helpBackground),
		},
		Children: []ranch.Element{
			ranch.Text{Style: clipped(ranch.TextStyle{}), Child: c.Message},
			ranch.Text{
				Style: ranch.TextStyle{Dim: true, Color: ranch.ColorBrightBlack},
				Child: "y/enter confirm · n/esc cancel",
			},
		},
	}
}

func (c *Confirm) OnKey(key ranch.Key) bool {
	if isModalEscape(key) {
		ranch.Pop(false)
		return true
	}
	if key.Mods != 0 {
		return false
	}
	switch key.Code {
	case 'y', 'Y', ranch.KeyEnter:
		ranch.Pop(true)
	case 'n', 'N':
		ranch.Pop(false)
	}
	return true
}
