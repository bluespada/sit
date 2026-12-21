package components

import (
	"strings"

	"github.com/bluespada/ranch"
)

type CreateDraft struct {
	Name     string
	Worktree bool
	Path     string
}

type CreateEditor struct {
	Dir        string
	Base       string
	BranchOnly bool
	Name       *ranch.Store[string]
	Kind       *ranch.Store[int]
	Path       *ranch.Store[string]
	Focus      *ranch.Store[int]
	Error      *ranch.Store[string]
	pathEdited bool
}

func NewCreateEditor(dir string, worktree bool) *CreateEditor {
	if strings.TrimSpace(dir) == "" {
		dir = ".worktree"
	}
	kind := 0
	if worktree {
		kind = 1
	}
	return &CreateEditor{
		Dir:   strings.TrimSuffix(strings.TrimSpace(dir), "/"),
		Name:  ranch.NewStore(""),
		Kind:  ranch.NewStore(kind),
		Path:  ranch.NewStore(""),
		Focus: ranch.NewStore(0),
		Error: ranch.NewStore(""),
	}
}

func (c *CreateEditor) defaultPath(name string) string {
	if name == "" {
		return ""
	}
	return c.Dir + "/" + name
}

func (c *CreateEditor) fields() []int {
	if c.BranchOnly {
		return []int{0}
	}
	if c.Kind.Get() == 1 {
		return []int{0, 1, 2}
	}
	return []int{0, 1}
}

func (c *CreateEditor) cycle(delta int) {
	fields := c.fields()
	focus := c.Focus.Get()
	pos := 0
	for i, field := range fields {
		if field == focus {
			pos = i
			break
		}
	}
	next := (pos + delta + len(fields)) % len(fields)
	c.Focus.Set(fields[next])
}

func (c *CreateEditor) toggleKind() {
	if c.BranchOnly {
		return
	}
	next := 1 - c.Kind.Get()
	c.Kind.Set(next)
	if next == 1 && !c.pathEdited {
		c.Path.Set(c.defaultPath(strings.TrimSpace(c.Name.Get())))
	}
	if c.Focus.Get() == 2 && next == 0 {
		c.Focus.Set(1)
	}
	c.Error.Set("")
}

func (c *CreateEditor) submit() {
	name := strings.TrimSpace(c.Name.Get())
	if name == "" {
		c.Error.Set("name is required")
		return
	}
	draft := CreateDraft{Name: name, Worktree: !c.BranchOnly && c.Kind.Get() == 1}
	if draft.Worktree {
		path := strings.TrimSpace(c.Path.Get())
		if path == "" {
			path = c.defaultPath(name)
		}
		if path == "" {
			c.Error.Set("path is required")
			return
		}
		draft.Path = path
	}
	ranch.Pop(draft)
}

func (c *CreateEditor) OnKey(key ranch.Key) bool {
	if isModalEscape(key) {
		ranch.Pop(nil)
		return true
	}
	if key.Mods == ranch.ModCtrl && (key.Code == ranch.KeyEnter || key.Code == 's') {
		c.submit()
		return true
	}
	if key.Code == ranch.KeyTab {
		if key.Mods == ranch.ModShift {
			c.cycle(-1)
		} else if key.Mods == 0 {
			c.cycle(1)
		}
		return true
	}
	switch c.Focus.Get() {
	case 1:
		if key.Mods == 0 {
			switch key.Code {
			case ranch.KeyEnter, ranch.KeySpace, ranch.KeyLeft, ranch.KeyRight, 'h', 'l':
				c.toggleKind()
			}
		}
		return true
	default:
		if key.Mods == 0 && key.Code == ranch.KeyEnter {
			c.submit()
		}
		return true
	}
}

