package components

import (
	"github.com/bluespada/ranch"
)

type PaletteItem struct {
	ID    string
	Title string
	Hint  string
	Key   string
}

type PaletteState struct {
	Query  *ranch.Store[string]
	Items  *ranch.Store[[]PaletteItem]
	Cursor *ranch.Store[int]
	Scroll *ranch.Store[int]
}

type Palette struct {
	Title  string
	Hint   string
	Limit  int
	state  PaletteState
	supply func(query string) []PaletteItem
}

func NewPalette(title, hint, initial string, supply func(string) []PaletteItem) *Palette {
	p := &Palette{Title: title, Hint: hint, Limit: 12, supply: supply}
	p.state = PaletteState{
		Query:  ranch.NewStore(initial),
		Items:  ranch.NewStore[[]PaletteItem](nil),
		Cursor: ranch.NewStore(0),
		Scroll: ranch.NewStore(0),
	}
	p.refresh(initial)
	return p
}

func (p *Palette) Query() string { return p.state.Query.Get() }

func (p *Palette) Selected() (PaletteItem, bool) {
	items := p.state.Items.Get()
	cur := p.state.Cursor.Get()
	if cur < 0 || cur >= len(items) {
		return PaletteItem{}, false
	}
	return items[cur], true
}

func (p *Palette) refresh(query string) {
	var items []PaletteItem
	if p.supply != nil {
		items = p.supply(query)
	}
	p.state.Items.Set(items)
	p.state.Cursor.Set(0)
	p.state.Scroll.Set(0)
}

func (p *Palette) move(delta int) {
	items := p.state.Items.Get()
	n := len(items)
	if n == 0 {
		return
	}
	cur := clamp(p.state.Cursor.Get()+delta, 0, n-1)
	p.state.Cursor.Set(cur)
	limit := max(p.Limit, 1)
	scroll := p.state.Scroll.Get()
	if cur < scroll {
		scroll = cur
	}
	if cur >= scroll+limit {
		scroll = cur - limit + 1
	}
	p.state.Scroll.Set(scroll)
}

func (p *Palette) OnKey(key ranch.Key) bool {
	if isModalEscape(key) {
		ranch.Pop(nil)
		return true
	}
	if key.Mods != 0 {
		return false
	}
	switch key.Code {
	case ranch.KeyDown, ranch.KeyPgDown:
		p.move(1)
	case ranch.KeyUp, ranch.KeyPgUp:
		p.move(-1)
	case ranch.KeyEnter, ranch.KeyTab:
		items := p.state.Items.Get()
		cur := p.state.Cursor.Get()
		if cur >= 0 && cur < len(items) {
			ranch.Pop(items[cur].ID)
		}
	}
	return true
}

func (p *Palette) rows() int {
	rows := p.Limit
	if rows <= 0 {
		rows = 12
	}
	if size := ranch.TerminalSize(); size.Height > 0 {
		rows = clamp(size.Height-10, 3, rows)
	}
	return rows
}

func (p *Palette) Render() ranch.Element {
	query := p.state.Query.Use()
	items := p.state.Items.Use()
	cursor := p.state.Cursor.Use()
	_ = p.state.Scroll.Use()
	var list ranch.Element
	if len(items) == 0 {
		list = ranch.Text{
			Style: clipped(ranch.TextStyle{Dim: true, Color: ranch.ColorBrightBlack}),
			Child: "no matches",
		}
	} else {
		rows := make([]ranch.Element, 0, len(items))
		for i, item := range items {
			rows = append(rows, paletteRow(i == cursor, item))
		}
		list = ranch.ScrollView{
			Style: ranch.ScrollStyle{
				Height:          p.rows(),
				ScrollBarCustom: thinScrollBar(),
				HideAfter:       scrollBarIdle,
			},
			Offset: p.state.Scroll,
			Child: ranch.Box{
				Style:    ranch.BoxStyle{Flex: ranch.StyleFlexCol},
				Children: rows,
			},
		}
	}
	return ranch.Box{
		Style: ranch.BoxStyle{
			Flex:       ranch.StyleFlexCol,
			Width:      modalWidth(72),
			Padding:    ranch.Padding{Top: 1, Right: 2, Bottom: 1, Left: 2},
			Border:     ranch.BorderOutline{BorderLabel: p.Title, Variant: ranch.BorderVariantRounded},
			Color:      borderActiveColor,
			Background: ranch.ColorHex(helpBackground),
		},
		Children: []ranch.Element{
			ranch.Input{
				Style: ranch.InputStyle{
					Color:       ranch.ColorWhite,
					Placeholder: ranch.ColorBrightBlack,
					Cursor:      ranch.ColorBrightCyan,
				},
				Value:       query,
				Placeholder: p.Hint,
				Focused:     true,
				OnChange: func(next string) {
					p.state.Query.Set(next)
					p.refresh(next)
				},
			},
			list,
			ranch.Text{
				Style: clipped(ranch.TextStyle{Dim: true, Color: ranch.ColorBrightBlack}),
				Child: "enter run · up/down select · esc cancel",
			},
		},
	}
}

func paletteRow(selected bool, item PaletteItem) ranch.Element {
	titleStyle := ranch.TextStyle{Color: ranch.ColorHex(defaultFg)}
	hintStyle := ranch.TextStyle{Color: ranch.ColorHex(headerDim)}
	keyStyle := ranch.TextStyle{Color: ranch.ColorHex(hashColor)}
	marker := "  "
	boxStyle := ranch.BoxStyle{Flex: ranch.StyleFlexRow}
	if selected {
		marker = "▸ "
		boxStyle.Background = ranch.ColorHex(selectedBackground)
		titleStyle.Bold = true
		keyStyle.Bold = true
	}
	children := []ranch.Element{
		ranch.Text{Style: clipped(ranch.TextStyle{Color: ranch.ColorHex(defaultFg)}), Child: marker},
		ranch.Text{Style: clipped(titleStyle), Child: " " + item.Title},
	}
	if item.Key != "" {
		children = append(children, ranch.Text{Style: clipped(keyStyle), Child: "  " + item.Key})
	}
	if item.Hint != "" {
		children = append(children, ranch.Text{Style: clipped(hintStyle), Child: "  " + item.Hint})
	}
	return ranch.Box{Style: boxStyle, Children: children}
}
