package components

import (
	"strings"

	"github.com/alecthomas/chroma/v2"
	"github.com/alecthomas/chroma/v2/lexers"
	"github.com/alecthomas/chroma/v2/styles"
	"github.com/bluespada/ranch"
	"github.com/bluespada/ranch/pkg/element"
	textstyle "github.com/bluespada/ranch/pkg/style"
)

const (
	chromaTheme  = "catppuccin-mocha"
	defaultFg    = "#CDD6F4"
	headerDim    = "#6C7086"
	hunkColor    = "#89B4FA"
	hashColor    = "#F9E2AF"
	addedColor   = "#A6E3A1"
	removedColor = "#F38BA8"
	addedBg      = "#1F3A2D"
	removedBg    = "#3A2126"
)

type DiffLine struct {
	Spans []Span
	Bg    ranch.Color
}

type Span struct {
	Text  string
	Style ranch.Style
}

type Highlighted struct {
	Lines []DiffLine
}

func (h Highlighted) Measure(c ranch.Constraints) ranch.Size {
	width := 0
	for _, line := range h.Lines {
		w := 0
		for _, span := range line.Spans {
			w += ranch.StringWidth(span.Text)
		}
		if w > width {
			width = w
		}
	}
	height := len(h.Lines)
	if c.MaxWidth > 0 && width > c.MaxWidth {
		width = c.MaxWidth
	}
	if c.MaxHeight > 0 && height > c.MaxHeight {
		height = c.MaxHeight
	}
	return ranch.Size{Width: width, Height: height}
}

func (h Highlighted) Paint(p *ranch.Painter) {
	size := p.Size()
	for y, line := range h.Lines {
		if y >= size.Height {
			return
		}
		if line.Bg != 0 {
			p.Fill(ranch.Rect{X: 0, Y: y, Width: size.Width, Height: 1}, ' ', ranch.Style{Bg: line.Bg})
		}
		x := 0
		for _, span := range line.Spans {
			if x >= size.Width {
				break
			}
			st := span.Style
			if st.Bg == 0 {
				st.Bg = line.Bg
			}
			if st.Fg == 0 {
				st.Fg = ranch.ColorHex(defaultFg)
			}
			p.Text(x, y, span.Text, st)
			x += ranch.StringWidth(span.Text)
		}
	}
}

func HighlightDiff(text, filename string) []DiffLine {
	if text == "" {
		return nil
	}
	text = strings.ReplaceAll(text, "\t", "    ")
	text = strings.TrimSuffix(text, "\n")
	fixed := lexerFor(filename)
	style := styles.Get(chromaTheme)
	raw := strings.Split(text, "\n")
	lines := make([]DiffLine, 0, len(raw))
	lexer := fixed
	for _, line := range raw {
		if fixed == nil && strings.HasPrefix(line, "diff --git ") {
			lexer = lexerFor(diffPath(line))
		}
		if lexer == nil {
			lexer = lexers.Fallback
		}
		lines = append(lines, highlightLine(lexer, style, line))
		if fixed == nil && lexer == lexers.Fallback {
			lexer = nil
		}
	}
	return lines
}

func lexerFor(filename string) chroma.Lexer {
	if filename == "" {
		return nil
	}
	lexer := lexers.Match(filename)
	if lexer == nil {
		lexer = lexers.Fallback
	}
	return chroma.Coalesce(lexer)
}

func diffPath(line string) string {
	i := strings.LastIndex(line, " b/")
	if i < 0 {
		return ""
	}
	return strings.TrimSpace(line[i+3:])
}

func highlightLine(lexer chroma.Lexer, style *chroma.Style, line string) DiffLine {
	switch {
	case strings.HasPrefix(line, "diff --git "),
		strings.HasPrefix(line, "new file mode"),
		strings.HasPrefix(line, "deleted file mode"),
		strings.HasPrefix(line, "similarity index"),
		strings.HasPrefix(line, "old mode"),
		strings.HasPrefix(line, "new mode"):
		return plainStyled(line, headerDim, true)
	case strings.HasPrefix(line, "index "),
		strings.HasPrefix(line, "--- "),
		strings.HasPrefix(line, "+++ "),
		strings.HasPrefix(line, "rename "):
		return plainStyled(line, headerDim, false)
	case strings.HasPrefix(line, "@@"):
		return plainStyled(line, hunkColor, false)
	case strings.HasPrefix(line, "commit "):
		return plainStyled(line, hashColor, true)
	case strings.HasPrefix(line, "Author:"),
		strings.HasPrefix(line, "Date:"),
		strings.HasPrefix(line, "Merge:"),
		strings.HasPrefix(line, "AuthorDate:"),
		strings.HasPrefix(line, "CommitDate:"),
		strings.HasPrefix(line, "Commit:"):
		return plainStyled(line, headerDim, false)
	case strings.HasPrefix(line, "+"):
		return codeLine("+", addedColor, ranch.ColorHex(addedBg), lexer, style, line[1:])
	case strings.HasPrefix(line, "-"):
		return codeLine("-", removedColor, ranch.ColorHex(removedBg), lexer, style, line[1:])
	case strings.HasPrefix(line, " "):
		return codeLine(" ", headerDim, 0, lexer, style, line[1:])
	}
	return plainLine(line)
}

