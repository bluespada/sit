package app

import (
	"fmt"
	"strings"
	"testing"

	"github.com/bluespada/ranch"
	"github.com/bluespada/sit/internal/rentest"
	"github.com/bluespada/sit/internal/review"
)

func numberedDiff(n int) string {
	var b strings.Builder
	fmt.Fprintf(&b, "diff --git a/a.go b/a.go\n@@ -1,%d +1,%d @@\n", n, n)
	for i := 1; i <= n; i++ {
		fmt.Fprintf(&b, "+line %d\n", i)
	}
	return b.String()
}

func TestReviewPageMotionsShouldMoveCursorByViewport(t *testing.T) {
	repo := newFakeRepo()
	repo.diffText = numberedDiff(80)
	app := mustNewApp(t, repo)
	press(t, app, 'r', ranch.ModShift)
	first := app.preview.CursorLine()
	rows := app.preview.VisibleRows()
	if first != 2 {
		t.Fatalf("first cursor = %d, want 2", first)
	}
	press(t, app, 'd', ranch.ModCtrl)
	if got, want := app.preview.CursorLine(), first+max(rows/2, 1); got != want {
		t.Fatalf("ctrl+d cursor = %d, want %d", got, want)
	}
	press(t, app, 'u', ranch.ModCtrl)
	if got := app.preview.CursorLine(); got != first {
		t.Fatalf("ctrl+u cursor = %d, want %d", got, first)
	}
	press(t, app, 'f', ranch.ModCtrl)
	if got, want := app.preview.CursorLine(), first+rows; got != want {
		t.Fatalf("ctrl+f cursor = %d, want %d", got, want)
	}
	press(t, app, 'b', ranch.ModCtrl)
	if got := app.preview.CursorLine(); got != first {
		t.Fatalf("ctrl+b cursor = %d, want %d", got, first)
	}
}

func TestReviewViewportKeysShouldJumpAndPlace(t *testing.T) {
	repo := newFakeRepo()
	repo.diffText = numberedDiff(80)
	app := mustNewApp(t, repo)
	press(t, app, 'r', ranch.ModShift)
	press(t, app, 'G', ranch.ModShift)
	top := app.preview.ViewportLine(0)
	press(t, app, 'H', ranch.ModShift)
	if got := app.preview.CursorLine(); got != top {
		t.Fatalf("H cursor = %d, want viewport top %d", got, top)
	}
	mid := app.preview.ViewportLine(1)
	press(t, app, 'M', ranch.ModShift)
	if got := app.preview.CursorLine(); got != mid {
		t.Fatalf("M cursor = %d, want viewport middle %d", got, mid)
	}
	bottom := app.preview.ViewportLine(2)
	press(t, app, 'L', ranch.ModShift)
	if got := app.preview.CursorLine(); got != bottom {
		t.Fatalf("L cursor = %d, want viewport bottom %d", got, bottom)
	}

	press(t, app, 'g')
	press(t, app, 'g')
	press(t, app, 'd', ranch.ModCtrl)
	press(t, app, 'd', ranch.ModCtrl)
	press(t, app, 'z')
	press(t, app, 'z')
	if got, want := app.preview.CursorLine(), app.preview.ViewportLine(1); got != want {
		t.Fatalf("zz cursor = %d, want middle row %d", got, want)
	}
	press(t, app, 'z')
	press(t, app, 't')
	if got, want := app.preview.CursorLine(), app.preview.ViewportLine(0); got != want {
		t.Fatalf("zt cursor = %d, want top row %d", got, want)
	}
	press(t, app, 'z')
	press(t, app, 'b')
	if got, want := app.preview.CursorLine(), app.preview.ViewportLine(2); got != want {
		t.Fatalf("zb cursor = %d, want bottom row %d", got, want)
	}
}

func TestReviewBracketMotionsShouldJumpHunksAndComments(t *testing.T) {
	repo := newFakeRepo()
	repo.diffText = "diff --git a/a.go b/a.go\n@@ -1,2 +1,2 @@\n a\n+b\n@@ -10,2 +10,2 @@\n c\n+d\n"
	app := mustNewApp(t, repo)
	press(t, app, 'r', ranch.ModShift)
	press(t, app, ']')
	press(t, app, 'h')
	if got := app.preview.CursorLine(); got != 5 {
		t.Fatalf("]h cursor = %d, want first line of the second hunk (5)", got)
	}
	press(t, app, '[')
	press(t, app, 'h')
	if got := app.preview.CursorLine(); got != 2 {
		t.Fatalf("[h cursor = %d, want first line of the first hunk (2)", got)
	}

	repo = newFakeRepo()
	repo.diffText = lineStageDiff
	app = mustNewApp(t, repo)
	app.review = &review.Review{
		Repo: "sit",
		Comments: []review.Comment{
			{ID: 1, Path: "a.go", Side: 'R', Line: 2, End: 2, Severity: review.Minor, Status: review.Open, Body: "one"},
			{ID: 2, Path: "a.go", Side: 'R', Line: 3, End: 3, Severity: review.Minor, Status: review.Open, Body: "two"},
		},
	}
	press(t, app, 'r', ranch.ModShift)
	press(t, app, ']')
	press(t, app, 'c')
	lines := app.preview.Lines()
	if cur := app.preview.CursorLine(); lines[cur].New != 2 {
		t.Fatalf("]c cursor line = %+v, want anchor line 2", lines[cur])
	}
	press(t, app, ']')
	press(t, app, 'c')
	if cur := app.preview.CursorLine(); lines[cur].New != 3 {
		t.Fatalf("]c cursor line = %+v, want anchor line 3", lines[cur])
	}
	press(t, app, '[')
	press(t, app, 'c')
	if cur := app.preview.CursorLine(); lines[cur].New != 2 {
		t.Fatalf("[c cursor line = %+v, want anchor line 2", lines[cur])
	}
}

