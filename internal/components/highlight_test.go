package components

import (
	"strings"
	"testing"

	"github.com/bluespada/ranch"
	textstyle "github.com/bluespada/ranch/pkg/style"
)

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

func TestHighlightDiffShouldReuseCachedResultForSameInput(t *testing.T) {
	first := HighlightDiff("diff --git a/a.go b/a.go\n@@ -1 +1 @@\n+x\n", "a.go")
	second := HighlightDiff("diff --git a/a.go b/a.go\n@@ -1 +1 @@\n+x\n", "a.go")

	if len(first) == 0 || len(second) != len(first) {
		t.Fatalf("len first=%d second=%d", len(first), len(second))
	}
	if &first[0] != &second[0] {
		t.Fatal("same input was highlighted twice")
	}
}

func TestHighlightDiffCacheShouldStayBounded(t *testing.T) {
	for i := 0; i < highlightCacheLimit+4; i++ {
		HighlightDiff("diff --git a/a.go b/a.go\n@@ -1 +1 @@\n+line"+strings.Repeat("x", i)+"\n", "a.go")
	}

	highlightCache.Lock()
	got := len(highlightCache.entries)
	highlightCache.Unlock()
	if got > highlightCacheLimit {
		t.Fatalf("cache entries = %d, want at most %d", got, highlightCacheLimit)
	}
}

func TestHighlightDiffShouldLabelLinesWithPathSideAndNumbers(t *testing.T) {
	text := "diff --git a/x.go b/x.go\n" +
		"@@ -3,2 +3,3 @@ func main\n" +
		" context\n" +
		"-old\n" +
		"+new\n"

	lines := HighlightDiff(text, "x.go")

	if len(lines) != 5 {
		t.Fatalf("lines = %d, want 5", len(lines))
	}
	if lines[0].Path != "x.go" || lines[0].Kind != linePlain {
		t.Fatalf("header = %+v, want x.go plain", lines[0])
	}
	if lines[1].Kind != lineHunk || lines[1].Old != 3 || lines[1].New != 3 {
		t.Fatalf("hunk = %+v, want hunk starting 3/3", lines[1])
	}
	if lines[2].Kind != lineCtx || lines[2].Old != 3 || lines[2].New != 3 || lines[2].Side() != 'R' {
		t.Fatalf("context = %+v, want ctx 3/3 R", lines[2])
	}
	if lines[3].Kind != lineDel || lines[3].Old != 4 || lines[3].New != 0 || lines[3].Side() != 'L' {
		t.Fatalf("del = %+v, want del old 4 L", lines[3])
	}
	if lines[4].Kind != lineAdd || lines[4].New != 4 || lines[4].Old != 0 || lines[4].Side() != 'R' {
		t.Fatalf("add = %+v, want add new 4 R", lines[4])
	}
	if lines[4].Src != 4 {
		t.Fatalf("src = %d, want 4", lines[4].Src)
	}
}

func TestHighlightDiffShouldTrackHunksAndFilesSeparately(t *testing.T) {
	text := "diff --git a/a.go b/a.go\n" +
		"@@ -1 +1 @@\n" +
		"-a\n" +
		"+b\n" +
		"@@ -10 +10 @@\n" +
		"-c\n" +
		"+d\n" +
		"diff --git a/e.go b/e.go\n" +
		"@@ -1 +1 @@\n" +
		"-e\n" +
		"+f\n"

	lines := HighlightDiff(text, "")

	if lines[4].Kind != lineHunk || lines[4].Hunk != 2 || lines[4].Old != 10 || lines[4].New != 10 {
		t.Fatalf("second hunk = %+v, want a.go hunk 2 old/new 10", lines[4])
	}
	if lines[5].Kind != lineDel || lines[5].Old != 10 {
		t.Fatalf("second hunk del = %+v, want old 10", lines[5])
	}
	if lines[6].Kind != lineAdd || lines[6].New != 10 {
		t.Fatalf("second hunk add = %+v, want new 10", lines[6])
	}
	if lines[10].Path != "e.go" || lines[10].Hunk != 1 || lines[10].New != 1 {
		t.Fatalf("second file = %+v, want e.go hunk 1 new 1", lines[10])
	}
}

func TestHighlightDiffShouldCarryMetadataThroughWrapping(t *testing.T) {
	lines := HighlightDiff("diff --git a/a.go b/a.go\n@@ -1 +1 @@\n+hello world\n", "a.go")
	line := lines[2]
	line.Src = 7

	rows := WrapLines([]DiffLine{line}, 4)

	if len(rows) < 2 {
		t.Fatalf("rows = %d, want wrapped continuation", len(rows))
	}
	for i, row := range rows {
		if row.Src != 7 || row.Kind != lineAdd || row.Path != "a.go" || row.New != 1 {
			t.Fatalf("row %d = %+v, want inherited metadata", i, row)
		}
	}
}

func TestDiffRowsShouldStyleSpansWithLineBackground(t *testing.T) {
	rows := diffRows(HighlightDiff("+ab\n", "a.go"), 6, -1, nil, nil)

	if len(rows) != 1 {
		t.Fatalf("rows = %d, want 1", len(rows))
	}
	spans, ok := rows[0].(ranch.Spans)
	if !ok {
		t.Fatalf("row type = %T, want ranch.Spans", rows[0])
	}
	if len(spans.Lines) != 1 {
		t.Fatalf("lines = %d, want 1", len(spans.Lines))
	}
	var text strings.Builder
	for _, span := range spans.Lines[0] {
		text.WriteString(span.Text)
		if span.Style.Background == ranch.ColorDefault {
			t.Fatalf("span %q has no line background", span.Text)
		}
	}
	if text.String() != "        +ab" {
		t.Fatalf("row text = %q, want %q", text.String(), "        +ab")
	}
}

func TestDiffRowsShouldKeepStylesWithoutBackground(t *testing.T) {
	rows := diffRows(HighlightDiff("@@ -1 +1 @@\n", "a.go"), 40, -1, nil, nil)

	spans, ok := rows[0].(ranch.Spans)
	if !ok {
		t.Fatalf("row type = %T, want ranch.Spans", rows[0])
	}
	last := spans.Lines[0][len(spans.Lines[0])-1]
	if last.Text != "@@ -1 +1 @@" {
		t.Fatalf("spans = %+v, want hunk header", spans.Lines[0])
	}
	if got := last.Style.Color; got != ranch.ColorHex(hunkColor) {
		t.Fatalf("hunk color = %v, want %v", got, ranch.ColorHex(hunkColor))
	}
}

func TestDiffRowsShouldNotPadPlainLines(t *testing.T) {
	rows := diffRows(HighlightDiff("@@ -1 +1 @@\n", "a.go"), 40, -1, nil, nil)

	spans := rows[0].(ranch.Spans)
	if len(spans.Lines[0]) != 2 {
		t.Fatalf("spans = %+v, want gutter and header spans", spans.Lines[0])
	}
}
