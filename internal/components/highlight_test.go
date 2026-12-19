package components

import (
	"strings"
	"testing"

	"github.com/bluespada/ranch"
	"github.com/bluespada/ranch/pkg/element"
	textstyle "github.com/bluespada/ranch/pkg/style"
)

type testCell struct {
	r  rune
	st ranch.Style
}

type testFrame struct {
	width, height int
	cells         map[[2]int]testCell
}

func newTestFrame(width, height int) *testFrame {
	return &testFrame{width: width, height: height, cells: map[[2]int]testCell{}}
}

func (f *testFrame) Set(x, y int, r rune, st textstyle.Style) {
	if x < 0 || y < 0 || x >= f.width || y >= f.height {
		return
	}
	f.cells[[2]int{x, y}] = testCell{r: r, st: st}
}

func (f *testFrame) Size() element.Size {
	return element.Size{Width: f.width, Height: f.height}
}

func lineText(line DiffLine) string {
	var b strings.Builder
	for _, span := range line.Spans {
		b.WriteString(span.Text)
	}
	return b.String()
}

func TestHighlightDiffShouldTintAddedLineAndKeepMarker(t *testing.T) {
	lines := HighlightDiff("+x := 1\n", "a.go")

	if len(lines) != 1 {
		t.Fatalf("lines = %d, want 1", len(lines))
	}
	if lines[0].Bg != ranch.ColorHex(addedBg) {
		t.Fatalf("background = %v, want added tint", lines[0].Bg)
	}
	if lines[0].Spans[0].Text != "+" {
		t.Fatalf("first span = %q, want +", lines[0].Spans[0].Text)
	}
	if got := lineText(lines[0]); got != "+x := 1" {
		t.Fatalf("line text = %q, want +x := 1", got)
	}
}

func TestHighlightDiffShouldTintRemovedLine(t *testing.T) {
	lines := HighlightDiff("-old\n", "a.go")

	if lines[0].Bg != ranch.ColorHex(removedBg) {
		t.Fatalf("background = %v, want removed tint", lines[0].Bg)
	}
	if lines[0].Spans[0].Style.Fg != ranch.ColorHex(removedColor) {
		t.Fatalf("marker colour = %v, want removed colour", lines[0].Spans[0].Style.Fg)
	}
}

func TestHighlightDiffShouldColorGoKeywordFromTheme(t *testing.T) {
	lines := HighlightDiff("+package main\n", "a.go")

	var keyword ranch.Color
	for _, span := range lines[0].Spans {
		if span.Text == "package" {
			keyword = span.Style.Fg
		}
	}
	if keyword != ranch.ColorHex("#94e2d5") {
		t.Fatalf("keyword colour = %v, want #94e2d5", keyword)
	}
}

func TestHighlightDiffShouldDimFileHeaderAndColorHunk(t *testing.T) {
	lines := HighlightDiff("diff --git a/a.go b/a.go\n@@ -1 +1 @@\n", "a.go")

	if lines[0].Spans[0].Style.Fg != ranch.ColorHex(headerDim) {
		t.Fatalf("header colour = %v, want dim header", lines[0].Spans[0].Style.Fg)
	}
	if lines[1].Spans[0].Style.Fg != ranch.ColorHex(hunkColor) {
		t.Fatalf("hunk colour = %v, want hunk colour", lines[1].Spans[0].Style.Fg)
	}
}

func TestHighlightDiffShouldColorLogHash(t *testing.T) {
	lines := HighlightDiff("abc1234 fix thing\n", "")

	if lines[0].Spans[0].Text != "abc1234" || lines[0].Spans[0].Style.Fg != ranch.ColorHex(hashColor) {
		t.Fatalf("spans = %+v, want colored hash", lines[0].Spans)
	}
	if lineText(lines[0]) != "abc1234 fix thing" {
		t.Fatalf("line text = %q", lineText(lines[0]))
	}
}

func TestWrapLinesShouldSplitLongLineAtWidth(t *testing.T) {
	lines := []DiffLine{{
		Spans: []Span{
			{Text: "+", Style: ranch.Style{Fg: ranch.ColorHex(addedColor), Attrs: textstyle.Bold}},
			{Text: "abcdefghij", Style: ranch.Style{Fg: ranch.ColorHex(defaultFg)}},
		},
		Bg: ranch.ColorHex(addedBg),
	}}

	got := WrapLines(lines, 5)

	if len(got) != 3 {
		t.Fatalf("rows = %d, want 3:\n%+v", len(got), got)
	}
	if lineText(got[0]) != "+abcd" || lineText(got[1]) != "efghi" || lineText(got[2]) != "j" {
		t.Fatalf("rows = %q %q %q, want +abcd efghi j", lineText(got[0]), lineText(got[1]), lineText(got[2]))
	}
	for i, row := range got {
		if row.Bg != ranch.ColorHex(addedBg) {
			t.Fatalf("row %d background = %v, want line tint on continuation", i, row.Bg)
		}
	}
	if got[0].Spans[0].Style.Attrs&textstyle.Bold == 0 {
		t.Fatal("marker span lost bold style after wrap")
	}
}

