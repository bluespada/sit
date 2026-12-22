package components

import (
	"strings"

	"github.com/bluespada/ranch"
)

type CommandLine struct {
	Active *ranch.Store[bool]
	Query  *ranch.Store[string]
	Cursor *ranch.Store[int]
	Items  *ranch.Store[[]PaletteItem]
	supply func(query string) []PaletteItem
}

func NewCommandLine(supply func(string) []PaletteItem) *CommandLine {
	return &CommandLine{
		Active: ranch.NewStore(false),
		Query:  ranch.NewStore(""),
		Cursor: ranch.NewStore(0),
		Items:  ranch.NewStore[[]PaletteItem](nil),
		supply: supply,
	}
}

func (c *CommandLine) Open(initial string) {
	c.Query.Set(initial)
	c.refresh(initial)
	c.Active.Set(true)
}

func (c *CommandLine) Close() {
	c.Active.Set(false)
	c.Query.Set("")
	c.Items.Set(nil)
	c.Cursor.Set(0)
}

func (c *CommandLine) QueryText() string { return c.Query.Get() }

func (c *CommandLine) refresh(query string) {
	var items []PaletteItem
	if c.supply != nil {
		items = c.supply(query)
	}
	c.Items.Set(items)
	c.Cursor.Set(0)
}

func (c *CommandLine) Move(delta int) {
	items := c.Items.Get()
	n := len(items)
	if n == 0 {
		return
	}
	c.Cursor.Set(clamp(c.Cursor.Get()+delta, 0, n-1))
}

func (c *CommandLine) Selected() (PaletteItem, bool) {
	items := c.Items.Get()
	cur := c.Cursor.Get()
	if cur < 0 || cur >= len(items) {
		return PaletteItem{}, false
	}
	return items[cur], true
}

func (c *CommandLine) Complete() {
	sel, ok := c.Selected()
	if !ok || sel.ID == "" {
		return
	}
	text := sel.ID
	if !strings.Contains(text, " ") {
		text += " "
	}
	c.Query.Set(text)
	c.refresh(text)
}

func (c *CommandLine) Render(width int) ranch.Element {
	query := c.Query.Use()
	return ranch.Box{
		Style: ranch.BoxStyle{
			Flex:       ranch.StyleFlexRow,
			Width:      width,
			Height:     1,
			Background: ranch.ColorHex(helpBackground),
		},
		Children: []ranch.Element{
			ranch.Text{
				Style: ranch.TextStyle{Bold: true, Color: ranch.ColorHex(hashColor)},
				Child: " : ",
			},
			ranch.Input{
				Style: ranch.InputStyle{
					Color:       ranch.ColorWhite,
					Placeholder: ranch.ColorBrightBlack,
					Cursor:      ranch.ColorBrightCyan,
				},
				Value:       query,
				Placeholder: "type a command, e.g. gpush -u",
				Focused:     true,
				OnChange: func(next string) {
					c.Query.Set(next)
					c.refresh(next)
				},
			},
		},
	}
}

func (c *CommandLine) Suggestions(width, maxRows int) (ranch.Element, int, bool) {
	items := c.Items.Use()
	cursor := c.Cursor.Use()
	if len(items) == 0 || maxRows <= 0 {
		return nil, 0, false
	}
	visible := min(len(items), maxRows)
	start := 0
	if cursor >= visible {
		start = cursor - visible + 1
	}
	rows := make([]ranch.Element, 0, visible)
	for i := start; i < start+visible; i++ {
		rows = append(rows, paletteRow(i == cursor, items[i]))
	}
	return ranch.Box{
		Style: ranch.BoxStyle{
			Width:      width,
			Border:     ranch.BorderOutline{Variant: ranch.BorderVariantRounded},
			Color:      borderActiveColor,
			Background: ranch.ColorHex(helpBackground),
		},
		Children: rows,
	}, visible + 2, true
}
