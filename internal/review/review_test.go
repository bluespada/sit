package review

import (
	"errors"
	"strings"
	"testing"
)

const sample = "sit-review\t1\n" +
	"repo\tgithub.com/bluespada/sit\n" +
	"head\t17960e0\n" +
	"verdict\trequest-changes\n" +
	"\n" +
	"id\tparent\tpath\tside\tline\tcol\tend\tsev\tstatus\tbody\n" +
	"1\t\tinternal/app/app.go\tR\t42\t\t44\tblocker\topen\tcancel the timer\\notherwise the worker leaks\n" +
	"2\t1\tinternal/app/app.go\tR\t42\t\t\tminor\tresolved\tfixed in d3ac32f\n"

func TestParseShouldReadHeaderAndRows(t *testing.T) {
	got, err := Parse(sample)

	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if got.Repo != "github.com/bluespada/sit" || got.Head != "17960e0" || got.Verdict != "request-changes" {
		t.Fatalf("header = %+v", got)
	}
	if len(got.Comments) != 2 {
		t.Fatalf("comments = %d, want 2", len(got.Comments))
	}
	first := got.Comments[0]
	if first.ID != 1 || first.Path != "internal/app/app.go" || first.Side != 'R' || first.Line != 42 || first.End != 44 {
		t.Fatalf("first = %+v", first)
	}
	if first.Severity != Blocker || first.Status != Open || first.Body != "cancel the timer\notherwise the worker leaks" {
		t.Fatalf("first details = %+v", first)
	}
	second := got.Comments[1]
	if second.Parent != 1 || second.Severity != Minor || second.Status != Resolved {
		t.Fatalf("second = %+v", second)
	}
}

func TestParseShouldRejectMalformedInput(t *testing.T) {
	cases := map[string]string{
		"wrong magic":  "sit-review\t2\n",
		"bad header":   "sit-review\t1\nnot-a-header-row\n",
		"short row":    "sit-review\t1\n\nid\tparent\tpath\tside\tline\tcol\tend\tsev\tstatus\tbody\n1\n",
		"bad side":     "sit-review\t1\n\nid\tparent\tpath\tside\tline\tcol\tend\tsev\tstatus\tbody\n1\t\tx\tX\t1\t\t\tminor\topen\tbody\n",
		"bad severity": "sit-review\t1\n\nid\tparent\tpath\tside\tline\tcol\tend\tsev\tstatus\tbody\n1\t\tx\tR\t1\t\t\thuge\topen\tbody\n",
		"bad status":   "sit-review\t1\n\nid\tparent\tpath\tside\tline\tcol\tend\tsev\tstatus\tbody\n1\t\tx\tR\t1\t\t\tminor\tdone\tbody\n",
	}
	for name, data := range cases {
		if _, err := Parse(data); !errors.Is(err, ErrFormat) {
			t.Fatalf("%s: err = %v, want ErrFormat", name, err)
		}
	}
}

func TestWriteShouldRoundTrip(t *testing.T) {
	r := &Review{Repo: "demo", Head: "abc1234", Verdict: "comment", Comments: []Comment{
		{ID: 1, Path: "a.go", Side: 'R', Line: 7, Severity: Blocker, Status: Open, Body: "line one\nline two\twith tab\\slash"},
		{ID: 2, Parent: 1, Path: "a.go", Side: 'L', Line: 7, Col: 3, End: 9, Severity: Nit, Status: Wontfix, Body: "reply"},
	}}

	got, err := Parse(r.Write())

	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if got.Repo != "demo" || got.Verdict != "comment" || len(got.Comments) != 2 {
		t.Fatalf("round trip = %+v", got)
	}
	if got.Comments[0].Body != r.Comments[0].Body {
		t.Fatalf("body = %q, want %q", got.Comments[0].Body, r.Comments[0].Body)
	}
	if got.Comments[1] != r.Comments[1] {
		t.Fatalf("reply = %+v, want %+v", got.Comments[1], r.Comments[1])
	}
}

