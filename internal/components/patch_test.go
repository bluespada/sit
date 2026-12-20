package components

import (
	"strings"
	"testing"
)

const patchSource = "diff --git a/x.go b/x.go\n" +
	"index 1111111..2222222 100644\n" +
	"--- a/x.go\n" +
	"+++ b/x.go\n" +
	"@@ -1,2 +1,4 @@ func main()\n" +
	" a\n" +
	"+one\n" +
	"+two\n" +
	" b\n"

func TestBuildStagePatchShouldKeepContextAndRecomputeCounts(t *testing.T) {
	lines := HighlightDiff(patchSource, "x.go")

	patch, ok := BuildStagePatch(lines, map[int]bool{7: true})

	if !ok {
		t.Fatal("expected a patch for the selected line")
	}
	want := "diff --git a/x.go b/x.go\n" +
		"index 1111111..2222222 100644\n" +
		"--- a/x.go\n" +
		"+++ b/x.go\n" +
		"@@ -1,2 +1,3 @@ func main()\n" +
		" a\n" +
		"+two\n" +
		" b\n"
	if patch != want {
		t.Fatalf("patch =\n%s\nwant:\n%s", patch, want)
	}
}

func TestBuildStagePatchShouldStageBothLinesWhenBothPicked(t *testing.T) {
	lines := HighlightDiff(patchSource, "x.go")

	patch, ok := BuildStagePatch(lines, map[int]bool{6: true, 7: true})

	if !ok {
		t.Fatal("expected a patch for the picked lines")
	}
	if patch != patchSource {
		t.Fatalf("patch =\n%s\nwant full hunk source", patch)
	}
}

func TestBuildStagePatchShouldAdjustStartAfterDroppedLeadingLines(t *testing.T) {
	source := "diff --git a/x.go b/x.go\n" +
		"@@ -1,1 +1,3 @@\n" +
		"+first\n" +
		"+second\n" +
		" end\n"
	lines := HighlightDiff(source, "x.go")

	patch, ok := BuildStagePatch(lines, map[int]bool{3: true})

	if !ok {
		t.Fatal("expected a patch for +second")
	}
	want := "diff --git a/x.go b/x.go\n" +
		"@@ -1,1 +2,2 @@\n" +
		"+second\n" +
		" end\n"
	if patch != want {
		t.Fatalf("patch =\n%s\nwant:\n%s", patch, want)
	}
}

func TestBuildStagePatchShouldHandleDeletedLines(t *testing.T) {
	source := "diff --git a/x.go b/x.go\n" +
		"@@ -1,3 +1,2 @@\n" +
		" a\n" +
		"-gone\n" +
		" b\n"
	lines := HighlightDiff(source, "x.go")

	patch, ok := BuildStagePatch(lines, map[int]bool{3: true})

	if !ok {
		t.Fatal("expected a patch for -gone")
	}
	want := "diff --git a/x.go b/x.go\n" +
		"@@ -1,3 +1,2 @@\n" +
		" a\n" +
		"-gone\n" +
		" b\n"
	if patch != want {
		t.Fatalf("patch =\n%s\nwant:\n%s", patch, want)
	}
}

func TestBuildStagePatchShouldSkipUnpickedHunks(t *testing.T) {
	source := "diff --git a/x.go b/x.go\n" +
		"@@ -1,1 +1,2 @@\n" +
		"+one\n" +
		" end\n" +
		"@@ -10,1 +11,2 @@\n" +
		"+two\n" +
		" tail\n"
	lines := HighlightDiff(source, "x.go")

	patch, ok := BuildStagePatch(lines, map[int]bool{5: true})

	if !ok {
		t.Fatal("expected a patch for the second hunk")
	}
	if strings.Contains(patch, "+one") {
		t.Fatalf("patch includes unpicked hunk:\n%s", patch)
	}
	want := "diff --git a/x.go b/x.go\n" +
		"@@ -10,1 +11,2 @@\n" +
		"+two\n" +
		" tail\n"
	if patch != want {
		t.Fatalf("patch =\n%s\nwant:\n%s", patch, want)
	}
}

func TestBuildStagePatchShouldRejectNothingPicked(t *testing.T) {
	lines := HighlightDiff(patchSource, "x.go")

	if patch, ok := BuildStagePatch(lines, map[int]bool{}); ok || patch != "" {
		t.Fatalf("patch = %q/%v, want none", patch, ok)
	}
}

func TestBuildStagePatchShouldRejectDiffWithoutFileHeader(t *testing.T) {
	lines := HighlightDiff("+a\n+b\n", "")

	if patch, ok := BuildStagePatch(lines, map[int]bool{0: true}); ok || patch != "" {
		t.Fatalf("patch = %q/%v, want none for headerless diff", patch, ok)
	}
}
