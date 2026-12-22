package components

import "github.com/bluespada/ranch"

type TextView struct {
	Title string
	Text  *ranch.Store[string]
}

func NewTextView(title, body string) *TextView {
	return &TextView{Title: title, Text: ranch.NewStore(body)}
}

func (v *TextView) Render() ranch.Element {
	body := v.Text.Use()
	return ranch.Box{
		Style: ranch.BoxStyle{
			Flex:       ranch.StyleFlexCol,
			Width:      72,
			Height:     20,
			Padding:    ranch.Padding{Top: 1, Right: 2, Bottom: 1, Left: 2},
			Border:     ranch.BorderOutline{BorderLabel: v.Title, Variant: ranch.BorderVariantRounded},
			Color:      borderActiveColor,
			Background: ranch.ColorHex(helpBackground),
		},
		Children: []ranch.Element{
			ranch.ScrollView{
				Style: ranch.ScrollStyle{
					Height:          16,
					ScrollBarCustom: thinScrollBar(),
					HideAfter:       scrollBarIdle,
				},
				Child: ranch.Text{
					Style: ranch.TextStyle{Wrap: ranch.WrapStyle{SoftWrap: true}},
					Child: body,
				},
			},
		},
	}
}

func (v *TextView) OnKey(key ranch.Key) bool {
	if isModalEscape(key) {
		ranch.Pop(nil)
		return true
	}
	if key.Mods != 0 {
		return false
	}
	if key.Code == 'q' || key.Code == '?' {
		ranch.Pop(nil)
	}
	return true
}
