package components

import (
	"errors"
	"fmt"
	"strings"

	"github.com/bluespada/ranch"
)

var ErrConflictFormat = errors.New("conflict: malformed conflict markers")

type ConflictBlock struct {
	Ours   []string
	Theirs []string
}

func ParseConflictBlocks(content string) ([]ConflictBlock, error) {
	var blocks []ConflictBlock
	var current *ConflictBlock
	phase := 0
	for _, line := range strings.SplitAfter(content, "\n") {
		text := strings.TrimRight(line, "\r\n")
		switch {
		case strings.HasPrefix(text, "<<<<<<<"):
			if current != nil {
				return nil, ErrConflictFormat
			}
			current = &ConflictBlock{}
			phase = 1
		case current == nil:
		case strings.HasPrefix(text, "|||||||"):
			phase = 2
		case text == "=======":
			phase = 3
		case strings.HasPrefix(text, ">>>>>>>"):
			if phase != 3 {
				return nil, ErrConflictFormat
			}
			blocks = append(blocks, *current)
			current = nil
			phase = 0
		default:
			switch phase {
			case 1:
				current.Ours = append(current.Ours, text)
			case 3:
				current.Theirs = append(current.Theirs, text)
			}
		}
	}
	if current != nil {
		return nil, ErrConflictFormat
	}
	return blocks, nil
}

func ResolveSelections(content string, choices []byte) (string, error) {
	for _, choice := range choices {
		if choice != 'o' && choice != 't' {
			return "", ErrConflictFormat
		}
	}
	var b strings.Builder
	index := 0
	phase := 0
	for _, line := range strings.SplitAfter(content, "\n") {
		text := strings.TrimRight(line, "\r\n")
		switch {
		case strings.HasPrefix(text, "<<<<<<<"):
			if index >= len(choices) {
				return "", ErrConflictFormat
			}
			phase = 1
		case strings.HasPrefix(text, "|||||||"):
			phase = 2
		case text == "=======":
			phase = 3
		case strings.HasPrefix(text, ">>>>>>>"):
			phase = 0
			index++
		case phase == 0:
			b.WriteString(line)
		case phase == 1:
			if choices[index] == 'o' {
				b.WriteString(line)
			}
		case phase == 3:
			if choices[index] == 't' {
				b.WriteString(line)
			}
		}
	}
	if index != len(choices) {
		return "", ErrConflictFormat
	}
	return b.String(), nil
}

type Resolver struct {
	Path    string
	Blocks  []ConflictBlock
	Index   *ranch.Store[int]
	Choices *ranch.Store[[]byte]
}

func NewResolver(path string, blocks []ConflictBlock) *Resolver {
	return &Resolver{
		Path:    path,
		Blocks:  blocks,
		Index:   ranch.NewStore(0),
		Choices: ranch.NewStore([]byte{}),
	}
}

func (r *Resolver) Render() ranch.Element {
	idx := r.Index.Use()
	title := fmt.Sprintf("Resolve · %s · %d/%d", r.Path, min(idx+1, len(r.Blocks)), len(r.Blocks))
	block := r.Blocks[idx]
	rows := []ranch.Element{
		ranch.Text{Style: clipped(ranch.TextStyle{Color: ranch.ColorGreen}), Child: "ours:"},
	}
	rows = append(rows, conflictRows(block.Ours)...)
	rows = append(rows, ranch.Text{Style: clipped(ranch.TextStyle{Color: ranch.ColorRed}), Child: "theirs:"})
	rows = append(rows, conflictRows(block.Theirs)...)
	rows = append(rows, ranch.Text{
		Style: ranch.TextStyle{Dim: true, Color: ranch.ColorBrightBlack},
		Child: "o ours · t theirs · esc cancel",
	})
	return ranch.Box{
		Style: ranch.BoxStyle{
			Flex:       ranch.StyleFlexCol,
			Width:      76,
			Height:     22,
			Padding:    ranch.Padding{Top: 1, Right: 2, Bottom: 1, Left: 2},
			Border:     ranch.BorderOutline{BorderLabel: title, Variant: ranch.BorderVariantRounded},
			Color:      borderActiveColor,
			Background: ranch.ColorHex(helpBackground),
		},
		Children: rows,
	}
}

func conflictRows(lines []string) []ranch.Element {
	rows := make([]ranch.Element, 0, len(lines))
	for _, line := range lines {
		rows = append(rows, ranch.Text{Style: clipped(ranch.TextStyle{}), Child: "  " + line})
	}
	return rows
}

func (r *Resolver) OnKey(key ranch.Key) bool {
	if isModalEscape(key) {
		ranch.Pop(nil)
		return true
	}
	if key.Mods != 0 {
		return false
	}
	idx := r.Index.Get()
	if idx >= len(r.Blocks) {
		ranch.Pop(r.Choices.Get())
		return true
	}
	if key.Code != 'o' && key.Code != 't' {
		return true
	}
	next := append(append([]byte(nil), r.Choices.Get()...), byte(key.Code))
	r.Choices.Set(next)
	if idx+1 >= len(r.Blocks) {
		ranch.Pop(next)
		return true
	}
	r.Index.Set(idx + 1)
	return true
}