func plainStyled(text, hex string, bold bool) DiffLine {
	st := ranch.Style{Fg: ranch.ColorHex(hex)}
	if bold {
		st.Attrs = textstyle.Bold
	}
	return DiffLine{Spans: []Span{{Text: text, Style: st}}}
}

func codeLine(prefix, prefixHex string, bg ranch.Color, lexer chroma.Lexer, style *chroma.Style, content string) DiffLine {
	spans := []Span{{
		Text:  prefix,
		Style: ranch.Style{Fg: ranch.ColorHex(prefixHex), Attrs: textstyle.Bold},
	}}
	spans = append(spans, highlightSpans(lexer, style, content)...)
	return DiffLine{Spans: spans, Bg: bg}
}

func highlightSpans(lexer chroma.Lexer, style *chroma.Style, content string) []Span {
	if content == "" {
		return nil
	}
	it, err := lexer.Tokenise(nil, content)
	if err != nil {
		return []Span{{Text: content, Style: ranch.Style{Fg: ranch.ColorHex(defaultFg)}}}
	}
	var spans []Span
	for tok := it(); tok != chroma.EOF; tok = it() {
		if tok.Value == "" {
			continue
		}
		spans = append(spans, Span{Text: tok.Value, Style: tokenStyle(style, tok.Type)})
	}
	return spans
}

func tokenStyle(style *chroma.Style, tokType chroma.TokenType) ranch.Style {
	entry := style.Get(tokType)
	st := ranch.Style{Fg: ranch.ColorHex(defaultFg)}
	if entry.Colour.IsSet() {
		st.Fg = ranch.ColorHex(entry.Colour.String())
	}
	if entry.Bold == chroma.Yes {
		st.Attrs |= textstyle.Bold
	}
	if entry.Italic == chroma.Yes {
		st.Attrs |= textstyle.Italic
	}
	if entry.Underline == chroma.Yes {
		st.Attrs |= textstyle.Underline
	}
	return st
}

func WrapLines(lines []DiffLine, width int) []DiffLine {
	if width <= 0 {
		return lines
	}
	out := make([]DiffLine, 0, len(lines))
	for _, line := range lines {
		out = append(out, wrapLine(line, width)...)
	}
	return out
}

type styledRune struct {
	r  rune
	st ranch.Style
}

func wrapLine(line DiffLine, width int) []DiffLine {
	var cells []styledRune
	for _, span := range line.Spans {
		for _, r := range span.Text {
			cells = append(cells, styledRune{r: r, st: span.Style})
		}
	}
	if len(cells) == 0 {
		return []DiffLine{{Bg: line.Bg}}
	}
	var rows []DiffLine
	start := 0
	for start < len(cells) {
		col := 0
		end := start
		lastSpace := -1
		for end < len(cells) {
			w := element.RuneWidth(cells[end].r)
			if col+w > width && end > start {
				if cells[end].r == ' ' {
					lastSpace = end
				}
				break
			}
			col += w
			if cells[end].r == ' ' {
				lastSpace = end
			}
			end++
		}
		rowEnd, next := end, end
		if end < len(cells) && lastSpace > start {
			rowEnd = lastSpace
			next = lastSpace + 1
			for next < len(cells) && cells[next].r == ' ' {
				next++
			}
		}
		rows = append(rows, cellsToLine(cells[start:rowEnd], line.Bg))
		start = next
	}
	return rows
}

func cellsToLine(cells []styledRune, bg ranch.Color) DiffLine {
	out := DiffLine{Bg: bg}
	for _, cell := range cells {
		if n := len(out.Spans); n > 0 && out.Spans[n-1].Style == cell.st {
			out.Spans[n-1].Text += string(cell.r)
			continue
		}
		out.Spans = append(out.Spans, Span{Text: string(cell.r), Style: cell.st})
	}
	return out
}

func plainLine(line string) DiffLine {
	if hash, subject, ok := strings.Cut(line, " "); ok && isHash(hash) {
		spans := []Span{{Text: hash, Style: ranch.Style{Fg: ranch.ColorHex(hashColor)}}}
		if subject != "" {
			spans = append(spans, Span{Text: " " + subject, Style: ranch.Style{Fg: ranch.ColorHex(defaultFg)}})
		}
		return DiffLine{Spans: spans}
	}
	return DiffLine{Spans: []Span{{Text: line, Style: ranch.Style{Fg: ranch.ColorHex(defaultFg)}}}}
}

func isHash(s string) bool {
	if len(s) < 7 || len(s) > 12 {
		return false
	}
	for _, r := range s {
		if !((r >= '0' && r <= '9') || (r >= 'a' && r <= 'f')) {
			return false
		}
	}
	return true
}
