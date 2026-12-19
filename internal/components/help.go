package components

import (
	"github.com/bluespada/ranch"
)

const helpBackground = "#1F2233"

var shortcuts = [][2]string{
	{"j / k, ↑ / ↓", "move selection"},
	{"g / G", "first / last row"},
	{"tab / shift+tab", "next / previous panel"},
	{"1 / 2 / 3", "focus files / branches / commits"},
	{"space", "stage or unstage selected file"},
	{"enter", "checkout branch or commit message"},
	{"d", "discard options for selected file"},
	{"c", "commit staged changes"},
	{"esc", "cancel commit or quit"},
	{"r", "refresh repository"},
	{"J / K, pgdn / pgup", "scroll diff preview"},
	{"[ / ]", "resize sidebar"},
	{"q", "quit"},
}

func HelpModal() ranch.Element {
	rows := make([]ranch.Element, 0, len(shortcuts)+2)
	for _, sc := range shortcuts {
		rows = append(rows, ranch.Box{
			Style: ranch.BoxStyle{
				Flex: ranch.StyleFlexRow,
				Gap:  2,
			},
			Children: []ranch.Element{
				ranch.Text{
					Style:    ranch.TextStyle{Bold: true, Color: ranch.ColorYellow},
					Child:    sc[0],
					Overflow: ranch.TextOverflowClip,
				},
				ranch.Text{
					Style:    ranch.TextStyle{Color: ranch.ColorHex(defaultFg)},
					Child:    sc[1],
					Overflow: ranch.TextOverflowClip,
				},
			},
		})
	}
	rows = append(rows, ranch.Text{
		Style: ranch.TextStyle{Dim: true, Color: ranch.ColorBrightBlack},
		Child: "press ? or esc to close",
	})
	return ranch.Box{
		Style: ranch.BoxStyle{
			Flex:       ranch.StyleFlexCol,
			Width:      52,
			Padding:    ranch.StylePadding{Top: 1, Right: 2, Bottom: 1, Left: 2},
			Border:     ranch.BorderOutline{BorderLabel: "Keybindings", Variant: ranch.BorderVariantRounded},
			Color:      ranch.ColorCyan,
			Background: ranch.ColorHex(helpBackground),
		},
		Children: rows,
	}
}
