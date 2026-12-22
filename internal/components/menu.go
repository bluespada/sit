package components

import (
	"github.com/bluespada/ranch"
)

type Menu struct {
	Title   *ranch.Store[string]
	Options *ranch.Store[[]string]
	Cursor  *ranch.Store[int]
}

func NewMenu() *Menu {
	return &Menu{
		Title:   ranch.NewStore(""),
		Options: ranch.NewStore([]string{}),
		Cursor:  ranch.NewStore(0),
	}
}

func (m *Menu) Set(title string, options []string) {
	m.Title.Set(title)
	m.Options.Set(options)
	m.Cursor.Set(0)
}

func (m *Menu) Move(delta int) {
	options := m.Options.Get()
	m.Cursor.Set(clamp(m.Cursor.Get()+delta, 0, max(len(options)-1, 0)))
}

func (m *Menu) Selected() int { return m.Cursor.Get() }

func (m *Menu) OnKey(key ranch.Key) bool {
	if isModalEscape(key) {
		ranch.Pop(nil)
		return true
	}
	if key.Mods != 0 {
		return false
	}
	switch key.Code {
	case ranch.KeyDown, 'j':
		m.Move(1)
	case ranch.KeyUp, 'k':
		m.Move(-1)
	case ranch.KeyEnter:
		ranch.Pop(m.Selected())
	case 'q':
		ranch.Pop(nil)
	}
	return true
}

func (m *Menu) Render() ranch.Element {
	title := m.Title.Use()
	options := m.Options.Use()
	cursor := m.Cursor.Use()
	rows := make([]ranch.Element, 0, len(options)+1)
	for i, option := range options {
		rows = append(rows, listRow(i, cursor, true, option, false, func(index int) { m.Cursor.Set(index) }))
	}
	rows = append(rows, ranch.Text{
		Style: ranch.TextStyle{Dim: true, Color: ranch.ColorBrightBlack, Wrap: ranch.WrapStyle{Overflow: ranch.TextOverflowClip}},
		Child: "j/k move · enter select · esc cancel",
	})
	width := 48
	for _, option := range options {
		if w := len(option) + 8; w > width {
			width = w
		}
	}
	return ranch.Box{
		Style: ranch.BoxStyle{
			Flex:       ranch.StyleFlexCol,
			Width:      modalWidth(width),
			Padding:    ranch.Padding{Top: 1, Right: 2, Bottom: 1, Left: 2},
			Border:     ranch.BorderOutline{BorderLabel: title, Variant: ranch.BorderVariantRounded},
			Color:      borderActiveColor,
			Background: ranch.ColorHex(helpBackground),
		},
		Children: rows,
	}
}
