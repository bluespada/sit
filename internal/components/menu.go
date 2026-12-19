package components

import (
	"github.com/bluespada/ranch"
	"github.com/bluespada/sit/internal/state"
)

type Menu struct {
	Title   state.Signal[string]
	Options state.Signal[[]string]
	Cursor  state.Signal[int]
}

func NewMenu() *Menu {
	m := &Menu{}
	m.Title.Init("")
	m.Options.Init(nil)
	m.Cursor.Init(0)
	return m
}

func (m *Menu) Bind(set *ranch.StateSet) {
	set.Use(&m.Title)
	set.Use(&m.Options)
	set.Use(&m.Cursor)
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

func (m *Menu) Render() ranch.Element {
	title := ranch.UseField(m.Title.Field())
	options := ranch.UseField(m.Options.Field())
	cursor := ranch.UseField(m.Cursor.Field())
	rows := make([]ranch.Element, 0, len(options)+2)
	for i, option := range options {
		rows = append(rows, listRow(i, cursor, true, option, false, nil))
	}
	rows = append(rows, ranch.Text{
		Style:    ranch.TextStyle{Dim: true, Color: ranch.ColorBrightBlack},
		Child:    "j/k move · enter select · esc cancel",
		Overflow: ranch.TextOverflowClip,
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
			Width:      width,
			Padding:    ranch.StylePadding{Top: 1, Right: 2, Bottom: 1, Left: 2},
			Border:     ranch.BorderOutline{BorderLabel: title, Variant: ranch.BorderVariantRounded},
			Color:      ranch.ColorCyan,
			Background: ranch.ColorHex(helpBackground),
		},
		Children: rows,
	}
}
