package components

import (
	"strings"
	"testing"

	"github.com/bluespada/ranch"
)

func TestWrapLinesMutantShouldBreakLongTextAtWords(t *testing.T) {
	line := DiffLine{Spans: []Span{{Text: "+ab cd ef", Style: ranch.Style{}}}}

	rows := WrapLines([]DiffLine{line}, 5)

	if len(rows) != 2 || lineText(rows[0]) != "+ab" || lineText(rows[1]) != "cd ef" {
		t.Fatalf("rows = %d %q %q, want +ab and cd ef", len(rows), lineText(rows[0]), lineText(rows[1]))
	}
}

func TestWrapLinesMutantShouldPreserveVisibleTextWithoutSpaces(t *testing.T) {
	lines := []DiffLine{{Spans: []Span{{Text: "+abcdefghij", Style: ranch.Style{}}}, Bg: ranch.ColorHex(addedBg)}}
	rows := WrapLines(lines, 4)
	var got strings.Builder
	for _, row := range rows {
		for _, span := range row.Spans {
			got.WriteString(span.Text)
		}
	}
	if got.String() != "+abcdefghij" {
		t.Fatalf("rejoined rows = %q, want original text", got.String())
	}
}

func TestWrapLinesMutantShouldKeepStylePerSpan(t *testing.T) {
	keyword := ranch.Style{Fg: ranch.ColorHex("#cba6f7")}
	lines := []DiffLine{{Spans: []Span{
		{Text: "+", Style: ranch.Style{}},
		{Text: "package", Style: keyword},
		{Text: " main", Style: ranch.Style{}},
	}}}
	rows := WrapLines(lines, 4)
	found := false
	for _, row := range rows {
		for _, span := range row.Spans {
			if (span.Text == "pac" || span.Text == "kage") && span.Style == keyword {
				found = true
			}
		}
	}
	if !found {
		t.Fatalf("keyword style lost across wrapped rows: %+v", rows)
	}
}

func TestSidebarHeightsMutantShouldAlwaysMatchBodyHeight(t *testing.T) {
	files, branches, commits, spacer := SidebarHeights(28, 50, 50, 50)
	if files+branches+commits+spacer != 28 || files != 12 || branches != 8 || commits != 8 {
		t.Fatalf("tall rows = %d/%d/%d/%d, want 12/8/8/0", files, branches, commits, spacer)
	}

	files, branches, commits, spacer = SidebarHeights(28, 0, 0, 0)
	if files+branches+commits+spacer != 28 || files != 22 || branches != 3 || commits != 3 {
		t.Fatalf("empty rows = %d/%d/%d/%d, want 22/3/3/0", files, branches, commits, spacer)
	}
}
