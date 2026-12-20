package components

import (
	"github.com/bluespada/ranch"
)

var helpBackground = "#1F2233"

var shortcuts = [][2]string{
	{"j / k, ↑ / ↓", "move selection"},
	{"g / G", "first / last row"},
	{"tab / shift+tab", "next / previous panel"},
	{"1 / 2 / 3", "focus files / branches / commits"},
	{"space", "stage or unstage selected or marked files"},
	{"x", "mark file for a batch action"},
	{"shift+↑ / shift+↓", "mark a range of files"},
	{"enter", "checkout branch or commit message"},
	{"d", "discard options for selected or marked files"},
	{"c", "commit staged changes"},
	{"A", "amend the last commit"},
	{"b", "branch menu"},
	{"f / p / P", "fetch / push / pull"},
	{"s", "stash menu"},
	{"m", "resolve merge conflicts"},
	{"u", "undo the last action via reflog"},
	{"/", "filter commits"},
	{"v", "line staging mode"},
	{"R", "review mode"},
	{"esc", "cancel input, clear marks, or clear notice"},
	{"r", "refresh repository"},
	{"J / K, pgdn / pgup", "scroll diff preview"},
	{"[ / ]", "resize sidebar"},
	{"q", "quit"},
}

type HelpModal struct{}

func (HelpModal) OnKey(key ranch.Key) bool {
	if isModalEscape(key) {
		ranch.Pop(nil)
		return true
	}
	if key.Mods != 0 {
		return false
	}
	switch key.Code {
	case '?', 'q', 'Q':
		ranch.Pop(nil)
	}
	return true
}

func (HelpModal) Render() ranch.Element {
	rows := make([]ranch.Element, 0, len(shortcuts)+1)
	for _, sc := range shortcuts {
		rows = append(rows, ranch.Box{
			Style: ranch.BoxStyle{
				Flex: ranch.StyleFlexRow,
				Gap:  2,
			},
			Children: []ranch.Element{
				ranch.Text{
					Style: clipped(ranch.TextStyle{Bold: true, Color: ranch.ColorYellow}),
					Child: sc[0],
				},
				ranch.Text{
					Style: clipped(ranch.TextStyle{Color: ranch.ColorHex(defaultFg)}),
					Child: sc[1],
				},
			},
		})
	}
	rows = append(rows, ranch.Text{
		Style: ranch.TextStyle{Dim: true, Color: ranch.ColorBrightBlack, Wrap: ranch.WrapStyle{Overflow: ranch.TextOverflowClip}},
		Child: "press ? or esc to close",
	})
	return ranch.Box{
		Style: ranch.BoxStyle{
			Flex:       ranch.StyleFlexCol,
			Width:      52,
			Padding:    ranch.Padding{Top: 1, Right: 2, Bottom: 1, Left: 2},
			Border:     ranch.BorderOutline{BorderLabel: "Keybindings", Variant: ranch.BorderVariantRounded},
			Color:      ranch.ColorCyan,
			Background: ranch.ColorHex(helpBackground),
		},
		Children: rows,
	}
}
