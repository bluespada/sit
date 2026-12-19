package git

import (
	"errors"
	"testing"
)

func TestParseStatusMutantShouldHandleConflictEntries(t *testing.T) {
	out := "## main\x00UU conflict.go\x00"

	got := parseStatus(out)

	if len(got.Changes) != 2 {
		t.Fatalf("changes = %+v, want staged and unstaged conflict entries", got.Changes)
	}
	if got.Changes[0] != (Change{Path: "conflict.go", Code: 'U', Staged: true}) {
		t.Fatalf("staged = %+v, want U staged", got.Changes[0])
	}
	if got.Changes[1] != (Change{Path: "conflict.go", Code: 'U', Staged: false}) {
		t.Fatalf("unstaged = %+v, want U unstaged", got.Changes[1])
	}
}

func TestParseStatusMutantShouldIgnoreIgnoredEntries(t *testing.T) {
	out := "## main\x00!! build/sit\x00"

	got := parseStatus(out)

	if len(got.Changes) != 0 {
		t.Fatalf("changes = %+v, want ignored entry skipped", got.Changes)
	}
}

func TestParseStatusMutantShouldParseAheadOnlyHeader(t *testing.T) {
	out := "## dev...origin/dev [ahead 3]\x00"

	got := parseStatus(out)

	if got.Branch != "dev" || got.Upstream != "origin/dev" || got.Ahead != 3 || got.Behind != 0 {
		t.Fatalf("header = %+v, want dev/origin/dev ahead 3", got)
	}
}

func TestParseStatusMutantShouldParseBehindOnlyHeader(t *testing.T) {
	out := "## dev...origin/dev [behind 4]\x00"

	got := parseStatus(out)

	if got.Branch != "dev" || got.Upstream != "origin/dev" || got.Ahead != 0 || got.Behind != 4 {
		t.Fatalf("header = %+v, want dev/origin/dev behind 4", got)
	}
}

func TestParseHeaderMutantShouldHandleDetachedWithSpaces(t *testing.T) {
	var st Status

	parseHeader("HEAD (no branch)", &st)

	if !st.Detached || st.Branch != "" || st.Upstream != "" {
		t.Fatalf("status = %+v, want detached only", st)
	}
}

func TestParseLogMutantShouldSkipBlankLines(t *testing.T) {
	got := parseLog("abc\x00one\n\ndef\x00two\n")

	if len(got) != 2 || got[0].Hash != "abc" || got[1].Subject != "two" {
		t.Fatalf("commits = %+v, want two parsed commits", got)
	}
}

func TestHeadMutantShouldReturnErrorOnlyForNonUnbornFailures(t *testing.T) {
	runner := &Runner{root: "/repo", run: func(args ...string) (string, error) {
		return "", errors.New("permission denied")
	}}

	got, err := runner.Head()

	if err != nil || got != "" {
		t.Fatalf("Head = %q, %v; want empty and nil", got, err)
	}
}