func TestWrapLinesShouldBreakAtWordBoundary(t *testing.T) {
	lines := []DiffLine{{
		Spans: []Span{{Text: "+hello world foo", Style: ranch.Style{}}},
		Bg:    ranch.ColorHex(addedBg),
	}}

	got := WrapLines(lines, 12)

	if len(got) != 2 || lineText(got[0]) != "+hello world" || lineText(got[1]) != "foo" {
		t.Fatalf("rows = %d %q, want +hello world / foo", len(got), lineText(got[0]))
	}
}

func TestWrapLinesShouldKeepShortAndEmptyLines(t *testing.T) {
	lines := []DiffLine{
		{Spans: []Span{{Text: "short", Style: ranch.Style{}}}},
		{Spans: nil},
	}

	got := WrapLines(lines, 20)

	if len(got) != 2 || lineText(got[0]) != "short" || lineText(got[1]) != "" {
		t.Fatalf("rows = %d, want short and empty line", len(got))
	}
}

func TestHighlightDiffShouldDetectLexerFromMultiFileCommitDiff(t *testing.T) {
	text := "commit abc1234\n" +
		"diff --git a/x.go b/x.go\n" +
		"@@ -1 +1 @@\n" +
		"+package main\n"
	fixed := HighlightDiff(text, "x.go")

	got := HighlightDiff(text, "")

	if !linesEqual(got, fixed) && len(got) != len(fixed) {
		t.Fatalf("rows = %d, want %d", len(got), len(fixed))
	}
	var keyword ranch.Color
	for _, span := range got[len(got)-1].Spans {
		if span.Text == "package" {
			keyword = span.Style.Fg
		}
	}
	if keyword != ranch.ColorHex("#94e2d5") {
		t.Fatalf("keyword colour = %v, want #94e2d5 (per-file lexer)", keyword)
	}
}

func TestHighlightedMeasureShouldReportWidestLineAndCount(t *testing.T) {
	h := Highlighted{Lines: HighlightDiff("+ab\n+abcd\n", "a.go")}

	got := h.Measure(ranch.Constraints{})

	if got.Height != 2 || got.Width != 5 {
		t.Fatalf("measure = %+v, want width 5 height 2", got)
	}
}

func TestHighlightedMeasureShouldRespectMaxWidth(t *testing.T) {
	h := Highlighted{Lines: HighlightDiff("+abcdef\n", "a.go")}

	got := h.Measure(ranch.Constraints{MaxWidth: 3})

	if got.Width != 3 {
		t.Fatalf("width = %d, want 3", got.Width)
	}
}

func TestHighlightedPaintShouldWriteSpansWithLineBackground(t *testing.T) {
	frame := newTestFrame(6, 1)
	painter := element.NewPainter(frame, ranch.Rect{X: 0, Y: 0, Width: 6, Height: 1})

	Highlighted{Lines: HighlightDiff("+ab\n", "a.go")}.Paint(painter)

	first := frame.cells[[2]int{0, 0}]
	second := frame.cells[[2]int{1, 0}]
	if first.r != '+' || second.r != 'a' {
		t.Fatalf("cells = %q,%q, want +,a", first.r, second.r)
	}
	if first.st.Bg != ranch.ColorHex(addedBg) || second.st.Bg != ranch.ColorHex(addedBg) {
		t.Fatalf("backgrounds = %v,%v, want added tint", first.st.Bg, second.st.Bg)
	}
}

func TestHighlightedPaintShouldClipToPainterWidth(t *testing.T) {
	frame := newTestFrame(2, 1)
	painter := element.NewPainter(frame, ranch.Rect{X: 0, Y: 0, Width: 2, Height: 1})

	Highlighted{Lines: HighlightDiff("+abcd\n", "a.go")}.Paint(painter)

	if _, ok := frame.cells[[2]int{2, 0}]; ok {
		t.Fatal("painted past the painter width")
	}
	if frame.cells[[2]int{1, 0}].r != 'a' {
		t.Fatalf("cell 1 = %q, want a", frame.cells[[2]int{1, 0}].r)
	}
}
