package components

import (
	"fmt"

	"github.com/bluespada/ranch"
	"github.com/bluespada/sit/internal/state"
)

type SettingsState struct {
	Schemes *ranch.Store[[]string]
	Current *ranch.Store[string]
	Cursor  *ranch.Store[int]
	Summary *ranch.Store[[]string]
}

type Settings struct {
	state  SettingsState
	layout *state.Layout
}

func NewSettings(layout *state.Layout) *Settings {
	return &Settings{
		layout: layout,
		state: SettingsState{
			Schemes: ranch.NewStore([]string(nil)),
			Current: ranch.NewStore(""),
			Cursor:  ranch.NewStore(0),
			Summary: ranch.NewStore([]string(nil)),
		},
	}
}

func (s *Settings) SetData(schemes []string, current string, summary []string) {
	s.state.Schemes.Set(schemes)
	s.state.Current.Set(current)
	s.state.Summary.Set(summary)
}

func (s *Settings) SetCursor(cursor int) {
	s.state.Cursor.Set(cursor)
}

func (s *Settings) Move(delta int) {
	schemes := s.state.Schemes.Get()
	if len(schemes) == 0 {
		return
	}
	next := s.state.Cursor.Get() + delta
	if next < 0 {
		next = 0
	}
	if next >= len(schemes) {
		next = len(schemes) - 1
	}
	s.state.Cursor.Set(next)
}

func (s *Settings) Selected() (string, bool) {
	schemes := s.state.Schemes.Get()
	cursor := s.state.Cursor.Get()
	if cursor < 0 || cursor >= len(schemes) {
		return "", false
	}
	return schemes[cursor], true
}

func (s *Settings) Render() ranch.Element {
	width := s.layout.Width.Use()
	height := s.layout.Height.Use()
	schemes := s.state.Schemes.Use()
	current := s.state.Current.Use()
	cursor := s.state.Cursor.Use()
	summary := s.state.Summary.Use()
	rows := make([]ranch.Element, 0, len(schemes)+len(summary)+8)
	rows = append(rows,
		ranch.Text{Style: clipped(ranch.TextStyle{Bold: true, Color: borderActiveColor}), Child: "Appearance"},
		ranch.Text{Style: clipped(ranch.TextStyle{Dim: true, Color: ranch.ColorHex(headerDim)}), Child: "colorscheme"},
	)
	for i, scheme := range schemes {
		label := "  " + scheme
		style := ranch.TextStyle{Color: ranch.ColorHex(defaultFg)}
		boxStyle := ranch.BoxStyle{Flex: ranch.StyleFlexRow}
		if i == cursor {
			label = "▸ " + scheme
			style.Bold = true
			boxStyle.Background = ranch.ColorHex(selectedBackground)
		}
		if scheme == current {
			label += "  ●"
		}
		rows = append(rows, ranch.Box{
			Style:    boxStyle,
			Children: []ranch.Element{ranch.Text{Style: clipped(style), Child: label}},
		})
	}
	rows = append(rows, ranch.Text{})
	rows = append(rows, ranch.Text{Style: clipped(ranch.TextStyle{Bold: true, Color: borderActiveColor}), Child: "Config"})
	for _, line := range summary {
		rows = append(rows, ranch.Text{Style: clipped(ranch.TextStyle{Color: ranch.ColorHex(headerDim)}), Child: "  " + line})
	}
	rows = append(rows, ranch.Text{})
	rows = append(rows, ranch.Text{
		Style: clipped(ranch.TextStyle{Dim: true, Color: ranch.ColorHex(headerDim)}),
		Child: fmt.Sprintf("j/k move · enter apply · esc close · %d schemes", len(schemes)),
	})
	return ranch.Box{
		Style: ranch.BoxStyle{
			Flex:       ranch.StyleFlexCol,
			Width:      width,
			Height:     height,
			Padding:    ranch.Padding{Top: 1, Left: 2, Right: 2},
			Border:     ranch.BorderOutline{Variant: ranch.BorderVariantRounded},
			Color:      borderActiveColor,
			Background: ranch.ColorHex(helpBackground),
		},
		Children: []ranch.Element{
			ranch.ScrollView{
				Style: ranch.ScrollStyle{
					Height:          max(height-5, 1),
					ScrollBarCustom: thinScrollBar(),
					HideAfter:       scrollBarIdle,
				},
				Child: ranch.Box{
					Style:    ranch.BoxStyle{Flex: ranch.StyleFlexCol},
					Children: rows,
				},
			},
		},
	}
}
