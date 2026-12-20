package components

import (
	"fmt"
	"strconv"
	"strings"
)

type patchHunk struct {
	oldStart int
	newStart int
	suffix   string
	lines    []patchLine
}

type patchLine struct {
	prefix byte
	text   string
	src    int
}

type patchFile struct {
	path   string
	header []string
	hunks  []*patchHunk
}

func BuildStagePatch(lines []DiffLine, picks map[int]bool) (string, bool) {
	files := collectPatchFiles(lines)
	var out strings.Builder
	wrote := false
	for _, file := range files {
		if len(file.header) == 0 {
			continue
		}
		var body strings.Builder
		for _, hunk := range file.hunks {
			text, ok := buildHunk(hunk, picks)
			if !ok {
				continue
			}
			body.WriteString(text)
			wrote = true
		}
		if body.Len() == 0 {
			continue
		}
		for _, line := range file.header {
			out.WriteString(line)
			out.WriteByte('\n')
		}
		out.WriteString(body.String())
	}
	if !wrote {
		return "", false
	}
	return out.String(), true
}

func collectPatchFiles(lines []DiffLine) []*patchFile {
	var files []*patchFile
	var current *patchFile
	var hunk *patchHunk
	for i, line := range lines {
		text := line.Text()
		switch {
		case strings.HasPrefix(text, "diff --git "):
			current = &patchFile{path: line.Path, header: []string{text}}
			files = append(files, current)
			hunk = nil
		case current == nil:
		case line.Kind == lineHunk:
			oldStart, newStart, suffix := parsePatchHunkHeader(text)
			hunk = &patchHunk{oldStart: oldStart, newStart: newStart, suffix: suffix}
			current.hunks = append(current.hunks, hunk)
		case hunk == nil:
			current.header = append(current.header, text)
		case line.Kind == lineAdd || line.Kind == lineDel || line.Kind == lineCtx:
			hunk.lines = append(hunk.lines, patchLine{prefix: text[0], text: text[1:], src: i})
		default:
			hunk.lines = append(hunk.lines, patchLine{text: text, src: i})
		}
	}
	return files
}

func buildHunk(hunk *patchHunk, picks map[int]bool) (string, bool) {
	var kept []patchLine
	keptChange := false
	oldCount, newCount := 0, 0
	oldStart, newStart := hunk.oldStart, hunk.newStart
	started := false
	prevKept := false
	for _, line := range hunk.lines {
		include := true
		switch line.prefix {
		case '+', '-':
			include = picks[line.src]
		case 0:
			include = prevKept
		}
		if !include {
			if !started {
				if line.prefix == '-' {
					oldStart++
				}
				if line.prefix == '+' {
					newStart++
				}
			}
			prevKept = false
			continue
		}
		started = true
		prevKept = true
		switch line.prefix {
		case '+':
			newCount++
			keptChange = true
		case '-':
			oldCount++
			keptChange = true
		case ' ':
			oldCount++
			newCount++
		}
		kept = append(kept, line)
	}
	if !keptChange {
		return "", false
	}
	var b strings.Builder
	fmt.Fprintf(&b, "@@ -%d,%d +%d,%d @@%s\n", oldStart, oldCount, newStart, newCount, hunk.suffix)
	for _, line := range kept {
		if line.prefix == 0 {
			b.WriteString(line.text)
			b.WriteByte('\n')
			continue
		}
		b.WriteByte(line.prefix)
		b.WriteString(line.text)
		b.WriteByte('\n')
	}
	return b.String(), true
}

func parsePatchHunkHeader(text string) (oldStart, newStart int, suffix string) {
	rest := strings.TrimPrefix(text, "@@ -")
	oldPart, rest, _ := strings.Cut(rest, " ")
	newPart, rest, ok := strings.Cut(rest, " @@")
	if !ok {
		return 0, 0, ""
	}
	oldStart = leadingNumber(oldPart)
	newStart = leadingNumber(strings.TrimPrefix(newPart, "+"))
	return oldStart, newStart, rest
}

func leadingNumber(part string) int {
	digits, _, _ := strings.Cut(part, ",")
	n, _ := strconv.Atoi(digits)
	return n
}
