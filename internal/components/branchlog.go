package components

import (
	"hash/fnv"
	"strings"

	"github.com/bluespada/ranch"
	textstyle "github.com/bluespada/ranch/pkg/style"
	"github.com/bluespada/sit/internal/util/git"
)

var refPillPalette = []string{"#89B4FA", "#F5C2E7", "#A6E3A1", "#CBA6F7", "#FAB387", "#94E2D5", "#F9E2AF"}

func refPillColor(name string) string {
	hash := fnv.New32a()
	_, _ = hash.Write([]byte(name))
	return refPillPalette[int(hash.Sum32())%len(refPillPalette)]
}

func refPillSpans(refs string) []Span {
	if strings.TrimSpace(refs) == "" {
		return nil
	}
	spans := make([]Span, 0, 12)
	for _, ref := range strings.Split(refs, ",") {
		ref = strings.TrimSpace(ref)
		if ref == "" {
			continue
		}
		label := ref
		if strings.HasPrefix(ref, "HEAD -> ") {
			label = strings.TrimPrefix(ref, "HEAD -> ")
		}
		hex := refPillColor(label)
		if strings.HasPrefix(ref, "tag: ") {
			hex = "#F9E2AF"
			label = strings.TrimPrefix(ref, "tag: ")
		}
		color := ranch.ColorHex(hex)
		spans = append(spans,
			Span{Text: "◖", Style: ranch.Style{Fg: color}},
			Span{Text: " " + label + " ", Style: ranch.Style{Fg: ranch.ColorHex(footerBackground), Bg: color, Attrs: textstyle.Bold}},
			Span{Text: "◗", Style: ranch.Style{Fg: color}},
			Span{Text: " "},
		)
	}
	if len(spans) > 0 {
		spans = spans[:len(spans)-1]
	}
	return spans
}

func logGraphSpans(cells []graphCell, maxLanes int) []Span {
	spans := make([]Span, 0, maxLanes*2)
	for j := 0; j < maxLanes; j++ {
		if j >= len(cells) {
			spans = append(spans, Span{Text: "  "})
			continue
		}
		cell := cells[j]
		if cell.edges == (graphEdges{}) && !cell.node {
			spans = append(spans, Span{Text: "  "})
			continue
		}
		hex := graphLaneColors[j%len(graphLaneColors)]
		first, second := cell.chars()
		spans = append(spans,
			Span{Text: first, Style: ranch.Style{Fg: ranch.ColorHex(hex), Attrs: textstyle.Bold}},
			Span{Text: second, Style: ranch.Style{Fg: ranch.ColorHex(hex), Attrs: textstyle.Bold}},
		)
	}
	return spans
}

func shortHash(hash string) string {
	if len(hash) > 7 {
		return hash[:7]
	}
	return hash
}

func spansWidth(spans []Span) int {
	width := 0
	for _, span := range spans {
		width += ranch.StringWidth(span.Text)
	}
	return width
}

func padSpans(spans []Span, width int) []Span {
	if gap := width - spansWidth(spans); gap > 0 {
		return append(spans, Span{Text: strings.Repeat(" ", gap)})
	}
	return spans
}

func HighlightBranchLog(entries []git.LogEntry, width int) []DiffLine {
	commits := make([]Commit, len(entries))
	for i, entry := range entries {
		commits[i] = Commit{Hash: entry.Hash, Parents: entry.Parents, Merge: len(entry.Parents) > 1, Subject: entry.Subject}
	}
	rows, maxLanes := buildGraph(commits)
	authorWidth, dateWidth := 0, 0
	for _, entry := range entries {
		authorWidth = max(authorWidth, ranch.StringWidth(entry.Author))
		dateWidth = max(dateWidth, ranch.StringWidth(entry.Date))
	}
	hashWidth := 7
	fixedRight := 2 + authorWidth + 2 + dateWidth + 2 + hashWidth
	leftLimit := max(width-fixedRight, 12)
	lines := make([]DiffLine, 0, len(entries))
	for i, entry := range entries {
		spans := logGraphSpans(rows[i], maxLanes)
		if pills := refPillSpans(entry.Refs); len(pills) > 0 {
			if spansWidth(spans)+2+spansWidth(pills)+1 <= leftLimit {
				spans = append(spans, Span{Text: " "})
				spans = append(spans, pills...)
				spans = append(spans, Span{Text: " "})
			}
		}
		budget := max(leftLimit-spansWidth(spans)-1, 0)
		spans = append(spans, Span{Text: truncateText(entry.Subject, budget), Style: ranch.Style{Fg: ranch.ColorHex(defaultFg)}})
		spans = padSpans(spans, leftLimit)
		spans = append(spans,
			Span{Text: "  "},
			Span{Text: entry.Author, Style: ranch.Style{Fg: ranch.ColorHex(headerDim)}},
		)
		spans = padSpans(spans, leftLimit+2+authorWidth)
		spans = append(spans,
			Span{Text: "  "},
			Span{Text: entry.Date, Style: ranch.Style{Fg: ranch.ColorHex(headerDim)}},
		)
		spans = padSpans(spans, leftLimit+2+authorWidth+2+dateWidth)
		spans = append(spans,
			Span{Text: "  "},
			Span{Text: shortHash(entry.Hash), Style: ranch.Style{Fg: ranch.ColorHex(hashColor)}},
		)
		lines = append(lines, DiffLine{Spans: spans, Kind: linePlain, NoGutter: true})
	}
	return lines
}
