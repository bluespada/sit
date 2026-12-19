package git

import "testing"

var benchStatus = "## main...origin/main [ahead 1, behind 2]\x00M  a.go\x00MM internal/app/app.go\x00?? docs/readme.md\x00R  new.go\x00old.go\x00"

func BenchmarkParseStatus(b *testing.B) {
	for b.Loop() {
		_ = parseStatus(benchStatus)
	}
}

func BenchmarkParseBranches(b *testing.B) {
	out := "*\x00main\n \x00dev\n \x00feature/test\n"
	for b.Loop() {
		_ = parseBranches(out)
	}
}

func BenchmarkParseLog(b *testing.B) {
	out := "abc1234\x00fix parser\ndef5678\x00add tests\n"
	for b.Loop() {
		_ = parseLog(out)
	}
}
