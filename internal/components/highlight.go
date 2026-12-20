package components

import (
	"crypto/sha256"
	"fmt"
	"strconv"
	"strings"
	"sync"

	"github.com/alecthomas/chroma/v2"
	"github.com/alecthomas/chroma/v2/lexers"
	"github.com/alecthomas/chroma/v2/styles"
	"github.com/bluespada/ranch"
	textstyle "github.com/bluespada/ranch/pkg/style"
)

const chromaTheme = "catppuccin-mocha"

var (
	defaultFg    = "#CDD6F4"
	headerDim    = "#6C7086"
	hunkColor    = "#89B4FA"
	hashColor    = "#F9E2AF"
	addedColor   = "#A6E3A1"
	removedColor = "#F38BA8"
	addedBg      = "#1F3A2D"
	removedBg    = "#3A2126"
	cursorBg     = "#3B4261"
	pickedBg     = "#2E5A44"
)

type LineKind uint8

const (
	linePlain LineKind = iota
	lineHunk
	lineAdd
	lineDel
	lineCtx
)

const (
	LinePlain = linePlain
	LineHunk  = lineHunk
	LineAdd   = lineAdd
	LineDel   = lineDel
	LineCtx   = lineCtx
)

type DiffLine struct {
	Spans []Span
	Bg    ranch.Color
	Path  string
	Kind  LineKind
	Old   int
	New   int
	Hunk  int
	Src   int
	Wrap  int
}

func (d DiffLine) Text() string {
	var b strings.Builder
	for _, span := range d.Spans {
		b.WriteString(span.Text)
	}
	return b.String()
}

func (d DiffLine) Side() byte {
	if d.Kind == lineDel {
		return 'L'
	}
	return 'R'
}

type Span struct {
	Text  string
	Style ranch.Style
}

func gutterDigits(lines []DiffLine) int {
	digits := 3
	for _, line := range lines {
		for _, n := range []int{line.Old, line.New} {
			if d := len(strconv.Itoa(n)); n > 0 && d > digits {
				digits = d
			}
		}
	}
	return min(digits, 5)
}

func gutterCols(digits int) int { return 2*digits + 2 }

func diffRows(lines []DiffLine, width, cursor int, picked map[int]bool, marks map[int]int) []ranch.Element {
	digits := gutterDigits(lines)
	rows := make([]ranch.Element, len(lines))
	for i, line := range lines {
		rows[i] = diffRow(line, width, digits, cursor, picked, marks)
	}
	return rows
}

func diffRow(line DiffLine, width, digits, cursor int, picked map[int]bool, marks map[int]int) ranch.Element {
	bg := line.Bg
	if picked[line.Src] {
		bg = ranch.ColorHex(pickedBg)
	}
	if cursor >= 0 && line.Src == cursor {
		bg = ranch.ColorHex(cursorBg)
	}
	spans := make([]ranch.Span, 0, len(line.Spans)+3)
	used := 0
	if digits > 0 {
		var gutter string
		switch {
		case line.Wrap > 0:
			gutter = strings.Repeat(" ", gutterCols(digits)-2) + "↪ "
		case line.Kind == lineAdd:
			gutter = fmt.Sprintf("%*s %*d ", digits, "", digits, line.New)
		case line.Kind == lineDel:
			gutter = fmt.Sprintf("%*d %*s ", digits, line.Old, digits, "")
		case line.Kind == lineCtx:
			gutter = fmt.Sprintf("%*d %*d ", digits, line.Old, digits, line.New)
		default:
			gutter = strings.Repeat(" ", gutterCols(digits))
		}
		spans = append(spans, ranch.Span{Text: gutter, Style: ranch.TextStyle{Color: ranch.ColorHex(headerDim), Background: bg}})
		used += ranch.StringWidth(gutter)
	}
	if count := marks[line.Src]; count > 0 && line.Wrap == 0 {
		text := "● "
		if count > 1 {
			text = fmt.Sprintf("● %d ", count)
		}
		spans = append(spans, ranch.Span{Text: text, Style: ranch.TextStyle{Color: ranch.ColorHex(hashColor), Background: bg}})
		used += ranch.StringWidth(text)
	}
	for _, span := range line.Spans {
		spans = append(spans, ranch.Span{Text: span.Text, Style: spanTextStyle(span.Style, bg)})
		used += ranch.StringWidth(span.Text)
	}
	if bg != 0 && used < width {
		spans = append(spans, ranch.Span{
			Text:  strings.Repeat(" ", width-used),
			Style: ranch.TextStyle{Background: bg},
		})
	}
	return ranch.Spans{
		Lines: [][]ranch.Span{spans},
		Style: ranch.TextStyle{Color: ranch.ColorHex(defaultFg)},
	}
}