func TestReviewSearchShouldJumpAndRepeat(t *testing.T) {
	repo := newFakeRepo()
	repo.diffText = "diff --git a/a.go b/a.go\n@@ -1,3 +1,3 @@\n+alpha one\n+beta two\n+alpha three\n"
	app := mustNewApp(t, repo)
	h := rentest.Render(t, app, rentest.Size{Width: 120, Height: 30})
	defer h.Close()

	h.Key('R')
	h.Key('/')
	waitText(t, h, "Search diff")
	h.Type("alpha")
	h.Key(ranch.KeyEnter)
	waitUntil(t, h, func() bool {
		return app.preview.CursorLine() == 4
	}, "search jumps to the next match")
	h.Key('n')
	waitUntil(t, h, func() bool {
		return app.preview.CursorLine() == 2
	}, "n wraps to the first match")
	h.Key('N')
	waitUntil(t, h, func() bool {
		return app.preview.CursorLine() == 4
	}, "N goes back to the last match")
}

func TestReviewUndoRedoShouldRestoreComments(t *testing.T) {
	repo := newFakeRepo()
	repo.diffText = lineStageDiff
	repo.gitDir = t.TempDir()
	app := mustNewApp(t, repo)
	app.review = &review.Review{
		Repo: "sit",
		Comments: []review.Comment{{
			ID: 1, Path: "a.go", Side: 'R', Line: 2, End: 2, Severity: review.Minor, Status: review.Open, Body: "x",
		}},
	}
	app.saveReview()
	press(t, app, 'r', ranch.ModShift)
	press(t, app, 'j')
	before := app.review.Comments[0].Severity
	press(t, app, 't')
	after := app.review.Comments[0].Severity
	if after == before {
		t.Fatal("severity did not change")
	}
	press(t, app, 'u')
	if got := app.review.Comments[0].Severity; got != before {
		t.Fatalf("undo severity = %s, want %s", got, before)
	}
	press(t, app, 'r', ranch.ModCtrl)
	if got := app.review.Comments[0].Severity; got != after {
		t.Fatalf("redo severity = %s, want %s", got, after)
	}
	press(t, app, 'x')
	if len(app.review.Comments) != 0 {
		t.Fatalf("comments = %+v, want deleted", app.review.Comments)
	}
	press(t, app, 'u')
	if len(app.review.Comments) != 1 {
		t.Fatalf("comments = %+v, want restored", app.review.Comments)
	}
}

func TestReviewSelectionShouldSwapAndReselect(t *testing.T) {
	repo := newFakeRepo()
	repo.diffText = lineStageDiff
	app := mustNewApp(t, repo)
	press(t, app, 'r', ranch.ModShift)
	press(t, app, 'j')
	press(t, app, 'v')
	press(t, app, 'j')
	if got := len(app.preview.PickedLines()); got != 2 {
		t.Fatalf("picked = %d, want 2", got)
	}
	press(t, app, 'o')
	if got := app.preview.CursorLine(); got != 3 {
		t.Fatalf("o cursor = %d, want the old anchor line 3", got)
	}
	press(t, app, 'v')
	if got := len(app.preview.PickedLines()); got != 0 {
		t.Fatalf("picked after clearing = %d, want 0", got)
	}
	press(t, app, 'g')
	press(t, app, 'v')
	if got := len(app.preview.PickedLines()); got != 2 {
		t.Fatalf("gv picked = %d, want 2", got)
	}
	if got := app.preview.CursorLine(); got != 3 {
		t.Fatalf("gv cursor = %d, want 3", got)
	}
}

func TestReviewMarksAndJumpList(t *testing.T) {
	repo := newFakeRepo()
	repo.diffText = lineStageDiff
	app := mustNewApp(t, repo)
	press(t, app, 'r', ranch.ModShift)
	press(t, app, 'j')
	press(t, app, 'm')
	press(t, app, 'a')
	press(t, app, 'j')
	press(t, app, 'j')
	if got := app.preview.CursorLine(); got != 5 {
		t.Fatalf("cursor = %d, want 5", got)
	}
	press(t, app, '\'')
	press(t, app, 'a')
	if got := app.preview.CursorLine(); got != 3 {
		t.Fatalf("mark jump cursor = %d, want 3", got)
	}
	press(t, app, '\'')
	press(t, app, '\'')
	if got := app.preview.CursorLine(); got != 5 {
		t.Fatalf("previous position cursor = %d, want 5", got)
	}

	press(t, app, 'G', ranch.ModShift)
	if got := app.preview.CursorLine(); got != 5 {
		t.Fatalf("G cursor = %d, want 5", got)
	}
	press(t, app, 'g')
	press(t, app, 'g')
	press(t, app, 'G', ranch.ModShift)
	press(t, app, 'o', ranch.ModCtrl)
	if got := app.preview.CursorLine(); got != 2 {
		t.Fatalf("ctrl+o cursor = %d, want 2", got)
	}
	press(t, app, 'i', ranch.ModCtrl)
	if got := app.preview.CursorLine(); got != 5 {
		t.Fatalf("ctrl+i cursor = %d, want 5", got)
	}
}