func (c *CreateEditor) Render() ranch.Element {
	name := c.Name.Use()
	kind := c.Kind.Use()
	path := c.Path.Use()
	focus := c.Focus.Use()
	errText := c.Error.Use()
	fieldWidth := max(modalWidth(64)-6, 10)
	field := func(label string, focused bool, input ranch.Element) ranch.Element {
		color := ranch.ColorBrightBlack
		if focused {
			color = ranch.ColorCyan
		}
		return ranch.Box{
			Style: ranch.BoxStyle{
				Width:   fieldWidth,
				Border:  ranch.BorderOutline{BorderLabel: label, Variant: ranch.BorderVariantRounded},
				Color:   color,
				Padding: ranch.Padding{Left: 1, Right: 1},
			},
			Children: []ranch.Element{input},
		}
	}
	branchStyle := ranch.TextStyle{Color: ranch.ColorHex(headerDim)}
	worktreeStyle := ranch.TextStyle{Color: ranch.ColorHex(headerDim)}
	branchLabel := "  branch    "
	worktreeLabel := "  worktree"
	if kind == 0 {
		branchStyle = ranch.TextStyle{Bold: true, Color: ranch.ColorHex(removedColor)}
		branchLabel = "▸ branch    "
	} else {
		worktreeStyle = ranch.TextStyle{Bold: true, Color: ranch.ColorHex(removedColor)}
		worktreeLabel = "▸ worktree"
	}
	kindRow := ranch.Box{
		Style: ranch.BoxStyle{Flex: ranch.StyleFlexRow},
		Children: []ranch.Element{
			ranch.Text{Style: clipped(branchStyle), Child: branchLabel},
			ranch.Text{Style: clipped(worktreeStyle), Child: worktreeLabel},
		},
	}
	children := []ranch.Element{
		field("Name", focus == 0, ranch.Input{
			Style: ranch.InputStyle{
				Color:       ranch.ColorWhite,
				Placeholder: ranch.ColorBrightBlack,
				Cursor:      ranch.ColorBrightCyan,
			},
			Value:       name,
			Placeholder: "branch name (required)",
			Focused:     focus == 0,
			OnChange: func(next string) {
				c.Name.Set(next)
				if !c.pathEdited {
					c.Path.Set(c.defaultPath(strings.TrimSpace(next)))
				}
				if c.Error.Get() != "" {
					c.Error.Set("")
				}
			},
		}),
	}
	if !c.BranchOnly {
		children = append(children, field("Kind", focus == 1, kindRow))
	}
	if kind == 1 && !c.BranchOnly {
		children = append(children, field("Path", focus == 2, ranch.Input{
			Style: ranch.InputStyle{
				Color:       ranch.ColorWhite,
				Placeholder: ranch.ColorBrightBlack,
				Cursor:      ranch.ColorBrightCyan,
			},
			Value:       path,
			Placeholder: c.Dir + "/<name>",
			Focused:     focus == 2,
			OnChange: func(next string) {
				c.Path.Set(next)
				c.pathEdited = true
				if c.Error.Get() != "" {
					c.Error.Set("")
				}
			},
		}))
	}
	children = append(children, ranch.Text{
		Style: clipped(ranch.TextStyle{Dim: true, Color: ranch.ColorBrightBlack}),
		Child: "tab switch · enter create · esc cancel",
	})
	if errText != "" {
		children = append(children, ranch.Text{
			Style: clipped(ranch.TextStyle{Bold: true, Color: ranch.ColorRed}),
			Child: "✗ " + errText,
		})
	}
	label := "Create · branch"
	if kind == 1 && !c.BranchOnly {
		label = "Create · worktree"
	}
	if c.BranchOnly {
		label = "New branch"
	}
	if c.Base != "" {
		label += " at " + c.Base
	}
	return ranch.Box{
		Style: ranch.BoxStyle{
			Flex:       ranch.StyleFlexCol,
			Width:      modalWidth(64),
			Padding:    ranch.Padding{Top: 1, Right: 2, Bottom: 1, Left: 2},
			Border:     ranch.BorderOutline{BorderLabel: label, Variant: ranch.BorderVariantRounded},
			Color:      ranch.ColorCyan,
			Background: ranch.ColorHex(helpBackground),
		},
		Children: children,
	}
}