func spanTextStyle(span ranch.Style, bg ranch.Color) ranch.TextStyle {
	out := ranch.TextStyle{Color: span.Fg, Background: span.Bg}
	if out.Color == ranch.ColorDefault {
		out.Color = ranch.ColorHex(defaultFg)
	}
	if out.Background == ranch.ColorDefault {
		out.Background = bg
	}
	if span.Attrs&textstyle.Bold != 0 {
		out.Bold = true
	}
	if span.Attrs&textstyle.Italic != 0 {
		out.Italic = true
	}
	if span.Attrs&textstyle.Underline != 0 {
		out.Underline = true
	}
	return out
}

const highlightCacheLimit = 8

var highlightCache = struct {
	sync.Mutex
	entries map[[32]byte][]DiffLine
	order   [][32]byte
}{
	entries: map[[32]byte][]DiffLine{},
}

func HighlightDiff(text, filename string) []DiffLine {
	if text == "" {
		return nil
	}
	key := sha256.Sum256([]byte(filename + "\x00" + text))
	highlightCache.Lock()
	if cached, ok := highlightCache.entries[key]; ok {
		highlightCache.Unlock()
		return cached
	}
	highlightCache.Unlock()
	lines := highlightDiff(text, filename)
	highlightCache.Lock()
	if len(highlightCache.order) >= highlightCacheLimit {
		delete(highlightCache.entries, highlightCache.order[0])
		highlightCache.order = highlightCache.order[1:]
	}
	highlightCache.entries[key] = lines
	highlightCache.order = append(highlightCache.order, key)
	highlightCache.Unlock()
	return lines
}

func highlightDiff(text, filename string) []DiffLine {
	text = strings.ReplaceAll(text, "\t", "    ")
	text = strings.TrimSuffix(text, "\n")
	fixed := lexerFor(filename)
	style := styles.Get(chromaTheme)
	raw := strings.Split(text, "\n")
	lines := make([]DiffLine, 0, len(raw))
	lexer := fixed
	scan := diffScan{}
	for i, line := range raw {
		if fixed == nil && strings.HasPrefix(line, "diff --git ") {
			lexer = lexerFor(diffPath(line))
		}
		if lexer == nil {
			lexer = lexers.Fallback
		}
		row := highlightLine(lexer, style, line)
		scan.decorate(&row, line)
		row.Src = i
		lines = append(lines, row)
		if fixed == nil && lexer == lexers.Fallback {
			lexer = nil
		}
	}
	return lines
}

type diffScan struct {
	path   string
	hunk   int
	old    int
	new    int
	inHunk bool
}

func (s *diffScan) decorate(row *DiffLine, line string) {
	switch {
	case strings.HasPrefix(line, "diff --git "):
		s.path = diffPath(line)
		s.hunk = 0
		s.inHunk = false
	case strings.HasPrefix(line, "@@"):
		oldStart, newStart, ok := parseHunkHeader(line)
		if !ok {
			return
		}
		s.hunk++
		s.old = oldStart
		s.new = newStart
		s.inHunk = true
		row.Kind = lineHunk
		row.Old = oldStart
		row.New = newStart
	case s.inHunk && strings.HasPrefix(line, "+"):
		row.Kind = lineAdd
		row.New = s.new
		s.new++
	case s.inHunk && strings.HasPrefix(line, "-"):
		row.Kind = lineDel
		row.Old = s.old
		s.old++
	case s.inHunk && strings.HasPrefix(line, " "):
		row.Kind = lineCtx
		row.Old = s.old
		row.New = s.new
		s.old++
		s.new++
	}
	row.Path = s.path
	row.Hunk = s.hunk
}

func parseHunkHeader(line string) (oldStart, newStart int, ok bool) {
	if !strings.HasPrefix(line, "@@ -") {
		return 0, 0, false
	}
	rest := line[4:]
	oldPart, rest, found := strings.Cut(rest, " ")
	if !found {
		return 0, 0, false
	}
	newPart, _, _ := strings.Cut(rest, " ")
	if !strings.HasPrefix(newPart, "+") {
		return 0, 0, false
	}
	oldStart, ok = parseLineNumber(oldPart)
	if !ok {
		return 0, 0, false
	}
	newStart, ok = parseLineNumber(newPart[1:])
	return oldStart, newStart, ok
}

func parseLineNumber(part string) (int, bool) {
	digits, _, _ := strings.Cut(part, ",")
	n := 0
	if digits == "" {
		return 0, false
	}
	for _, r := range digits {
		if r < '0' || r > '9' {
			return 0, false
		}
		n = n*10 + int(r-'0')
	}
	return n, true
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
		row := line
		row.Spans = nil
		return []DiffLine{row}
	}
	var rows []DiffLine
	start := 0
	for start < len(cells) {
		col := 0
		end := start
		lastSpace := -1
		for end < len(cells) {
			w := ranch.RuneWidth(cells[end].r)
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
		rows = append(rows, cellsToLine(cells[start:rowEnd], line, len(rows)))
		start = next
	}
	return rows
}

func cellsToLine(cells []styledRune, line DiffLine, wrap int) DiffLine {
	out := DiffLine{Bg: line.Bg, Path: line.Path, Kind: line.Kind, Old: line.Old, New: line.New, Hunk: line.Hunk, Src: line.Src, Wrap: wrap}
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
