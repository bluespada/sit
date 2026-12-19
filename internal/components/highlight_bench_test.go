package components

import "testing"

var benchDiff = "diff --git a/x.go b/x.go\nindex 1111111..2222222 100644\n--- a/x.go\n+++ b/x.go\n@@ -1,6 +1,8 @@\n package main\n \n import (\n-\t\"fmt\"\n+\t\"errors\"\n+\t\"fmt\"\n )\n \n func main() {\n-\tfmt.Println(\"hi\")\n+\tif err := errors.New(\"x\"); err != nil {\n+\t\tfmt.Println(err)\n+\t}\n }\n"

func BenchmarkHighlightDiff(b *testing.B) {
	for b.Loop() {
		_ = HighlightDiff(benchDiff, "x.go")
	}
}

func BenchmarkHighlightDiffCommit(b *testing.B) {
	text := "commit abc1234\n" + benchDiff
	for b.Loop() {
		_ = HighlightDiff(text, "")
	}
}

func BenchmarkWrapLines(b *testing.B) {
	lines := HighlightDiff(benchDiff, "x.go")
	for b.Loop() {
		_ = WrapLines(lines, 24)
	}
}