func TestWriteShouldKeepOneRowPerComment(t *testing.T) {
	r := &Review{Comments: []Comment{{ID: 1, Path: "a.go", Side: 'R', Line: 1, Severity: Minor, Status: Open, Body: "a\nb\tc"}}}

	out := r.Write()

	bodyRows := 0
	for _, line := range strings.Split(out, "\n") {
		if strings.Contains(line, "a.go") {
			bodyRows++
		}
	}
	if bodyRows != 1 {
		t.Fatalf("comment rows = %d, want 1:\n%s", bodyRows, out)
	}
}

func TestAddShouldAssignNextIDAndDefaults(t *testing.T) {
	r := &Review{Comments: []Comment{{ID: 3}}}

	got := r.Add(Comment{Path: "a.go", Side: 'R', Line: 2, Body: "hi"})

	if got.ID != 4 || got.Severity != Minor || got.Status != Open {
		t.Fatalf("added = %+v, want id 4 minor open", got)
	}
}

func TestOpenBlockersShouldOnlyReportOpenBlockerSeverity(t *testing.T) {
	r := &Review{Comments: []Comment{
		{ID: 1, Severity: Blocker, Status: Open},
		{ID: 2, Severity: Blocker, Status: Resolved},
		{ID: 3, Severity: Major, Status: Open},
		{ID: 4, Severity: Blocker, Status: Wontfix},
	}}

	got := r.OpenBlockers()

	if len(got) != 1 || got[0].ID != 1 {
		t.Fatalf("blockers = %+v, want only id 1", got)
	}
}

func TestBlockersForShouldMatchPath(t *testing.T) {
	r := &Review{Comments: []Comment{
		{ID: 1, Path: "a.go", Severity: Blocker, Status: Open},
		{ID: 2, Path: "b.go", Severity: Blocker, Status: Open},
	}}

	got := r.BlockersFor("a.go")

	if len(got) != 1 || got[0].ID != 1 {
		t.Fatalf("blockers = %+v, want only a.go", got)
	}
}

func TestSummaryShouldCountBySeverityAndStatus(t *testing.T) {
	r := &Review{Comments: []Comment{
		{ID: 1, Severity: Blocker, Status: Open},
		{ID: 2, Severity: Blocker, Status: Resolved},
		{ID: 3, Severity: Nit, Status: Wontfix},
	}}

	got := r.Summary()

	if got.Total != 3 || got.BySeverity[Blocker] != 2 || got.BySeverity[Nit] != 1 || got.ByStatus[Open] != 1 || got.ByStatus[Resolved] != 1 || got.ByStatus[Wontfix] != 1 {
		t.Fatalf("summary = %+v", got)
	}
}

func TestCyclesShouldWrap(t *testing.T) {
	if got := NextSeverity(Nit); got != Blocker {
		t.Fatalf("NextSeverity(nit) = %q, want blocker", got)
	}
	if got := NextSeverity("unknown"); got != Minor {
		t.Fatalf("NextSeverity(unknown) = %q, want minor", got)
	}
	if got := NextStatus(Wontfix); got != Open {
		t.Fatalf("NextStatus(wontfix) = %q, want open", got)
	}
	if got := NextVerdict("request-changes"); got != "" {
		t.Fatalf("NextVerdict(request-changes) = %q, want empty", got)
	}
}

func TestBracketShouldRenderIndexReplyAndRange(t *testing.T) {
	got := Bracket(Comment{ID: 2, Parent: 1, Path: "internal/app/app.go", Side: 'L', Line: 42, Col: 1, End: 44, Severity: Blocker, Status: Open, Body: "a]b}c"})

	want := `[#2 -> 1 internal/app/app.go:42:1-44:1 L] review{blocker;open;a\]b\}c}`
	if got != want {
		t.Fatalf("bracket = %q, want %q", got, want)
	}
}

func TestBracketShouldJoinComments(t *testing.T) {
	r := &Review{Comments: []Comment{
		{ID: 1, Path: "a.go", Side: 'R', Line: 1, Severity: Nit, Status: Open, Body: "one"},
		{ID: 2, Path: "a.go", Side: 'R', Line: 2, Severity: Nit, Status: Open, Body: "two"},
	}}

	got := r.Bracket()

	if got != "[#1 a.go:1 R] review{nit;open;one}\n[#2 a.go:2 R] review{nit;open;two}" {
		t.Fatalf("bracket = %q", got)
	}
}
