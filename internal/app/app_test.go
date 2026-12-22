package app

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/bluespada/ranch"
	"github.com/bluespada/sit/internal/components"
	"github.com/bluespada/sit/internal/rentest"
	"github.com/bluespada/sit/internal/review"
	"github.com/bluespada/sit/internal/state"
	"github.com/bluespada/sit/internal/util/git"
)

type fakeRepo struct {
	status       git.Status
	statusErr    error
	branches     []git.Branch
	commits      []git.Commit
	branchLog    string
	showOut      string
	imageData    string
	longDiff     bool
	actionErr    error
	calls        []string
	stashes      []git.Stash
	lastCommit   string
	patches      []string
	reverses     []bool
	conflicts    []string
	reflog       []git.ReflogEntry
	root         string
	gitDir       string
	diffText     string
	commitParent string
	head         string
	stashShow    string
	worktrees    []git.Worktree
}

func newFakeRepo() *fakeRepo {
	return &fakeRepo{
		status: git.Status{
			Branch:   "main",
			Upstream: "origin/main",
			Changes: []git.Change{
				{Path: "b.go", Code: 'M', Staged: false},
				{Path: "a.go", Code: 'M', Staged: true},
				{Path: "new.txt", Code: '?', Staged: false},
			},
		},
		branches: []git.Branch{{Name: "main", Current: true}, {Name: "dev"}},
		commits:  []git.Commit{{Hash: "c1", Subject: "first"}, {Hash: "c2", Subject: "second"}},
	}
}

func (f *fakeRepo) record(call string) { f.calls = append(f.calls, call) }

func (f *fakeRepo) hasCall(call string) bool {
	for _, got := range f.calls {
		if got == call {
			return true
		}
	}
	return false
}

func (f *fakeRepo) Status() (git.Status, error) {
	if f.statusErr != nil {
		return git.Status{}, f.statusErr
	}
	return f.status, nil
}

func (f *fakeRepo) Head() (string, error) {
	if f.head != "" {
		return f.head, nil
	}
	return "abc1234", nil
}

func (f *fakeRepo) Branches() ([]git.Branch, error) { return f.branches, nil }

func (f *fakeRepo) Worktrees() ([]git.Worktree, error) { return f.worktrees, nil }

func (f *fakeRepo) WorktreeAdd(path, branch string, create bool, base string) error {
	if base != "" {
		return f.recordAction(fmt.Sprintf("worktreeadd %s %s %t %s", path, branch, create, base))
	}
	return f.recordAction(fmt.Sprintf("worktreeadd %s %s %t", path, branch, create))
}

func (f *fakeRepo) WorktreeRemove(path string, force bool) error {
	return f.recordAction(fmt.Sprintf("worktreeremove %s %t", path, force))
}

func (f *fakeRepo) WorktreePrune() error { return f.recordAction("worktreeprune") }

func (f *fakeRepo) Log(limit int) ([]git.Commit, error) { return f.commits, nil }

func (f *fakeRepo) Diff(c git.Change) (string, error) {
	f.record("diff " + c.Path)
	if f.actionErr != nil {
		return "", f.actionErr
	}
	if f.diffText != "" {
		return f.diffText, nil
	}
	if f.longDiff {
		var b strings.Builder
		b.WriteString("l1 " + c.Path + "\n")
		for range 59 {
			b.WriteString("line\n")
		}
		return b.String(), nil
	}
	return "l1 " + c.Path + "\nl2\nl3\nl4", nil
}

func (f *fakeRepo) Show(hash string) (string, error) {
	f.record("show " + hash)
	if f.showOut != "" {
		return f.showOut, nil
	}
	return "show " + hash, nil
}

func (f *fakeRepo) BranchLog(name string) (string, error) {
	f.record("branchlog " + name)
	if f.branchLog != "" {
		return f.branchLog, nil
	}
	return "log " + name, nil
}

func (f *fakeRepo) BranchLogEntries(name string) ([]git.LogEntry, error) {
	f.record("branchlog " + name)
	return []git.LogEntry{{
		Hash:    "abc1234def",
		Parents: []string{"p1"},
		Refs:    "HEAD -> " + name,
		Author:  "Grace Hopper",
		Date:    "2026-08-01 18:54",
		Subject: "log " + name,
	}}, nil
}

func (f *fakeRepo) ReadImage(path string) (string, error) {
	f.record("readimage " + path)
	if f.imageData != "" {
		return f.imageData, nil
	}
	return "aGVsbG8=", nil
}

func (f *fakeRepo) Stage(path string) error {
	f.record("stage " + path)
	if f.actionErr != nil {
		return f.actionErr
	}
	for i := range f.status.Changes {
		if f.status.Changes[i].Path == path && !f.status.Changes[i].Staged {
			f.status.Changes[i].Staged = true
			if f.status.Changes[i].Code == '?' {
				f.status.Changes[i].Code = 'A'
			}
			break
		}
	}
	return nil
}

func (f *fakeRepo) Unstage(path string) error {
	f.record("unstage " + path)
	if f.actionErr != nil {
		return f.actionErr
	}
	for i := range f.status.Changes {
		if f.status.Changes[i].Path == path && f.status.Changes[i].Staged {
			f.status.Changes[i].Staged = false
			break
		}
	}
	return nil
}

func (f *fakeRepo) Commit(message string) error {
	f.record("commit " + message)
	if f.actionErr != nil {
		return f.actionErr
	}
	f.status.Changes = nil
	return nil
}

func (f *fakeRepo) Checkout(name string) error {
	f.record("checkout " + name)
	if f.actionErr != nil {
		return f.actionErr
	}
	for i := range f.branches {
		f.branches[i].Current = f.branches[i].Name == name
	}
	f.status.Branch = name
	return nil
}

func (f *fakeRepo) DiscardWorktree(path string) error {
	f.record("discardworktree " + path)
	if f.actionErr != nil {
		return f.actionErr
	}
	kept := f.status.Changes[:0]
	for _, c := range f.status.Changes {
		if c.Path == path && !c.Staged {
			continue
		}
		kept = append(kept, c)
	}
	f.status.Changes = kept
	return nil
}

func (f *fakeRepo) DiscardAll(path string) error {
	f.record("discardall " + path)
	if f.actionErr != nil {
		return f.actionErr
	}
	kept := f.status.Changes[:0]
	for _, c := range f.status.Changes {
		if c.Path == path {
			continue
		}
		kept = append(kept, c)
	}
	f.status.Changes = kept
	return nil
}

func (f *fakeRepo) DiscardUntracked(path string) error {
	f.record("discarduntracked " + path)
	if f.actionErr != nil {
		return f.actionErr
	}
	kept := f.status.Changes[:0]
	for _, c := range f.status.Changes {
		if c.Path == path && c.Code == '?' {
			continue
		}
		kept = append(kept, c)
	}
	f.status.Changes = kept
	return nil
}

func (f *fakeRepo) LogGraph(limit int) ([]git.Commit, error) { return f.Log(limit) }

func (f *fakeRepo) recordAction(call string) error {
	f.record(call)
	return f.actionErr
}

func (f *fakeRepo) CreateBranch(name string) error { return f.recordAction("create " + name) }
func (f *fakeRepo) CreateBranchAt(name, base string) error {
	return f.recordAction("createat " + name + " " + base)
}
func (f *fakeRepo) RenameBranch(old, name string) error {
	return f.recordAction("rename " + old + " " + name)
}
func (f *fakeRepo) DeleteBranch(name string) error { return f.recordAction("delete " + name) }
func (f *fakeRepo) Merge(name string) error        { return f.recordAction("merge " + name) }
func (f *fakeRepo) Fetch() error                   { return f.recordAction("fetch") }
func (f *fakeRepo) Pull() error                    { return f.recordAction("pull") }
func (f *fakeRepo) PullArgs(args ...string) error {
	return f.recordAction("pullargs " + strings.Join(args, " "))
}
func (f *fakeRepo) Push() error { return f.recordAction("push") }
func (f *fakeRepo) PushArgs(args ...string) error {
	return f.recordAction("pushargs " + strings.Join(args, " "))
}
func (f *fakeRepo) Root() string                 { return f.root }
func (f *fakeRepo) GitDir() (string, error)      { return f.gitDir, f.actionErr }
func (f *fakeRepo) Conflicts() ([]string, error) { return f.conflicts, f.actionErr }
func (f *fakeRepo) Reflog(limit int) ([]git.ReflogEntry, error) {
	return f.reflog, f.actionErr
}
func (f *fakeRepo) ResetSoft(hash string) error { return f.recordAction("resetsoft " + hash) }

func (f *fakeRepo) CommitParent(hash string) (string, error) {
	if f.actionErr != nil {
		return "", f.actionErr
	}
	if f.commitParent != "" {
		return f.commitParent, nil
	}
	return "parent000", nil
}

func (f *fakeRepo) StashList() ([]git.Stash, error) { return f.stashes, f.actionErr }

func (f *fakeRepo) StashPush(message string) error {
	if err := f.recordAction("stashpush " + message); err != nil {
		return err
	}
	f.stashes = append(f.stashes, git.Stash{Ref: "stash@{0}", Message: "WIP: " + message})
	return nil
}

func (f *fakeRepo) StashPop(ref string) error  { return f.recordAction("stashpop " + ref) }
func (f *fakeRepo) StashDrop(ref string) error { return f.recordAction("stashdrop " + ref) }
func (f *fakeRepo) StashApply(ref string) error {
	return f.recordAction("stashapply " + ref)
}
func (f *fakeRepo) StashShow(ref string) (string, error) {
	f.record("stashshow " + ref)
	if f.actionErr != nil {
		return "", f.actionErr
	}
	return f.stashShow, nil
}
func (f *fakeRepo) PushUpstream(branch string) error {
	return f.recordAction("pushupstream " + branch)
}
func (f *fakeRepo) Revert(hash string) error { return f.recordAction("revert " + hash) }
func (f *fakeRepo) Reset(hash, mode string) error {
	return f.recordAction("reset " + mode + " " + hash)
}
func (f *fakeRepo) ApplyWorktree(patch string, reverse bool) error {
	flag := "false"
	if reverse {
		flag = "true"
	}
	f.recordAction("applyworktree " + flag)
	f.patches = append(f.patches, patch)
	f.reverses = append(f.reverses, reverse)
	return f.actionErr
}

func (f *fakeRepo) LastCommitMessage() (string, error) {
	if f.actionErr != nil {
		return "", f.actionErr
	}
	return f.lastCommit, nil
}

func (f *fakeRepo) AmendCommit(message string) error { return f.recordAction("amend " + message) }

func (f *fakeRepo) ApplyCached(patch string, reverse bool) error {
	f.record("apply-cached")
	f.patches = append(f.patches, patch)
	f.reverses = append(f.reverses, reverse)
	return f.actionErr
}

func mustNewApp(t *testing.T, repo Repo) *App {
	t.Helper()
	app, err := New(repo, "demo")
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return app
}

func press(t *testing.T, app *App, code ranch.KeyCode, mods ...ranch.Mods) {
	t.Helper()
	var held ranch.Mods
	for _, m := range mods {
		held |= m
	}
	if !app.OnKey(ranch.Key{Code: code, Mods: held}) {
		t.Fatalf("key %q mods %v was not handled", code, held)
	}
}

func previewText(app *App) string {
	var b strings.Builder
	for _, line := range app.preview.Lines() {
		for _, span := range line.Spans {
			b.WriteString(span.Text)
		}
		b.WriteByte('\n')
	}
	return b.String()
}

func focusOf(app *App) state.Focus        { return app.layout.Focus.Get() }
func noticeOf(app *App) components.Notice { return app.footer.Notice() }
func widthOf(app *App) int                { return app.layout.SidebarWidth.Get() }

func TestNewShouldLoadComponentsAndPreview(t *testing.T) {
	app := mustNewApp(t, newFakeRepo())

	info := app.header.Info()
	if info.RepoName != "demo" || info.Branch != "main" || info.Head != "abc1234" {
		t.Fatalf("header = %+v, want demo/main/abc1234", info)
	}
	changes := app.files.Changes()
	if len(changes) != 3 || changes[0].Path != "a.go" || !changes[0].Staged {
		t.Fatalf("changes = %+v, want staged a.go first", changes)
	}
	if len(app.branches.Items()) != 2 || len(app.commits.Items()) != 2 {
		t.Fatalf("branches/commits = %d/%d, want 2/2", len(app.branches.Items()), len(app.commits.Items()))
	}
	if focusOf(app) != state.FocusFiles {
		t.Fatalf("focus = %v, want files", focusOf(app))
	}
	if widthOf(app) != state.DefaultSidebarWidth {
		t.Fatalf("sidebar width = %d, want default", widthOf(app))
	}
	if !strings.Contains(previewText(app), "l1 a.go") {
		t.Fatalf("preview = %q, want a.go diff", previewText(app))
	}
}

func TestNewShouldRecordLoadErrorInNotice(t *testing.T) {
	repo := newFakeRepo()
	repo.statusErr = errors.New("boom")

	app := mustNewApp(t, repo)

	notice := noticeOf(app)
	if !notice.Error || !strings.Contains(notice.Text, "boom") {
		t.Fatalf("notice = %+v, want boom error", notice)
	}
}

func TestMoveShouldUpdateCursorAndPreview(t *testing.T) {
	app := mustNewApp(t, newFakeRepo())

	press(t, app, 'j')
	if got := app.files.Cursor(); got != 1 {
		t.Fatalf("cursor = %d, want 1", got)
	}
	if !strings.Contains(previewText(app), "l1 b.go") {
		t.Fatalf("preview = %q, want b.go diff", previewText(app))
	}

	press(t, app, 'k')
	if got := app.files.Cursor(); got != 0 {
		t.Fatalf("cursor = %d after up, want 0", got)
	}
}

func TestMoveShouldClampAtListEnds(t *testing.T) {
	app := mustNewApp(t, newFakeRepo())

	press(t, app, 'k')
	if got := app.files.Cursor(); got != 0 {
		t.Fatalf("cursor = %d at top, want 0", got)
	}
	for range 5 {
		press(t, app, 'j')
	}
	if got := app.files.Cursor(); got != 2 {
		t.Fatalf("cursor = %d at bottom, want 2", got)
	}
}

func TestJumpShouldMoveToEnds(t *testing.T) {
	app := mustNewApp(t, newFakeRepo())

	press(t, app, ranch.KeyG, ranch.ModShift)
	if got := app.files.Cursor(); got != 2 {
		t.Fatalf("cursor = %d after end, want 2", got)
	}
	press(t, app, 'g')
	if got := app.files.Cursor(); got != 0 {
		t.Fatalf("cursor = %d after top, want 0", got)
	}
}

func TestTabShouldCycleFocusAndSwitchPreview(t *testing.T) {
	app := mustNewApp(t, newFakeRepo())

	press(t, app, ranch.KeyTab)
	if focusOf(app) != state.FocusBranches || !strings.Contains(previewText(app), "log main") {
		t.Fatalf("after tab focus=%v preview=%q", focusOf(app), previewText(app))
	}

	press(t, app, ranch.KeyTab)
	if focusOf(app) != state.FocusCommits || !strings.Contains(previewText(app), "show c1") {
		t.Fatalf("after second tab focus=%v preview=%q", focusOf(app), previewText(app))
	}

	press(t, app, ranch.KeyTab)
	if focusOf(app) != state.FocusFiles || !strings.Contains(previewText(app), "l1 a.go") {
		t.Fatalf("after third tab focus=%v preview=%q", focusOf(app), previewText(app))
	}
}

func TestShiftTabShouldGoToPreviousPanel(t *testing.T) {
	app := mustNewApp(t, newFakeRepo())

	press(t, app, ranch.KeyTab, ranch.ModShift)

	if got := focusOf(app); got != state.FocusCommits {
		t.Fatalf("focus = %v, want commits", got)
	}
}

func TestDigitShouldFocusPanelDirectly(t *testing.T) {
	app := mustNewApp(t, newFakeRepo())

	press(t, app, '3')

	if got := focusOf(app); got != state.FocusCommits {
		t.Fatalf("focus = %v, want commits", got)
	}
}

func TestSpaceShouldStageUnstagedFile(t *testing.T) {
	repo := newFakeRepo()
	app := mustNewApp(t, repo)
	press(t, app, 'j')

	press(t, app, ranch.KeySpace)

	if !repo.hasCall("stage b.go") {
		t.Fatalf("calls = %q, want stage b.go", repo.calls)
	}
	notice := noticeOf(app)
	if notice.Error || notice.Text != "staged b.go" {
		t.Fatalf("notice = %+v, want staged b.go", notice)
	}
	changes := app.files.Changes()
	if len(changes) != 3 || changes[0].Path != "b.go" || !changes[0].Staged {
		t.Fatalf("changes = %+v, want b.go first and staged", changes)
	}
}

func TestSpaceShouldUnstageStagedFile(t *testing.T) {
	repo := newFakeRepo()
	app := mustNewApp(t, repo)

	press(t, app, ranch.KeySpace)

	if !repo.hasCall("unstage a.go") {
		t.Fatalf("calls = %q, want unstage a.go", repo.calls)
	}
	if notice := noticeOf(app); notice.Error || notice.Text != "unstaged a.go" {
		t.Fatalf("notice = %+v, want unstaged a.go", notice)
	}
}

func TestToggleStageShouldShowErrorFromGit(t *testing.T) {
	repo := newFakeRepo()
	app := mustNewApp(t, repo)
	repo.actionErr = errors.New("index locked")

	press(t, app, ranch.KeySpace)

	notice := noticeOf(app)
	if !notice.Error || !strings.Contains(notice.Text, "index locked") {
		t.Fatalf("notice = %+v, want index locked", notice)
	}
}

func TestEnterOnBranchShouldCheckoutSelectedBranch(t *testing.T) {
	repo := newFakeRepo()
	app := mustNewApp(t, repo)
	press(t, app, '2')
	press(t, app, 'j')

	press(t, app, ranch.KeyEnter)
	press(t, app, ranch.KeyEnter)

	if !repo.hasCall("checkout dev") {
		t.Fatalf("calls = %q, want checkout dev", repo.calls)
	}
	notice := noticeOf(app)
	if notice.Error || notice.Text != "switched to dev" || app.header.Info().Branch != "dev" {
		t.Fatalf("notice=%+v branch=%q, want switched dev", notice, app.header.Info().Branch)
	}
}

func TestEnterOnCurrentBranchShouldNotCheckout(t *testing.T) {
	repo := newFakeRepo()
	app := mustNewApp(t, repo)
	press(t, app, '2')

	press(t, app, ranch.KeyEnter)
	press(t, app, ranch.KeyEnter)

	if repo.hasCall("checkout main") {
		t.Fatalf("calls = %q, want no checkout for current branch", repo.calls)
	}
	if notice := noticeOf(app); notice.Error || notice.Text != "already on main" {
		t.Fatalf("notice = %+v, want already on main", notice)
	}
}

func TestEnterOnFileShouldEnterReviewMode(t *testing.T) {
	repo := newFakeRepo()
	repo.diffText = lineStageDiff
	app := mustNewApp(t, repo)
	press(t, app, 'j')

	press(t, app, ranch.KeyEnter)

	if !app.reviewMode.Load() {
		t.Fatal("enter on a file should enter review mode")
	}
	for _, call := range repo.calls {
		if strings.HasPrefix(call, "stage ") {
			t.Fatalf("calls = %q, enter on a file should not stage", repo.calls)
		}
	}
}

func TestCommitShouldRefuseWhenNothingStaged(t *testing.T) {
	repo := newFakeRepo()
	repo.status.Changes = []git.Change{{Path: "b.go", Code: 'M'}}
	app := mustNewApp(t, repo)

	press(t, app, 'c')

	notice := noticeOf(app)
	if !notice.Error || !strings.Contains(notice.Text, "nothing staged") {
		t.Fatalf("notice=%+v, want refusal", notice)
	}
}

func TestCommitShouldOpenInputWhenChangesAreStaged(t *testing.T) {
	app := mustNewApp(t, newFakeRepo())
	h := rentest.Render(t, app, rentest.Size{Width: 100, Height: 30})
	defer h.Close()

	h.Key('c')

	if got := h.Text(); !strings.Contains(got, "Summary") || !strings.Contains(got, "Description") {
		t.Fatalf("commit popup not shown:\n%s", got)
	}
}

func TestCommitShouldRecordTitle(t *testing.T) {
	repo := newFakeRepo()
	app := mustNewApp(t, repo)
	h := rentest.Render(t, app, rentest.Size{Width: 100, Height: 30})
	defer h.Close()

	h.Key('c')
	waitText(t, h, "Summary")
	h.Type("feat: x")
	h.Key(ranch.KeyEnter)
	waitCall(t, h, repo, "commit feat: x")

	if notice := noticeOf(app); notice.Error || !strings.Contains(notice.Text, "committed: feat: x") {
		t.Fatalf("notice = %+v, want committed", notice)
	}
}

func TestCommitDraftShouldAppendDescription(t *testing.T) {
	repo := newFakeRepo()
	app := mustNewApp(t, repo)

	app.commitDraft(components.CommitDraft{Title: "feat: x", Description: "line one\nline two"})
	app.sync()

	if !repo.hasCall("commit feat: x\n\nline one\nline two") {
		t.Fatalf("calls = %q, want commit with description", repo.calls)
	}
}

func TestCommitShouldRejectEmptyTitle(t *testing.T) {
	repo := newFakeRepo()
	app := mustNewApp(t, repo)
	h := rentest.Render(t, app, rentest.Size{Width: 100, Height: 30})
	defer h.Close()

	h.Key('c')
	waitText(t, h, "Summary")
	h.Key(ranch.KeyEnter)
	waitText(t, h, "title is required")

	if got := h.Text(); !strings.Contains(got, "title is required") {
		t.Fatalf("empty title error not shown:\n%s", got)
	}
	for _, call := range repo.calls {
		if strings.HasPrefix(call, "commit ") {
			t.Fatalf("calls = %q, want no commit call", repo.calls)
		}
	}
}

func TestCommitShouldReportCommitFailure(t *testing.T) {
	repo := newFakeRepo()
	app := mustNewApp(t, repo)
	h := rentest.Render(t, app, rentest.Size{Width: 100, Height: 30})
	defer h.Close()
	repo.actionErr = errors.New("hook failed")

	h.Key('c')
	waitText(t, h, "Summary")
	h.Type("msg")
	h.Key(ranch.KeyEnter)
	waitText(t, h, "hook failed")

	notice := noticeOf(app)
	if !notice.Error || !strings.Contains(notice.Text, "hook failed") {
		t.Fatalf("notice = %+v, want hook failed", notice)
	}
}

func TestEscShouldCancelCommitPopup(t *testing.T) {
	repo := newFakeRepo()
	app := mustNewApp(t, repo)
	h := rentest.Render(t, app, rentest.Size{Width: 100, Height: 30})
	defer h.Close()

	h.Key('c')
	waitText(t, h, "Summary")
	h.Type("draft")
	h.Key(ranch.KeyEsc)
	time.Sleep(120 * time.Millisecond)
	if strings.Contains(h.Text(), "Summary") {
		t.Fatalf("commit popup should close on esc:\n%s", h.Text())
	}
	for _, call := range repo.calls {
		if strings.HasPrefix(call, "commit ") {
			t.Fatalf("calls = %q, cancel should not commit", repo.calls)
		}
	}
}

func TestRefreshShouldRecordStatusError(t *testing.T) {
	repo := newFakeRepo()
	app := mustNewApp(t, repo)
	repo.statusErr = errors.New("lost repo")

	press(t, app, 'r')

	notice := noticeOf(app)
	if !notice.Error || !strings.Contains(notice.Text, "lost repo") {
		t.Fatalf("notice = %+v, want lost repo", notice)
	}
}

func TestRefreshShouldClampCursorWhenListShrinks(t *testing.T) {
	repo := newFakeRepo()
	app := mustNewApp(t, repo)
	press(t, app, ranch.KeyG, ranch.ModShift)
	repo.status.Changes = []git.Change{{Path: "only.go", Code: 'M', Staged: false}}

	press(t, app, 'r')

	if got := app.files.Cursor(); got != 0 {
		t.Fatalf("cursor = %d, want clamped to 0", got)
	}
}

func TestScrollPreviewShouldClampToContent(t *testing.T) {
	repo := newFakeRepo()
	repo.longDiff = true
	app := mustNewApp(t, repo)

	press(t, app, ranch.KeyK, ranch.ModShift)
	if got := app.preview.Offset(); got != 0 {
		t.Fatalf("offset = %d at top, want 0", got)
	}

	press(t, app, ranch.KeyJ, ranch.ModShift)
	if got := app.preview.Offset(); got != 1 {
		t.Fatalf("offset = %d after down, want 1", got)
	}

	for range 100 {
		press(t, app, ranch.KeyJ, ranch.ModShift)
	}
	maxOffset := 60 - previewInnerForTest()
	if got := app.preview.Offset(); got != maxOffset {
		t.Fatalf("offset = %d at bottom, want %d", got, maxOffset)
	}
}

func previewInnerForTest() int { return max(bodyHeightForTest()-2, 1) }

func bodyHeightForTest() int { return max(30-3, 3) }

func TestResizeSidebarShouldClampWidth(t *testing.T) {
	app := mustNewApp(t, newFakeRepo())

	app.ResizeSidebar(500)
	if got := widthOf(app); got != state.MaxSidebarWidth {
		t.Fatalf("width = %d, want %d", got, state.MaxSidebarWidth)
	}
	app.ResizeSidebar(-500)
	if got := widthOf(app); got != state.MinSidebarWidth {
		t.Fatalf("width = %d, want %d", got, state.MinSidebarWidth)
	}
}

func TestBracketKeysShouldResizeSidebar(t *testing.T) {
	app := mustNewApp(t, newFakeRepo())

	press(t, app, ']')
	if got := widthOf(app); got != state.DefaultSidebarWidth+2 {
		t.Fatalf("width = %d, want +2", got)
	}
	press(t, app, '[')
	if got := widthOf(app); got != state.DefaultSidebarWidth {
		t.Fatalf("width = %d, want restored", got)
	}
}

func immediatePreview(app *App) {
	app.previewAfter = func(d time.Duration, fn func()) func() {
		fn()
		return func() {}
	}
}

func TestAsyncWorkerShouldApplyQueuedActions(t *testing.T) {
	app := mustNewApp(t, newFakeRepo())
	immediatePreview(app)
	app.EnableAsync()
	defer app.OnUnmount()

	press(t, app, 'j')
	app.sync()

	if got := app.files.Cursor(); got != 1 {
		t.Fatalf("cursor = %d, want 1", got)
	}
	if !strings.Contains(previewText(app), "l1 b.go") {
		t.Fatalf("preview = %q, want b.go diff", previewText(app))
	}
}

func TestAsyncWorkerShouldCoalescePreviewRequests(t *testing.T) {
	repo := newFakeRepo()
	app := mustNewApp(t, repo)
	immediatePreview(app)
	app.EnableAsync()
	defer app.OnUnmount()

	press(t, app, 'j')
	press(t, app, 'j')
	press(t, app, 'k')
	app.sync()

	if got := app.files.Cursor(); got != 1 {
		t.Fatalf("cursor = %d, want 1", got)
	}
	if !strings.Contains(previewText(app), "l1 b.go") {
		t.Fatalf("preview = %q, want final b.go diff", previewText(app))
	}
}

func TestPreviewDebounceShouldCancelSupersededRequests(t *testing.T) {
	repo := newFakeRepo()
	app := mustNewApp(t, repo)
	var pending []func()
	stops := 0
	app.previewAfter = func(d time.Duration, fn func()) func() {
		pending = append(pending, fn)
		return func() { stops++ }
	}
	app.EnableAsync()
	defer app.OnUnmount()

	press(t, app, 'j')
	press(t, app, 'j')

	if len(pending) != 2 {
		t.Fatalf("scheduled timers = %d, want 2", len(pending))
	}
	if stops != 1 {
		t.Fatalf("cancelled timers = %d, want 1", stops)
	}
	pending[len(pending)-1]()
	app.sync()

	if !strings.Contains(previewText(app), "l1 new.txt") {
		t.Fatalf("preview = %q, want final new.txt diff", previewText(app))
	}
	if repo.hasCall("diff b.go") {
		t.Fatalf("calls = %q, debounced intermediate selection should not fetch", repo.calls)
	}
}

func TestDiscardChoicesShouldOfferUnstageAndDiscardForStagedFile(t *testing.T) {
	repo := newFakeRepo()
	app := mustNewApp(t, repo)
	c, ok := app.files.Selected()
	if !ok {
		t.Fatal("no selected change")
	}

	choices := app.discardChoices(c)

	if len(choices) != 2 || choices[0].label != "Unstage (keep changes)" || choices[1].label != "Discard staged changes" {
		t.Fatalf("choices = %+v, want unstage and discard", choices)
	}
	choices[1].run()
	if !repo.hasCall("discardall a.go") {
		t.Fatalf("calls = %q, want discardall a.go", repo.calls)
	}
	if notice := noticeOf(app); notice.Text != "discarded a.go" || notice.Error {
		t.Fatalf("notice = %+v, want discarded a.go", notice)
	}
}

func TestDiscardChoicesShouldOfferDiscardForUnstagedFile(t *testing.T) {
	repo := newFakeRepo()
	app := mustNewApp(t, repo)
	press(t, app, 'j')
	c, _ := app.files.Selected()

	choices := app.discardChoices(c)

	if len(choices) != 1 || choices[0].label != "Discard unstaged changes" {
		t.Fatalf("choices = %+v, want discard unstaged", choices)
	}
	choices[0].run()
	if !repo.hasCall("discardworktree b.go") {
		t.Fatalf("calls = %q, want discardworktree b.go", repo.calls)
	}
}

func TestDiscardChoicesShouldOfferDeleteForUntrackedFile(t *testing.T) {
	repo := newFakeRepo()
	app := mustNewApp(t, repo)
	for {
		cur, ok := app.files.Selected()
		if ok && cur.Path == "new.txt" {
			break
		}
		press(t, app, 'j')
	}
	c, _ := app.files.Selected()

	choices := app.discardChoices(c)

	if len(choices) != 1 || choices[0].label != "Delete untracked file" {
		t.Fatalf("choices = %+v, want delete untracked", choices)
	}
	choices[0].run()
	if !repo.hasCall("discarduntracked new.txt") {
		t.Fatalf("calls = %q, want discarduntracked new.txt", repo.calls)
	}
	if notice := noticeOf(app); notice.Text != "deleted new.txt" {
		t.Fatalf("notice = %+v, want deleted new.txt", notice)
	}
}

func TestDiscardMenuShouldRunPickedOptionOnEnter(t *testing.T) {
	repo := newFakeRepo()
	app := mustNewApp(t, repo)
	h := rentest.Render(t, app, rentest.Size{Width: 100, Height: 30})
	defer h.Close()

	h.Key('d')
	h.Key('j')
	h.Key(ranch.KeyEnter)

	if !repo.hasCall("discardall a.go") {
		t.Fatalf("calls = %q, want discardall a.go from the second option", repo.calls)
	}
	if got := noticeOf(app); got.Error || got.Text != "discarded a.go" {
		t.Fatalf("notice = %+v, want discarded a.go", got)
	}
}

func TestDiscardMenuShouldCloseOnEscapeWithoutRunning(t *testing.T) {
	repo := newFakeRepo()
	app := mustNewApp(t, repo)
	h := rentest.Render(t, app, rentest.Size{Width: 100, Height: 30})
	defer h.Close()

	h.Key('d')
	if !strings.Contains(h.Text(), "Discard staged changes") {
		t.Fatalf("menu not shown:\n%s", h.Text())
	}
	h.Key('q')

	if strings.Contains(h.Text(), "Discard staged changes") {
		t.Fatalf("menu should close on q:\n%s", h.Text())
	}
	for _, call := range repo.calls {
		if strings.HasPrefix(call, "discard") {
			t.Fatalf("calls = %q, closing the menu should not run the selection", repo.calls)
		}
	}
}

func TestHelpModalShouldOpenAndCloseWithKeys(t *testing.T) {
	app := mustNewApp(t, newFakeRepo())
	h := rentest.Render(t, app, rentest.Size{Width: 100, Height: 30})
	defer h.Close()

	h.Key('?')
	if !strings.Contains(h.Text(), "Keybindings") {
		t.Fatalf("help not shown:\n%s", h.Text())
	}
	h.Key('?')
	if strings.Contains(h.Text(), "Keybindings") {
		t.Fatalf("help should close on ?:\n%s", h.Text())
	}
}

func TestFolderShouldPreviewCombinedDiffAndFileShouldPreviewOwnDiff(t *testing.T) {
	repo := newFakeRepo()
	repo.status.Changes = []git.Change{
		{Path: "internal/a.go", Code: '?', Staged: false},
		{Path: "internal/b.go", Code: '?', Staged: false},
	}
	app := mustNewApp(t, repo)

	if got := app.preview.Title(); got != "Folder · /" {
		t.Fatalf("initial title = %q, want root folder", got)
	}
	rootPreview := previewText(app)
	if !strings.Contains(rootPreview, "l1 internal/a.go") || !strings.Contains(rootPreview, "l1 internal/b.go") {
		t.Fatalf("root folder preview = %q, want both file diffs", rootPreview)
	}

	press(t, app, 'j')
	if got := app.preview.Title(); got != "Folder · internal/" {
		t.Fatalf("folder title = %q, want internal folder", got)
	}
	if !strings.Contains(previewText(app), "l1 internal/a.go") {
		t.Fatalf("folder preview = %q, want combined diff", previewText(app))
	}

	press(t, app, 'j')
	if got := app.preview.Title(); got != "Diff · internal/a.go" {
		t.Fatalf("file title = %q, want single file diff", got)
	}
	if got := previewText(app); strings.Contains(got, "internal/b.go") {
		t.Fatalf("file preview = %q, should not include sibling file", got)
	}
}

func TestImagePreviewShouldLoadImageBytes(t *testing.T) {
	repo := newFakeRepo()
	repo.status.Changes = []git.Change{{Path: "assets/pic.png", Code: '?', Staged: false}}
	repo.imageData = "iVBORw0KGgo="
	app := mustNewApp(t, repo)

	app.files.SelectVisible(2)
	app.selectFile()

	if got := app.preview.Image(); got != "iVBORw0KGgo=" {
		t.Fatalf("image = %q, want base64 payload", got)
	}
	if got := app.preview.Title(); got != "Diff · assets/pic.png" {
		t.Fatalf("title = %q, want diff title", got)
	}
	if !repo.hasCall("readimage assets/pic.png") {
		t.Fatalf("calls = %q, want readimage", repo.calls)
	}
}

func TestSingleImageFolderShouldPreviewImageElement(t *testing.T) {
	repo := newFakeRepo()
	repo.status.Changes = []git.Change{{Path: "assets/pic.png", Code: '?', Staged: false}}
	repo.imageData = "iVBORw0KGgo="
	app := mustNewApp(t, repo)

	app.files.SelectVisible(1)
	app.selectFile()

	if got := app.preview.Title(); got != "Folder · assets/" {
		t.Fatalf("title = %q, want assets folder", got)
	}
	if got := app.preview.Image(); got != "iVBORw0KGgo=" {
		t.Fatalf("image = %q, want base64 payload", got)
	}
}

func TestSidebarBorderDragShouldResizeSidebar(t *testing.T) {
	app := mustNewApp(t, newFakeRepo())
	h := rentest.Render(t, app, rentest.Size{Width: 160, Height: 30})
	defer h.Close()

	edge := state.DefaultSidebarWidth - 1
	h.Drag(rentest.Point{X: edge, Y: 10}, rentest.Point{X: edge + 10, Y: 10})

	if got := widthOf(app); got != state.DefaultSidebarWidth+10 {
		t.Fatalf("sidebar width = %d, want %d", got, state.DefaultSidebarWidth+10)
	}
}

func TestSidebarShouldHaveNoDividerColumn(t *testing.T) {
	app := mustNewApp(t, newFakeRepo())
	h := rentest.Render(t, app, rentest.Size{Width: 160, Height: 30})
	defer h.Close()

	row := strings.Split(h.Text(), "\n")[2]
	runes := []rune(row)
	if got := string(runes[state.DefaultSidebarWidth-1 : state.DefaultSidebarWidth+1]); got != "╮╭" {
		t.Fatalf("columns at the sidebar edge = %q, want adjacent panel borders", got)
	}
}

func TestAmendShouldPrefillLastMessageAndAmend(t *testing.T) {
	repo := newFakeRepo()
	repo.lastCommit = "old subject"
	app := mustNewApp(t, repo)
	h := rentest.Render(t, app, rentest.Size{Width: 100, Height: 30})
	defer h.Close()

	h.Key('A')
	waitText(t, h, "old subject")
	h.Key(ranch.KeyEnter)
	waitCall(t, h, repo, "amend old subject")
}

func TestMarkShouldStageAndUnstageMarkedFilesInOnePass(t *testing.T) {
	repo := newFakeRepo()
	app := mustNewApp(t, repo)

	press(t, app, 'x')
	press(t, app, 'j')
	press(t, app, 'x')
	press(t, app, ranch.KeySpace)

	if !repo.hasCall("unstage a.go") || !repo.hasCall("stage b.go") {
		t.Fatalf("calls = %q, want unstage a.go and stage b.go", repo.calls)
	}
	if app.files.HasMarks() {
		t.Fatal("marks should clear after the batch action")
	}
	if got := noticeOf(app).Text; got != "staged 1, unstaged 1 files" {
		t.Fatalf("notice = %q, want staged 1, unstaged 1 files", got)
	}
}

func TestMarkedDiscardMenuShouldDiscardMarkedChanges(t *testing.T) {
	repo := newFakeRepo()
	app := mustNewApp(t, repo)
	h := rentest.Render(t, app, rentest.Size{Width: 100, Height: 30})
	defer h.Close()

	h.Key('x')
	h.Key('j')
	h.Key('x')
	h.Key('d')
	h.Key(ranch.KeyEnter)

	if !repo.hasCall("discardall a.go") || !repo.hasCall("discardworktree b.go") {
		t.Fatalf("calls = %q, want discardall a.go and discardworktree b.go", repo.calls)
	}
}

func TestEscapeShouldClearMarks(t *testing.T) {
	app := mustNewApp(t, newFakeRepo())
	press(t, app, 'x')

	press(t, app, ranch.KeyEsc)

	if app.files.HasMarks() {
		t.Fatal("escape should clear marks")
	}
	if got := noticeOf(app).Text; got != "marks cleared" {
		t.Fatalf("notice = %q, want marks cleared", got)
	}
}

func TestEscapeShouldClearErrorNotice(t *testing.T) {
	app := mustNewApp(t, newFakeRepo())
	app.footer.SetNotice("boom", true)

	press(t, app, ranch.KeyEsc)

	if got := noticeOf(app); got.Text != "" || got.Error {
		t.Fatalf("notice = %+v, want cleared", got)
	}
}

func TestMarkedPreviewShouldCombineMarkedDiffs(t *testing.T) {
	repo := newFakeRepo()
	app := mustNewApp(t, repo)

	press(t, app, 'x')
	press(t, app, 'j')
	press(t, app, 'x')

	if got := app.preview.Title(); got != "Marked · 2 files" {
		t.Fatalf("title = %q, want Marked · 2 files", got)
	}
	text := previewText(app)
	if !strings.Contains(text, "l1 a.go") || !strings.Contains(text, "l1 b.go") {
		t.Fatalf("preview = %q, want both marked diffs", text)
	}
}

func TestGitOpsShouldFetchPushAndPull(t *testing.T) {
	repo := newFakeRepo()
	app := mustNewApp(t, repo)

	press(t, app, 'f')
	press(t, app, 'p')
	press(t, app, 'p', ranch.ModShift)

	for _, call := range []string{"fetch", "push", "pull"} {
		if !repo.hasCall(call) {
			t.Fatalf("calls = %q, want %s", repo.calls, call)
		}
	}
	if got := noticeOf(app).Text; got != "pulled" {
		t.Fatalf("notice = %q, want pulled", got)
	}
}

func TestBranchMenuShouldCreateBranchFromPrompt(t *testing.T) {
	repo := newFakeRepo()
	app := mustNewApp(t, repo)
	h := rentest.Render(t, app, rentest.Size{Width: 100, Height: 30})
	defer h.Close()

	h.Key('2')
	h.Key('b')
	h.Key(ranch.KeyEnter)
	h.Type("feat")
	h.Key(ranch.KeyEnter)

	if !repo.hasCall("create feat") {
		t.Fatalf("calls = %q, want create feat", repo.calls)
	}
}

func TestBranchMenuShouldDeleteSelectedBranchAfterConfirm(t *testing.T) {
	repo := newFakeRepo()
	app := mustNewApp(t, repo)
	h := rentest.Render(t, app, rentest.Size{Width: 100, Height: 30})
	defer h.Close()

	h.Key('2')
	h.Key('j')
	h.Key('b')
	h.Key('j')
	h.Key('j')
	h.Key('j')
	h.Key('j')
	h.Key(ranch.KeyEnter)
	h.Key('y')
	waitCall(t, h, repo, "delete dev")
}

func TestBranchMenuShouldMergeSelectedBranchAfterConfirm(t *testing.T) {
	repo := newFakeRepo()
	app := mustNewApp(t, repo)
	h := rentest.Render(t, app, rentest.Size{Width: 100, Height: 30})
	defer h.Close()

	h.Key('2')
	h.Key('j')
	h.Key('b')
	h.Key('j')
	h.Key('j')
	h.Key('j')
	h.Key(ranch.KeyEnter)
	h.Key(ranch.KeyEnter)
	waitCall(t, h, repo, "merge dev")
}

func TestStashMenuShouldPushStashWithMessage(t *testing.T) {
	repo := newFakeRepo()
	app := mustNewApp(t, repo)
	h := rentest.Render(t, app, rentest.Size{Width: 100, Height: 30})
	defer h.Close()

	h.Key('s')
	h.Key(ranch.KeyEnter)
	h.Type("wip")
	h.Key(ranch.KeyEnter)

	if !repo.hasCall("stashpush wip") {
		t.Fatalf("calls = %q, want stashpush wip", repo.calls)
	}
}

func TestStashMenuShouldPopListedStash(t *testing.T) {
	repo := newFakeRepo()
	repo.stashes = []git.Stash{{Ref: "stash@{0}", Message: "WIP"}}
	app := mustNewApp(t, repo)
	h := rentest.Render(t, app, rentest.Size{Width: 100, Height: 30})
	defer h.Close()

	h.Key('s')
	h.Key('j')
	h.Key(ranch.KeyEnter)

	if !repo.hasCall("stashpop stash@{0}") {
		t.Fatalf("calls = %q, want stashpop stash@{0}", repo.calls)
	}
}

const lineStageDiff = "diff --git a/a.go b/a.go\n" +
	"@@ -1,2 +1,4 @@\n" +
	" a\n" +
	"+one\n" +
	"+two\n" +
	" b\n"

func TestLineModeShouldStagePickedLine(t *testing.T) {
	repo := newFakeRepo()
	repo.diffText = lineStageDiff
	app := mustNewApp(t, repo)

	press(t, app, 'v')
	press(t, app, 'x')
	press(t, app, ranch.KeySpace)

	if len(repo.patches) != 1 {
		t.Fatalf("patches = %d, want 1", len(repo.patches))
	}
	if !strings.Contains(repo.patches[0], "+one") || strings.Contains(repo.patches[0], "+two") {
		t.Fatalf("patch =\n%s\nwant only +one", repo.patches[0])
	}
	if !repo.reverses[0] {
		t.Fatal("staged diff should unstage with a reverse apply")
	}
}

func TestLineModeShouldStageWholeHunkWithoutPicks(t *testing.T) {
	repo := newFakeRepo()
	repo.diffText = lineStageDiff
	app := mustNewApp(t, repo)

	press(t, app, 'v')
	press(t, app, ranch.KeySpace)

	if len(repo.patches) != 1 {
		t.Fatalf("patches = %d, want 1", len(repo.patches))
	}
	if !strings.Contains(repo.patches[0], "+one") || !strings.Contains(repo.patches[0], "+two") {
		t.Fatalf("patch =\n%s\nwant the whole hunk", repo.patches[0])
	}
}

func TestLineModeShouldExitOnEscape(t *testing.T) {
	app := mustNewApp(t, newFakeRepo())

	press(t, app, 'v')
	press(t, app, ranch.KeyEsc)

	if app.lineMode.Load() {
		t.Fatal("escape should leave line mode")
	}
}

func TestReviewModeShouldAddCommentAndSaveFile(t *testing.T) {
	repo := newFakeRepo()
	repo.diffText = lineStageDiff
	repo.gitDir = t.TempDir()
	app := mustNewApp(t, repo)
	h := rentest.Render(t, app, rentest.Size{Width: 100, Height: 30})
	defer h.Close()

	h.Key('R')
	h.Key('j')
	h.Key('c')
	waitText(t, h, "Comment ·")
	h.Type("fix this")
	h.Key(ranch.KeyTab)
	waitUntil(t, h, func() bool { return len(app.review.Comments) == 1 }, "comment added")

	c := app.review.Comments[0]
	if c.Path != "a.go" || c.Side != 'R' || c.Line != 2 || c.End != 2 || c.Body != "fix this" {
		t.Fatalf("comment = %+v, want a.go R line 2 body fix this", c)
	}
	data, err := os.ReadFile(filepath.Join(repo.gitDir, "review.sit"))
	if err != nil {
		t.Fatalf("read review.sit: %v", err)
	}
	parsed, err := review.Parse(string(data))
	if err != nil {
		t.Fatalf("Parse saved review: %v", err)
	}
	if len(parsed.Comments) != 1 || parsed.Comments[0].Body != "fix this" {
		t.Fatalf("saved = %+v", parsed.Comments)
	}
}

func TestNewAsyncShouldDeferRepositoryLoadUntilStart(t *testing.T) {
	repo := newFakeRepo()
	app, err := NewAsync(repo, "demo")
	if err != nil {
		t.Fatalf("NewAsync: %v", err)
	}
	if len(app.files.Changes()) != 0 {
		t.Fatalf("changes = %d, want none before Start", len(app.files.Changes()))
	}
	if got := app.footer.Notice().Text; got != loadingNotice {
		t.Fatalf("notice = %q, want loading", got)
	}
	app.EnableAsync()
	defer app.OnUnmount()
	app.Start()
	app.sync()
	if len(app.files.Changes()) == 0 {
		t.Fatal("changes not loaded after Start")
	}
	if got := app.footer.Notice().Text; got == loadingNotice {
		t.Fatal("loading notice should be cleared after load")
	}
}

func TestOnMountShouldStartWatcherInBackground(t *testing.T) {
	repo := newFakeRepo()
	repo.root = t.TempDir()
	repo.gitDir = t.TempDir()
	app := mustNewApp(t, repo)
	app.EnableAsync()
	defer app.OnUnmount()

	app.OnMount()

	deadline := time.Now().Add(2 * time.Second)
	for {
		app.watchMu.Lock()
		w := app.watcher
		app.watchMu.Unlock()
		if w != nil {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("watcher did not start after OnMount")
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestCreateInFilesShouldStageAll(t *testing.T) {
	repo := newFakeRepo()
	app := mustNewApp(t, repo)

	press(t, app, 'a')
	app.sync()

	if !repo.hasCall("stage b.go") || !repo.hasCall("stage new.txt") {
		t.Fatalf("calls = %q, want stage b.go and new.txt", repo.calls)
	}
	for _, call := range repo.calls {
		if strings.HasPrefix(call, "create") {
			t.Fatalf("calls = %q, files a must not create a branch", repo.calls)
		}
	}
}

func TestCreateInCommitsShouldBranchAtSelectedCommit(t *testing.T) {
	repo := newFakeRepo()
	app := mustNewApp(t, repo)
	h := rentest.Render(t, app, rentest.Size{Width: 120, Height: 30})
	defer h.Close()

	h.Key('3')
	h.Key('a')
	waitText(t, h, "New branch at c1")
	h.Type("fix")
	h.Key(ranch.KeyEnter)
	waitCall(t, h, repo, "createat fix c1")
}

func TestCreateInFilesShouldShowStageAllHint(t *testing.T) {
	app := mustNewApp(t, newFakeRepo())
	press(t, app, '1')
	hints := strings.Join(app.footer.HintsList(), " | ")
	if !strings.Contains(hints, "a stage all") {
		t.Fatalf("files hints = %q, want a stage all", hints)
	}
	press(t, app, '2')
	hints = strings.Join(app.footer.HintsList(), " | ")
	if !strings.Contains(hints, "a create branch/worktree") {
		t.Fatalf("branches hints = %q, want a create branch/worktree", hints)
	}
}

func TestPanelScopedKeysShouldOnlyWorkInTheirPanel(t *testing.T) {
	app := mustNewApp(t, newFakeRepo())

	press(t, app, '1')
	for _, code := range []ranch.KeyCode{'b', '/'} {
		if app.OnKey(ranch.Key{Code: code}) {
			t.Fatalf("files: key %q should be unhandled", code)
		}
	}
	press(t, app, '2')
	for _, code := range []ranch.KeyCode{'x', '/', 'l'} {
		if app.OnKey(ranch.Key{Code: code}) {
			t.Fatalf("branches: key %q should be unhandled", code)
		}
	}
	press(t, app, '3')
	for _, code := range []ranch.KeyCode{'d', 'x', 'l', 'b'} {
		if app.OnKey(ranch.Key{Code: code}) {
			t.Fatalf("commits: key %q should be unhandled", code)
		}
	}
	if !app.OnKey(ranch.Key{Code: '/'}) {
		t.Fatal("commits: / should open the filter")
	}
}

func TestCreateInCommitsShouldOfferBranchOnly(t *testing.T) {
	repo := newFakeRepo()
	app := mustNewApp(t, repo)
	h := rentest.Render(t, app, rentest.Size{Width: 120, Height: 30})
	defer h.Close()

	h.Key('3')
	h.Key('a')
	waitText(t, h, "New branch at c1")
	if strings.Contains(h.Text(), "Kind") {
		t.Fatalf("commit create popup should be branch only:\n%s", h.Text())
	}
	h.Key(ranch.KeyEnter)
	waitText(t, h, "name is required")
}

func TestCommandLineShouldStayGlobalInEveryPanel(t *testing.T) {
	app := mustNewApp(t, newFakeRepo())
	for _, code := range []ranch.KeyCode{'1', '2', '3'} {
		press(t, app, code)
		if !app.OnKey(ranch.Key{Code: ':'}) {
			t.Fatalf("panel %q: : should open the command line", code)
		}
		if !app.cmdline.Active.Get() {
			t.Fatalf("panel %q: command line should be active", code)
		}
		press(t, app, ranch.KeyEsc)
	}
}

func TestCommandLineShouldOpenWithColonAndComplete(t *testing.T) {
	repo := newFakeRepo()
	app := mustNewApp(t, repo)
	h := rentest.Render(t, app, rentest.Size{Width: 120, Height: 30})
	defer h.Close()

	h.Key(':')
	waitText(t, h, "type a command")
	h.Type("push")
	waitText(t, h, ":push -u")
	h.Key(ranch.KeyTab)
	waitUntil(t, h, func() bool { return app.cmdline.QueryText() == "push -u" }, "completed option")
	h.Key(ranch.KeyEsc)
	waitUntil(t, h, func() bool { return !app.cmdline.Active.Get() }, "cmdline closed")
}

func TestCommandLineShouldRunAtFooter(t *testing.T) {
	repo := newFakeRepo()
	app := mustNewApp(t, repo)
	h := rentest.Render(t, app, rentest.Size{Width: 120, Height: 30})
	defer h.Close()

	h.Key(':')
	waitText(t, h, "type a command")
	if !strings.Contains(h.Text(), "Files ·") {
		t.Fatalf("command line should keep the layout painted:\n%s", h.Text())
	}
	h.Type("fetch")
	waitUntil(t, h, func() bool {
		rows := strings.Split(strings.TrimRight(h.Text(), "\n"), "\n")
		last := rows[len(rows)-1]
		return strings.Contains(last, ":fetch") || strings.Contains(last, ": fetch")
	}, "command line on the footer row")
	h.Key(ranch.KeyEnter)
	waitCall(t, h, repo, "fetch")
}

func TestQuickOpenShouldJumpToSelectedFile(t *testing.T) {
	repo := newFakeRepo()
	repo.diffText = lineStageDiff
	app := mustNewApp(t, repo)
	h := rentest.Render(t, app, rentest.Size{Width: 120, Height: 30})
	defer h.Close()

	app.openQuickOpen("")
	waitText(t, h, "Go to")
	h.Type("b.go")
	waitText(t, h, "b.go")
	h.Key(ranch.KeyEnter)
	waitUntil(t, h, func() bool {
		sel, ok := app.files.Selection()
		return ok && sel.Path == "b.go"
	}, "b.go selected")
}

func TestQuickOpenShouldRunCommandAfterPrefix(t *testing.T) {
	repo := newFakeRepo()
	app := mustNewApp(t, repo)
	h := rentest.Render(t, app, rentest.Size{Width: 120, Height: 30})
	defer h.Close()

	app.openQuickOpen("")
	waitText(t, h, "Go to")
	h.Type(">fetch")
	waitText(t, h, ":fetch")
	h.Key(ranch.KeyEnter)
	waitCall(t, h, repo, "fetch")
}

func TestQuickOpenShouldJumpToHunkInReviewMode(t *testing.T) {
	repo := newFakeRepo()
	repo.diffText = lineStageDiff
	app := mustNewApp(t, repo)
	h := rentest.Render(t, app, rentest.Size{Width: 120, Height: 30})
	defer h.Close()

	app.openQuickOpen("")
	waitText(t, h, "Go to")
	h.Type("hunk")
	waitText(t, h, "@@")
	h.Key(ranch.KeyEnter)
	waitUntil(t, h, func() bool {
		return app.reviewMode.Load() && app.preview.CursorLine() >= 0
	}, "review mode with cursor")
	lines := app.preview.Lines()
	if cur := app.preview.CursorLine(); cur < 0 || cur >= len(lines) || lines[cur].Kind == components.LineHunk {
		t.Fatalf("cursor = %d, want a diff line", cur)
	}
}

func TestQuickOpenShouldSearchHunkContents(t *testing.T) {
	repo := newFakeRepo()
	repo.diffText = lineStageDiff
	app := mustNewApp(t, repo)

	docs := app.quickDocs()
	found := false
	for _, d := range docs {
		if strings.HasPrefix(d.item.ID, "hunk:") && strings.Contains(d.text, "two") {
			found = true
		}
	}
	if !found {
		t.Fatalf("hunk docs missing content: %+v", docs)
	}
	got := app.quickOpenItems("two")
	if len(got) != 1 || got[0].Key != "hunk" {
		t.Fatalf("quickOpenItems(two) = %+v, want one hunk", got)
	}
	app.paletteSelected(got[0].ID)
	if !app.reviewMode.Load() {
		t.Fatal("jumping to a hunk should enter review mode")
	}
	lines := app.preview.Lines()
	cur := app.preview.CursorLine()
	if cur < 0 || cur >= len(lines) || lines[cur].Kind == components.LineHunk || lines[cur].Kind == components.LinePlain {
		t.Fatalf("cursor = %d, want a diff line in the hunk", cur)
	}
}

func TestQuickOpenShouldJumpToComment(t *testing.T) {
	repo := newFakeRepo()
	repo.diffText = lineStageDiff
	app := mustNewApp(t, repo)
	app.review = &review.Review{
		Repo: "sit",
		Comments: []review.Comment{{
			ID: 1, Path: "a.go", Side: 'R', Line: 2, End: 2, Severity: review.Major, Status: review.Open, Body: "worker leaks",
		}},
	}
	got := app.quickOpenItems("leaks")
	if len(got) != 1 || got[0].ID != "comment:1" {
		t.Fatalf("quickOpenItems(leaks) = %+v, want comment:1", got)
	}
	app.paletteSelected(got[0].ID)
	if !app.reviewMode.Load() {
		t.Fatal("jumping to a comment should enter review mode")
	}
	lines := app.preview.Lines()
	cur := app.preview.CursorLine()
	if cur < 0 || cur >= len(lines) || lines[cur].New != 2 {
		t.Fatalf("cursor = %d, want the line anchored at 2", cur)
	}
}

func TestQuickRankerShouldCacheAndFuzz(t *testing.T) {
	repo := newFakeRepo()
	repo.diffText = lineStageDiff
	app := mustNewApp(t, repo)
	first := app.quickRanker()
	if second := app.quickRanker(); first != second {
		t.Fatal("quick ranker should be cached until store versions change")
	}
	docs := []paletteDoc{{item: components.PaletteItem{ID: "path", Title: "internal/app/palette.go"}, fuzzy: "internal/app/palette.go"}}
	if got := newPaletteRanker(docs).rank("intpal", 5); len(got) != 1 || got[0].ID != "path" {
		t.Fatalf("fuzzy path match = %+v, want path", got)
	}
	if got := newPaletteRanker(docs).rank("zzz", 5); len(got) != 0 {
		t.Fatalf("fuzzy mismatch = %+v, want none", got)
	}
}

func TestCommandPaletteShouldRunSelectedCommand(t *testing.T) {
	repo := newFakeRepo()
	app := mustNewApp(t, repo)
	h := rentest.Render(t, app, rentest.Size{Width: 120, Height: 30})
	defer h.Close()

	app.openCommandPalette()
	waitText(t, h, "Commands")
	h.Type("fetch")
	waitText(t, h, ":fetch")
	h.Key(ranch.KeyEnter)
	waitCall(t, h, repo, "fetch")
}

func TestCommandLineShouldSetVerdict(t *testing.T) {
	repo := newFakeRepo()
	repo.gitDir = t.TempDir()
	app := mustNewApp(t, repo)
	h := rentest.Render(t, app, rentest.Size{Width: 120, Height: 30})
	defer h.Close()

	app.openCommandLine("")
	waitText(t, h, "type a command")
	h.Type("greview approve")
	waitText(t, h, "greview approve")
	h.Key(ranch.KeyEnter)
	waitUntil(t, h, func() bool {
		return app.review != nil && app.review.Verdict == "approve"
	}, "verdict set")
}

func TestCommandLineShouldPassFlags(t *testing.T) {
	repo := newFakeRepo()
	app := mustNewApp(t, repo)
	h := rentest.Render(t, app, rentest.Size{Width: 120, Height: 30})
	defer h.Close()

	app.openCommandLine("")
	waitText(t, h, "type a command")
	h.Type("gpush -u")
	waitText(t, h, "gpush -u")
	h.Key(ranch.KeyEnter)
	waitCall(t, h, repo, "pushupstream main")

	app.openCommandLine("")
	waitText(t, h, "type a command")
	h.Type("gpull --rebase")
	waitText(t, h, "gpull --rebase")
	h.Key(ranch.KeyEnter)
	waitCall(t, h, repo, "pullargs --rebase")
}

func TestCommandLineShouldRejectUnknownCommand(t *testing.T) {
	repo := newFakeRepo()
	app := mustNewApp(t, repo)
	h := rentest.Render(t, app, rentest.Size{Width: 120, Height: 30})
	defer h.Close()

	app.openCommandLine("")
	waitText(t, h, "type a command")
	h.Type("nope")
	waitText(t, h, "nope")
	h.Key(ranch.KeyEnter)
	waitText(t, h, "unknown command")
}

func TestPaletteShouldBeBoundToKeys(t *testing.T) {
	km := buildKeymap(nil)
	cases := []struct {
		key  ranch.Key
		want string
	}{
		{ranch.Key{Code: 'p', Mods: ranch.ModCtrl}, "quick_open"},
		{ranch.Key{Code: 'p', Mods: ranch.ModCtrl | ranch.ModShift}, "command_palette"},
		{ranch.Key{Code: ':'}, "command_line"},
	}
	for _, tc := range cases {
		if got := km.table[keySig(tc.key)]; got != tc.want {
			t.Fatalf("binding %v = %q, want %q", tc.key, got, tc.want)
		}
	}
}

func TestRankDocsShouldPreferPrefixAndBM25(t *testing.T) {
	docs := []paletteDoc{
		{item: components.PaletteItem{ID: "1", Title: "internal/app/review.go"}, text: "file internal/app/review.go"},
		{item: components.PaletteItem{ID: "2", Title: "review.go"}, text: "file review.go"},
	}
	got := rankDocs(docs, "review", 5)
	if len(got) != 2 || got[0].ID != "2" {
		t.Fatalf("ranked = %+v, want review.go first", got)
	}

	docs = []paletteDoc{
		{item: components.PaletteItem{ID: "a", Title: "push"}, text: "push push push remote"},
		{item: components.PaletteItem{ID: "b", Title: "push"}, text: "push"},
	}
	got = rankDocs(docs, "push", 5)
	if len(got) != 2 || got[0].ID != "a" {
		t.Fatalf("ranked = %+v, want higher tf first", got)
	}
}

func TestCommandRegistryShouldCoverCoreActions(t *testing.T) {
	for _, name := range []string{"greview", "gpush", "gpull", "gfetch", "stage", "commit"} {
		if _, ok := findCommand(name); !ok {
			t.Fatalf("command %q missing", name)
		}
	}
}

func TestReviewEnterShouldPlaceCursorOnDiffLine(t *testing.T) {
	repo := newFakeRepo()
	repo.diffText = lineStageDiff
	repo.gitDir = t.TempDir()
	app := mustNewApp(t, repo)
	h := rentest.Render(t, app, rentest.Size{Width: 100, Height: 30})
	defer h.Close()

	h.Key('R')
	h.Key('c')
	waitText(t, h, "Comment ·")
}

func previewCell(t *testing.T, h *rentest.Handle, needle string) (int, int) {
	t.Helper()
	for y, row := range strings.Split(h.Text(), "\n") {
		i := strings.Index(row, needle)
		if i < 0 {
			continue
		}
		return ranch.StringWidth(row[:i]), y
	}
	t.Fatalf("%q not visible:\n%s", needle, h.Text())
	return 0, 0
}

func TestFilesClickShouldSelectAcrossFullRow(t *testing.T) {
	repo := newFakeRepo()
	app := mustNewApp(t, repo)
	h := rentest.Render(t, app, rentest.Size{Width: 120, Height: 30})
	defer h.Close()

	rowY := func(needle string) int {
		t.Helper()
		for y, row := range strings.Split(h.Text(), "\n") {
			i := strings.Index(row, needle)
			if i < 0 {
				continue
			}
			if ranch.StringWidth(row[:i]) < state.DefaultSidebarWidth {
				return y
			}
		}
		t.Fatalf("%q not in sidebar:\n%s", needle, h.Text())
		return 0
	}
	y := rowY("a.go")
	h.Click(state.DefaultSidebarWidth-6, y)
	waitUntil(t, h, func() bool {
		sel, ok := app.files.Selection()
		return ok && sel.Path == "a.go"
	}, "a.go selected by a click right of the name")

	y = rowY("dev")
	h.Click(state.DefaultSidebarWidth-6, y)
	waitUntil(t, h, func() bool {
		return app.branches.Cursor() == 1
	}, "dev selected by a click right of the name")
}

func TestReviewClickShouldFocusLine(t *testing.T) {
	repo := newFakeRepo()
	repo.diffText = lineStageDiff
	app := mustNewApp(t, repo)
	h := rentest.Render(t, app, rentest.Size{Width: 120, Height: 30})
	defer h.Close()

	x, y := previewCell(t, h, "+two")
	h.Click(x, y)
	if app.preview.CursorLine() != -1 {
		t.Fatalf("cursor = %d outside review mode, click should be ignored", app.preview.CursorLine())
	}
	h.Key('R')
	h.Click(x, y)
	want := -1
	for i, line := range app.preview.Lines() {
		if strings.Contains(line.Text(), "+two") {
			want = i
		}
	}
	if want < 0 {
		t.Fatal("+two line missing from preview")
	}
	waitUntil(t, h, func() bool {
		return app.preview.CursorLine() == want
	}, "cursor on clicked line")
}

func TestReviewClickShouldFocusCommentAnchor(t *testing.T) {
	repo := newFakeRepo()
	repo.diffText = lineStageDiff
	repo.gitDir = t.TempDir()
	app := mustNewApp(t, repo)
	app.review = &review.Review{
		Repo: "sit",
		Comments: []review.Comment{{
			ID: 1, Path: "a.go", Side: 'R', Line: 2, End: 2, Severity: review.Minor, Status: review.Open, Body: "check one",
		}},
	}
	app.refreshPreviewComments()
	h := rentest.Render(t, app, rentest.Size{Width: 120, Height: 30})
	defer h.Close()

	h.Key('R')
	x, y := previewCell(t, h, "#1 minor")
	h.Click(x, y)
	want := -1
	for i, line := range app.preview.Lines() {
		if strings.Contains(line.Text(), "+one") {
			want = i
		}
	}
	if want < 0 {
		t.Fatal("+one line missing from preview")
	}
	waitUntil(t, h, func() bool {
		return app.preview.CursorLine() == want
	}, "cursor on comment anchor")
}

func TestReviewVimMotionsShouldJumpTopAndBottom(t *testing.T) {
	repo := newFakeRepo()
	repo.diffText = lineStageDiff
	repo.gitDir = t.TempDir()
	app := mustNewApp(t, repo)
	h := rentest.Render(t, app, rentest.Size{Width: 120, Height: 30})
	defer h.Close()

	first, last := -1, -1
	for i, line := range app.preview.Lines() {
		switch line.Kind {
		case components.LineAdd, components.LineDel, components.LineCtx:
			if first < 0 {
				first = i
			}
			last = i
		}
	}
	if first < 0 || last < 0 {
		t.Fatal("no selectable lines in preview")
	}
	h.Key('R')
	if cur := app.preview.CursorLine(); cur != first {
		t.Fatalf("cursor = %d on entering review, want first line %d", cur, first)
	}
	h.Key('G')
	waitUntil(t, h, func() bool {
		return app.preview.CursorLine() == last
	}, "G jumps to the last line")
	h.Key('g')
	if cur := app.preview.CursorLine(); cur != last {
		t.Fatalf("cursor = %d after one g, want it unchanged at %d", cur, last)
	}
	h.Key('g')
	waitUntil(t, h, func() bool {
		return app.preview.CursorLine() == first
	}, "gg jumps to the first line")
}

func TestReviewCursorShouldSkipHeaders(t *testing.T) {
	repo := newFakeRepo()
	repo.diffText = lineStageDiff
	repo.gitDir = t.TempDir()
	app := mustNewApp(t, repo)

	press(t, app, 'r', ranch.ModShift)
	for range 10 {
		press(t, app, 'j')
		cur := app.preview.CursorLine()
		lines := app.preview.Lines()
		if cur < 0 || cur >= len(lines) {
			t.Fatalf("cursor = %d out of range", cur)
		}
		if lines[cur].Kind != components.LineAdd && lines[cur].Kind != components.LineDel && lines[cur].Kind != components.LineCtx {
			t.Fatalf("cursor on non-diff line %+v", lines[cur])
		}
	}
}

func TestReviewHShouldExitReviewMode(t *testing.T) {
	repo := newFakeRepo()
	repo.diffText = lineStageDiff
	repo.gitDir = t.TempDir()
	app := mustNewApp(t, repo)

	press(t, app, 'r', ranch.ModShift)
	if !app.reviewMode.Load() {
		t.Fatal("review mode should be on")
	}
	press(t, app, 'h')
	if app.reviewMode.Load() {
		t.Fatal("h should leave review mode")
	}
}

func TestReviewLShouldEnterReviewFromFiles(t *testing.T) {
	repo := newFakeRepo()
	repo.diffText = lineStageDiff
	repo.gitDir = t.TempDir()
	app := mustNewApp(t, repo)

	press(t, app, '1')
	press(t, app, 'j')
	press(t, app, 'l')
	if !app.reviewMode.Load() {
		t.Fatal("l on a file should enter review mode")
	}
	press(t, app, 'h')
	press(t, app, '2')
	if app.OnKey(ranch.Key{Code: 'l'}) {
		t.Fatal("l outside the files panel should be unhandled")
	}
	if app.reviewMode.Load() {
		t.Fatal("l outside the files panel should not enter review mode")
	}
}

func TestReviewKeysShouldCycleSeverityStatusAndVerdict(t *testing.T) {
	repo := newFakeRepo()
	repo.diffText = lineStageDiff
	app := mustNewApp(t, repo)
	app.review.Add(review.Comment{Path: "a.go", Side: 'R', Line: 2, Severity: review.Minor, Status: review.Open, Body: "note"})

	press(t, app, 'r', ranch.ModShift)
	press(t, app, 'j')
	press(t, app, 't')
	press(t, app, 'r')
	press(t, app, 'v', ranch.ModShift)

	c := app.review.Comments[0]
	if c.Severity != review.Nit || c.Status != review.Resolved {
		t.Fatalf("comment = %+v, want nit resolved", c)
	}
	if app.review.Verdict != "comment" {
		t.Fatalf("verdict = %q, want comment", app.review.Verdict)
	}
}

func TestReviewBlockerShouldGateStageAndCommit(t *testing.T) {
	repo := newFakeRepo()
	app := mustNewApp(t, repo)
	app.review.Add(review.Comment{Path: "a.go", Side: 'R', Line: 1, Severity: review.Blocker, Status: review.Open, Body: "stop"})

	press(t, app, ranch.KeySpace)

	if repo.hasCall("unstage a.go") {
		t.Fatalf("calls = %q, stage should be blocked while a blocker is open", repo.calls)
	}
	if got := noticeOf(app); !got.Error || !strings.Contains(got.Text, "blocked") {
		t.Fatalf("notice = %+v, want blocked", got)
	}
	press(t, app, 'c')
	if app.footer.Editing() {
		t.Fatal("commit input should not open while a blocker is open")
	}
}

func TestReviewResolvedBlockerShouldUnblockStage(t *testing.T) {
	repo := newFakeRepo()
	app := mustNewApp(t, repo)
	app.review.Add(review.Comment{Path: "a.go", Side: 'R', Line: 1, Severity: review.Blocker, Status: review.Resolved, Body: "done"})

	press(t, app, ranch.KeySpace)

	if !repo.hasCall("unstage a.go") {
		t.Fatalf("calls = %q, want stage to proceed once the blocker is resolved", repo.calls)
	}
}

func TestReviewCopyShouldWriteOsc52ToOut(t *testing.T) {
	repo := newFakeRepo()
	repo.diffText = lineStageDiff
	app := mustNewApp(t, repo)
	var out strings.Builder
	app.SetOut(&out)
	app.review.Add(review.Comment{ID: 1, Path: "a.go", Side: 'R', Line: 2, Severity: review.Blocker, Status: review.Open, Body: "note"})

	press(t, app, 'r', ranch.ModShift)
	press(t, app, 'y')

	want := "\x1b]52;c;WyMxIGEuZ286MiBSXSByZXZpZXd7YmxvY2tlcjtvcGVuO25vdGV9\x07"
	if out.String() != want {
		t.Fatalf("out = %q, want %q", out.String(), want)
	}
}

func TestReviewReloadShouldPickUpExternalEdits(t *testing.T) {
	dir := t.TempDir()
	repo := newFakeRepo()
	repo.gitDir = dir
	app := mustNewApp(t, repo)
	external := &review.Review{Head: "abcdef1", Comments: []review.Comment{
		{ID: 1, Path: "a.go", Side: 'R', Line: 2, Severity: review.Blocker, Status: review.Open, Body: "from agent"},
	}}
	if err := os.WriteFile(filepath.Join(dir, "review.sit"), []byte(external.Write()), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}

	app.reloadReview()

	if len(app.review.Comments) != 1 || app.review.Comments[0].Body != "from agent" {
		t.Fatalf("review = %+v, want reloaded comment", app.review.Comments)
	}
}

func TestReviewExportShouldInlineCommentAfterAnchoredLine(t *testing.T) {
	repo := newFakeRepo()
	repo.diffText = lineStageDiff
	app := mustNewApp(t, repo)
	app.review.Add(review.Comment{ID: 1, Path: "a.go", Side: 'R', Line: 2, Severity: review.Blocker, Status: review.Open, Body: "fix"})

	got := app.reviewExport()

	if !strings.Contains(got, "+one\n    [#1 a.go:2 R] review{blocker;open;fix}\n") {
		t.Fatalf("export =\n%s", got)
	}
}

func TestUndoShouldConfirmAndResetToPreviousReflogEntry(t *testing.T) {
	repo := newFakeRepo()
	repo.reflog = []git.ReflogEntry{
		{Hash: "new1111", Subject: "commit: thing"},
		{Hash: "old0000", Subject: "commit: before"},
	}
	app := mustNewApp(t, repo)
	h := rentest.Render(t, app, rentest.Size{Width: 100, Height: 30})
	defer h.Close()

	h.Key('u')
	if !strings.Contains(h.Text(), "Move HEAD to old0000") {
		t.Fatalf("confirm not shown:\n%s", h.Text())
	}
	h.Key('y')

	if !repo.hasCall("resetsoft old0000") {
		t.Fatalf("calls = %q, want resetsoft old0000", repo.calls)
	}
}

func TestUndoShouldRefuseWithoutPreviousEntry(t *testing.T) {
	repo := newFakeRepo()
	repo.reflog = []git.ReflogEntry{{Hash: "new1111", Subject: "only"}}
	app := mustNewApp(t, repo)

	press(t, app, 'u')

	if got := noticeOf(app).Text; got != "nothing to undo" {
		t.Fatalf("notice = %q, want nothing to undo", got)
	}
}

func TestConflictResolverShouldWriteTheirsAndStage(t *testing.T) {
	root := t.TempDir()
	content := "<<<<<<< HEAD\nours\n=======\ntheirs\n>>>>>>> feature\n"
	if err := os.WriteFile(filepath.Join(root, "a.go"), []byte(content), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	repo := newFakeRepo()
	repo.root = root
	repo.conflicts = []string{"a.go"}
	app := mustNewApp(t, repo)
	h := rentest.Render(t, app, rentest.Size{Width: 100, Height: 30})
	defer h.Close()

	h.Key('m')
	if !strings.Contains(h.Text(), "Resolve") {
		t.Fatalf("resolver not shown:\n%s", h.Text())
	}
	h.Key('t')

	data, err := os.ReadFile(filepath.Join(root, "a.go"))
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if string(data) != "theirs\n" {
		t.Fatalf("resolved = %q, want theirs", string(data))
	}
	if !repo.hasCall("stage a.go") {
		t.Fatalf("calls = %q, want stage a.go", repo.calls)
	}
}

func TestConflictsWithoutMarkersShouldNotice(t *testing.T) {
	repo := newFakeRepo()
	repo.root = t.TempDir()
	repo.conflicts = nil
	app := mustNewApp(t, repo)

	press(t, app, 'm')

	if got := noticeOf(app).Text; got != "no conflicts" {
		t.Fatalf("notice = %q, want no conflicts", got)
	}
}

func TestCommitFilterShouldFilterCommitsBySubstring(t *testing.T) {
	repo := newFakeRepo()
	app := mustNewApp(t, repo)
	h := rentest.Render(t, app, rentest.Size{Width: 100, Height: 30})
	defer h.Close()

	h.Key('3')
	h.Key('/')
	h.Type("second")
	h.Key(ranch.KeyEnter)

	items := app.commits.Items()
	if len(items) != 1 || items[0].Hash != "c2" {
		t.Fatalf("commits = %+v, want only c2", items)
	}
}

func TestFilterCommitsShouldMatchHashAndSubjectCaseInsensitively(t *testing.T) {
	commits := []components.Commit{
		{Hash: "abc1234", Subject: "Fix parser"},
		{Hash: "def5678", Subject: "add tests"},
	}

	got := filterCommits(commits, "PARSER")
	byHash := filterCommits(commits, "def5")

	if len(got) != 1 || got[0].Hash != "def5678" && got[0].Hash != "abc1234" {
		t.Fatalf("filter = %+v", got)
	}
	if len(byHash) != 1 || byHash[0].Hash != "def5678" {
		t.Fatalf("by hash = %+v, want def5678", byHash)
	}
}

func TestConfigShouldOverrideKeybindings(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "sit.json"), []byte(`{"keys":{"stage":"enter"}}`), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	app := mustNewApp(t, newFakeRepo())
	app.keys = buildKeymap(map[string]string{"stage": "enter"})

	if got := app.keys.table[keySig(ranch.Key{Code: ranch.KeyEnter})]; got != "stage" {
		t.Fatalf("enter = %q, want stage", got)
	}
	if got, ok := app.keys.table[keySig(ranch.Key{Code: ranch.KeySpace})]; ok && got == "stage" {
		t.Fatal("space should no longer map to stage after override")
	}
}

func TestRenderShouldReturnView(t *testing.T) {
	app := mustNewApp(t, newFakeRepo())

	if got := app.Render(); got == nil {
		t.Fatal("Render returned nil element")
	}
}

func TestCommitsUndoShouldSoftResetToParent(t *testing.T) {
	repo := newFakeRepo()
	repo.commitParent = "par0001"
	app := mustNewApp(t, repo)
	h := rentest.Render(t, app, rentest.Size{Width: 120, Height: 30})
	defer h.Close()

	h.Key('3')
	h.Key('u')
	if !strings.Contains(h.Text(), "Reset HEAD to par0001") || !strings.Contains(h.Text(), "first") {
		t.Fatalf("undo commit confirm missing:\n%s", h.Text())
	}
	h.Key('y')
	waitCall(t, h, repo, "resetsoft par0001")

	if repo.hasCall("resethard par0001") {
		t.Fatalf("calls = %q, uncommit must not hard reset", repo.calls)
	}
}

func TestCommitsUndoOlderShouldWarnAboutNewerCommits(t *testing.T) {
	repo := newFakeRepo()
	repo.commitParent = "par0001"
	app := mustNewApp(t, repo)
	app.setFocus(state.FocusCommits)
	app.commits.Select(1)
	h := rentest.Render(t, app, rentest.Size{Width: 120, Height: 30})
	defer h.Close()

	h.Key('u')
	if !strings.Contains(h.Text(), "drops 1 newer commits") {
		t.Fatalf("older commit warning missing:\n%s", h.Text())
	}
	h.Key('n')
	if repo.hasCall("resetsoft par0001") {
		t.Fatalf("calls = %q, cancel should not reset", repo.calls)
	}
}

func TestReviewResetShouldClearSelectedFileComments(t *testing.T) {
	repo := newFakeRepo()
	repo.diffText = lineStageDiff
	repo.gitDir = t.TempDir()
	app := mustNewApp(t, repo)
	app.review = &review.Review{
		Repo:    "sit",
		Verdict: "request-changes",
		Comments: []review.Comment{{
			ID: 1, Path: "a.go", Side: 'R', Line: 2, End: 2, Severity: review.Minor, Status: review.Open, Body: "fix",
		}},
	}
	app.saveReview()
	h := rentest.Render(t, app, rentest.Size{Width: 100, Height: 30})
	defer h.Close()

	h.Key('R')
	h.Key('X')
	if !strings.Contains(h.Text(), "Reset review · a.go") || !strings.Contains(h.Text(), "Delete 1 comments in a.go") {
		t.Fatalf("reset review confirm missing:\n%s", h.Text())
	}
	h.Key('y')

	if len(app.review.Comments) != 0 {
		t.Fatalf("review comments = %+v, want cleared for a.go", app.review.Comments)
	}
	if app.review.Verdict != "request-changes" {
		t.Fatalf("verdict = %q, want per-file reset to keep it", app.review.Verdict)
	}
	data, err := os.ReadFile(app.reviewPath)
	if err != nil {
		t.Fatalf("read review.sit: %v", err)
	}
	if strings.Contains(string(data), "fix") {
		t.Fatalf("review.sit still has the a.go comment:\n%s", data)
	}
	if !strings.Contains(noticeOf(app).Text, "review reset · a.go") {
		t.Fatalf("notice = %q, want review reset a.go", noticeOf(app).Text)
	}
}

func TestReviewResetShouldScopeToFolderAndRoot(t *testing.T) {
	nested := []git.Change{
		{Path: "README.md", Code: 'M'},
		{Path: "internal/a.go", Code: 'M'},
		{Path: "internal/sub/b.go", Code: 'M'},
	}
	comments := []review.Comment{
		{ID: 1, Path: "README.md", Side: 'R', Line: 1, End: 1, Severity: review.Minor, Status: review.Open, Body: "readme"},
		{ID: 2, Path: "internal/a.go", Side: 'R', Line: 1, End: 1, Severity: review.Minor, Status: review.Open, Body: "a"},
		{ID: 3, Path: "internal/sub/b.go", Side: 'R', Line: 1, End: 1, Severity: review.Minor, Status: review.Open, Body: "b"},
	}

	repo := newFakeRepo()
	repo.status.Changes = nested
	repo.gitDir = t.TempDir()
	app := mustNewApp(t, repo)
	app.review = &review.Review{Repo: "sit", Verdict: "request-changes", Comments: comments}
	app.saveReview()
	folder := -1
	for i := 0; i < 12; i++ {
		app.files.SelectVisible(i)
		if sel, ok := app.files.Selection(); ok && sel.Dir && sel.Path == "internal" {
			folder = i
			break
		}
	}
	if folder < 0 {
		t.Fatal("folder row internal not found")
	}
	h := rentest.Render(t, app, rentest.Size{Width: 100, Height: 30})
	defer h.Close()

	h.Key('X')
	if !strings.Contains(h.Text(), "Reset review · internal") || !strings.Contains(h.Text(), "Delete 2 comments in internal") {
		t.Fatalf("folder reset confirm missing:\n%s", h.Text())
	}
	h.Key('y')
	if len(app.review.Comments) != 1 || app.review.Comments[0].ID != 1 {
		t.Fatalf("comments after folder reset = %+v, want only README comment", app.review.Comments)
	}

	app.files.SelectVisible(0)
	if sel, ok := app.files.Selection(); !ok || !sel.Dir || sel.Path != "" {
		t.Fatalf("row 0 selection = %+v/%v, want root folder", sel, ok)
	}
	h.Key('X')
	if !strings.Contains(h.Text(), "Delete 1 comments in / and clear the verdict") {
		t.Fatalf("root reset confirm missing:\n%s", h.Text())
	}
	h.Key('y')
	if len(app.review.Comments) != 0 || app.review.Verdict != "" {
		t.Fatalf("review after root reset = %+v, want cleared all", app.review)
	}
}

func TestReviewResetShouldBeOnShiftXNotLeaderChord(t *testing.T) {
	km := buildKeymap(nil)
	ctrlS := keySig(ranch.Key{Code: 's', Mods: ranch.ModCtrl})
	chord := ctrlS + " " + keySig(ranch.Key{Code: 'c'}) + " " + keySig(ranch.Key{Code: 'x'})
	if got := km.table[chord]; got != "" {
		t.Fatalf("ctrl+s c x = %q, want removed", got)
	}
	shiftX := keySig(ranch.Key{Code: 'x', Mods: ranch.ModShift})
	if got := km.table[shiftX]; got != "reset_review" {
		t.Fatalf("shift+x = %q, want reset_review", got)
	}
}

func TestReviewXShouldDeleteCommentBlockAndReplies(t *testing.T) {
	repo := newFakeRepo()
	repo.diffText = lineStageDiff
	repo.gitDir = t.TempDir()
	app := mustNewApp(t, repo)
	app.review = &review.Review{
		Repo: "sit",
		Comments: []review.Comment{
			{ID: 1, Path: "a.go", Side: 'R', Line: 2, End: 2, Severity: review.Minor, Status: review.Open, Body: "root"},
			{ID: 2, Parent: 1, Path: "a.go", Side: 'R', Line: 2, End: 2, Severity: review.Minor, Status: review.Open, Body: "reply"},
			{ID: 3, Path: "a.go", Side: 'R', Line: 3, End: 3, Severity: review.Minor, Status: review.Open, Body: "other"},
		},
	}
	app.saveReview()
	h := rentest.Render(t, app, rentest.Size{Width: 100, Height: 30})
	defer h.Close()

	h.Key('R')
	h.Key('j')
	h.Key('x')

	if len(app.review.Comments) != 1 || app.review.Comments[0].ID != 3 {
		t.Fatalf("comments = %+v, want only #3 left", app.review.Comments)
	}
	if got := noticeOf(app).Text; got != "deleted comment #1" {
		t.Fatalf("notice = %q, want deleted comment #1", got)
	}
}

func TestReviewMarksShouldGroupContiguousComments(t *testing.T) {
	repo := newFakeRepo()
	repo.diffText = lineStageDiff
	repo.gitDir = t.TempDir()
	app := mustNewApp(t, repo)
	app.review = &review.Review{Repo: "sit", Comments: []review.Comment{
		{ID: 1, Path: "a.go", Side: 'R', Line: 2, End: 2, Severity: review.Minor, Status: review.Open, Body: "a"},
		{ID: 2, Path: "a.go", Side: 'R', Line: 2, End: 2, Severity: review.Minor, Status: review.Open, Body: "b"},
	}}
	app.refreshMarks()

	marks := app.preview.MarksList()
	if len(marks) != 1 {
		t.Fatalf("marks = %v, want one grouped marker", marks)
	}
	count := 0
	for _, n := range marks {
		count = n
	}
	if count != 2 {
		t.Fatalf("group count = %d, want 2", count)
	}
}

func TestReviewRangeShouldCommentAcrossContextAndAddedLines(t *testing.T) {
	repo := newFakeRepo()
	repo.diffText = lineStageDiff
	repo.gitDir = t.TempDir()
	app := mustNewApp(t, repo)
	h := rentest.Render(t, app, rentest.Size{Width: 100, Height: 30})
	defer h.Close()

	h.Key('R')
	h.Key('v')
	h.Key('j') // +one (line 2)
	h.Key('j') // +two (line 3)
	h.Key('c')
	waitText(t, h, "Comment ·")
	h.Type("block")
	h.Key(ranch.KeyTab)
	waitUntil(t, h, func() bool { return len(app.review.Comments) == 1 }, "comment added")

	c := app.review.Comments[0]
	if c.Path != "a.go" || c.Side != 'R' || c.Line != 1 || c.End != 3 {
		t.Fatalf("comment anchor = %+v, want a.go R line 1-3", c)
	}
}

func TestReviewRangeShouldClearWhenVToggledAgain(t *testing.T) {
	repo := newFakeRepo()
	repo.diffText = lineStageDiff
	app := mustNewApp(t, repo)
	h := rentest.Render(t, app, rentest.Size{Width: 100, Height: 30})
	defer h.Close()

	h.Key('R')
	h.Key('v')
	h.Key('j')
	if len(app.preview.PickedLines()) == 0 {
		t.Fatal("range selection should mark lines")
	}
	h.Key('v')
	if len(app.preview.PickedLines()) != 0 {
		t.Fatalf("picked = %v, want cleared after second v", app.preview.PickedLines())
	}
}

func TestCommitMenuShouldRevertSelected(t *testing.T) {
	repo := newFakeRepo()
	app := mustNewApp(t, repo)
	h := rentest.Render(t, app, rentest.Size{Width: 120, Height: 30})
	defer h.Close()

	h.Key('3')
	h.Key(ranch.KeyEnter)
	if !strings.Contains(h.Text(), "Commit · c1") {
		t.Fatalf("commit menu not shown:\n%s", h.Text())
	}
	h.Key(ranch.KeyEnter)
	if !strings.Contains(h.Text(), "Revert commit") {
		t.Fatalf("revert confirm not shown:\n%s", h.Text())
	}
	h.Key('y')
	waitCall(t, h, repo, "revert c1")
}

func TestCommitMenuShouldResetSoftMixedHard(t *testing.T) {
	for _, tc := range []struct {
		name    string
		down    int
		want    string
		confirm string
	}{
		{"soft", 1, "reset soft c1", "Reset soft"},
		{"mixed", 2, "reset mixed c1", "Reset mixed"},
		{"hard", 3, "reset hard c1", "Reset hard"},
	} {
		repo := newFakeRepo()
		app := mustNewApp(t, repo)
		h := rentest.Render(t, app, rentest.Size{Width: 120, Height: 30})
		h.Key('3')
		h.Key(ranch.KeyEnter)
		waitText(t, h, "Commit · c1")
		for i := 0; i < tc.down; i++ {
			h.Key('j')
		}
		h.Key(ranch.KeyEnter)
		waitText(t, h, tc.confirm)
		h.Key('n')
		waitGone(t, h, tc.confirm)
		if repo.hasCall(tc.want) {
			t.Fatalf("%s: cancel should not run %q", tc.name, tc.want)
		}
		h.Key(ranch.KeyEnter)
		waitText(t, h, "Commit · c1")
		for i := 0; i < tc.down; i++ {
			h.Key('j')
		}
		h.Key(ranch.KeyEnter)
		waitText(t, h, tc.confirm)
		h.Key('y')
		waitCall(t, h, repo, tc.want)
		h.Close()
	}
}

func TestRedoAfterReflogUndo(t *testing.T) {
	repo := newFakeRepo()
	repo.reflog = []git.ReflogEntry{{Hash: "new1111", Subject: "new"}, {Hash: "old0000", Subject: "old"}}
	app := mustNewApp(t, repo)
	h := rentest.Render(t, app, rentest.Size{Width: 120, Height: 30})
	defer h.Close()

	h.Key('u')
	h.Key('y')
	waitCall(t, h, repo, "resetsoft old0000")
	h.Key('Z')
	waitText(t, h, "Move HEAD to new1111")
	h.Key('y')
	waitCall(t, h, repo, "resetsoft new1111")
}

func TestPushWithoutUpstreamShouldOfferUpstream(t *testing.T) {
	repo := newFakeRepo()
	repo.status.Upstream = ""
	app := mustNewApp(t, repo)
	h := rentest.Render(t, app, rentest.Size{Width: 120, Height: 30})
	defer h.Close()

	h.Key('p')
	if !strings.Contains(h.Text(), "Push upstream") {
		t.Fatalf("upstream confirm missing:\n%s", h.Text())
	}
	h.Key('y')
	waitCall(t, h, repo, "pushupstream main")
}

func TestStashMenuShouldApplyAndViewListedStash(t *testing.T) {
	repo := newFakeRepo()
	repo.stashes = []git.Stash{{Ref: "stash@{0}", Message: "WIP"}}
	repo.stashShow = "diff --git a/a b/a"
	app := mustNewApp(t, repo)
	h := rentest.Render(t, app, rentest.Size{Width: 100, Height: 30})
	defer h.Close()

	h.Key('s')
	waitText(t, h, "Stash")
	h.Key('j')
	h.Key('j')
	h.Key(ranch.KeyEnter)
	waitCall(t, h, repo, "stashapply stash@{0}")

	h.Key('s')
	waitText(t, h, "Stash")
	h.Key('j')
	h.Key('j')
	h.Key('j')
	h.Key(ranch.KeyEnter)
	waitCall(t, h, repo, "stashshow stash@{0}")
}

func TestLineModeDiscardUnstagedShouldReverseApplyWorktree(t *testing.T) {
	repo := newFakeRepo()
	repo.status.Changes = []git.Change{{Path: "a.go", Code: 'M', Staged: false}}
	repo.diffText = lineStageDiff
	app := mustNewApp(t, repo)
	h := rentest.Render(t, app, rentest.Size{Width: 120, Height: 30})
	defer h.Close()

	h.Key('v')
	h.Key('x')
	h.Key('d')
	if !strings.Contains(h.Text(), "Discard lines") {
		t.Fatalf("discard confirm missing:\n%s", h.Text())
	}
	h.Key('y')
	waitCall(t, h, repo, "applyworktree true")
	if repo.hasCall("apply-cached") {
		t.Fatalf("calls = %q, unstaged discard must not touch the index", repo.calls)
	}
	if len(repo.patches) != 1 || !strings.Contains(repo.patches[0], "+one") {
		t.Fatalf("patches = %q, want +one reverse patch", repo.patches)
	}
}

func TestLineModeDiscardStagedShouldReverseIndexAndWorktree(t *testing.T) {
	repo := newFakeRepo()
	repo.status.Changes = []git.Change{{Path: "a.go", Code: 'M', Staged: true}}
	repo.diffText = lineStageDiff
	app := mustNewApp(t, repo)
	h := rentest.Render(t, app, rentest.Size{Width: 120, Height: 30})
	defer h.Close()

	h.Key('v')
	h.Key('x')
	h.Key('d')
	h.Key('y')
	waitCall(t, h, repo, "applyworktree true")
	if !repo.hasCall("apply-cached") {
		t.Fatalf("calls = %q, want cached and worktree reverse applies", repo.calls)
	}
	if len(repo.patches) != 2 {
		t.Fatalf("patches = %d, want 2", len(repo.patches))
	}
}

func TestReviewReplyShouldSetParentAndWriteHead(t *testing.T) {
	repo := newFakeRepo()
	repo.diffText = lineStageDiff
	repo.gitDir = t.TempDir()
	app := mustNewApp(t, repo)
	h := rentest.Render(t, app, rentest.Size{Width: 100, Height: 30})
	defer h.Close()

	h.Key('R')
	h.Key('j')
	h.Key('c')
	waitText(t, h, "Comment ·")
	h.Type("root")
	h.Key(ranch.KeyTab)
	waitUntil(t, h, func() bool { return len(app.review.Comments) == 1 }, "root comment added")
	h.Key('R')
	waitText(t, h, "Reply ·")
	h.Type("kid")
	h.Key(ranch.KeyTab)
	waitUntil(t, h, func() bool { return len(app.review.Comments) == 2 }, "reply added")
	reply := app.review.Comments[1]
	if reply.Parent != 1 || reply.Line != 2 || reply.Side != 'R' || reply.Body != "kid" {
		t.Fatalf("reply = %+v, want parent 1 line 2 side R body kid", reply)
	}
	data, err := os.ReadFile(filepath.Join(repo.gitDir, "review.sit"))
	if err != nil {
		t.Fatalf("read review.sit: %v", err)
	}
	if !strings.Contains(string(data), "head\tabc1234") {
		t.Fatalf("review.sit missing head:\n%s", data)
	}
}

func selectFolder(t *testing.T, app *App, path string) {
	t.Helper()
	for i := 0; i < 20; i++ {
		app.files.SelectVisible(i)
		if sel, ok := app.files.Selection(); ok && sel.Dir && sel.Path == path {
			return
		}
	}
	t.Fatalf("folder %q row not found", path)
}

func TestSpaceOnFolderShouldStageAllChangesUnderIt(t *testing.T) {
	repo := newFakeRepo()
	repo.status.Changes = []git.Change{
		{Path: "README.md", Code: 'M'},
		{Path: "internal/app/a.go", Code: 'M'},
		{Path: "internal/app/sub/b.go", Code: '?'},
	}
	app := mustNewApp(t, repo)
	selectFolder(t, app, "internal/app")

	press(t, app, ranch.KeySpace)
	app.sync()

	for _, want := range []string{"stage internal/app/a.go", "stage internal/app/sub/b.go"} {
		if !repo.hasCall(want) {
			t.Fatalf("calls = %q, want %q", repo.calls, want)
		}
	}
	if repo.hasCall("stage README.md") {
		t.Fatalf("calls = %q, must not stage outside folder", repo.calls)
	}
	if got := noticeOf(app).Text; got != "staged 2 files in internal/app" {
		t.Fatalf("notice = %q, want staged 2 files in internal/app", got)
	}
}

func TestSpaceOnRootFolderShouldStageEverything(t *testing.T) {
	repo := newFakeRepo()
	repo.status.Changes = []git.Change{
		{Path: "README.md", Code: 'M'},
		{Path: "internal/a.go", Code: 'M'},
		{Path: "internal/sub/b.go", Code: '?'},
	}
	app := mustNewApp(t, repo)
	app.files.SelectVisible(0)
	sel, ok := app.files.Selection()
	if !ok || !sel.Dir || sel.Path != "" {
		t.Fatalf("row 0 = %+v/%v, want root folder", sel, ok)
	}

	press(t, app, ranch.KeySpace)
	app.sync()

	for _, want := range []string{"stage README.md", "stage internal/a.go", "stage internal/sub/b.go"} {
		if !repo.hasCall(want) {
			t.Fatalf("calls = %q, want %q", repo.calls, want)
		}
	}
	if got := noticeOf(app).Text; got != "staged 3 files in /" {
		t.Fatalf("notice = %q, want staged 3 files in /", got)
	}
}

func TestSpaceOnStagedFolderShouldUnstageAll(t *testing.T) {
	repo := newFakeRepo()
	repo.status.Changes = []git.Change{
		{Path: "internal/app/a.go", Code: 'M', Staged: true},
		{Path: "internal/app/b.go", Code: 'M', Staged: true},
	}
	app := mustNewApp(t, repo)
	selectFolder(t, app, "internal/app")

	press(t, app, ranch.KeySpace)
	app.sync()

	for _, want := range []string{"unstage internal/app/a.go", "unstage internal/app/b.go"} {
		if !repo.hasCall(want) {
			t.Fatalf("calls = %q, want %q", repo.calls, want)
		}
	}
	if got := noticeOf(app).Text; got != "unstaged 2 files in internal/app" {
		t.Fatalf("notice = %q, want unstaged 2 files in internal/app", got)
	}
}

func TestBranchDeleteShouldConfirmWithPopup(t *testing.T) {
	repo := newFakeRepo()
	app := mustNewApp(t, repo)
	h := rentest.Render(t, app, rentest.Size{Width: 120, Height: 30})
	defer h.Close()

	h.Key('2')
	h.Key('j')
	h.Key('d')
	waitText(t, h, "Delete branch dev?")
	h.Key('y')
	waitCall(t, h, repo, "delete dev")
}

func TestBranchDeleteShouldRefuseCurrentBranch(t *testing.T) {
	repo := newFakeRepo()
	app := mustNewApp(t, repo)
	h := rentest.Render(t, app, rentest.Size{Width: 120, Height: 30})
	defer h.Close()

	h.Key('2')
	h.Key('d')
	if !strings.Contains(h.Text(), "cannot delete the current branch main") {
		t.Fatalf("current branch refusal missing:\n%s", h.Text())
	}
	for _, call := range repo.calls {
		if strings.HasPrefix(call, "delete ") {
			t.Fatalf("calls = %q, want no delete", repo.calls)
		}
	}
}

func TestShiftDShouldDeleteBranch(t *testing.T) {
	repo := newFakeRepo()
	app := mustNewApp(t, repo)
	h := rentest.Render(t, app, rentest.Size{Width: 120, Height: 30})
	defer h.Close()

	h.Key('2')
	h.Key('j')
	h.Key('D')
	waitText(t, h, "Delete branch dev?")
	h.Key('y')
	waitCall(t, h, repo, "delete dev")
}

func TestCreateActionShouldCreateBranch(t *testing.T) {
	repo := newFakeRepo()
	app := mustNewApp(t, repo)
	h := rentest.Render(t, app, rentest.Size{Width: 120, Height: 30})
	defer h.Close()

	h.Key('2')
	h.Key('a')
	h.Type("feat")
	h.Key(ranch.KeyEnter)
	waitText(t, h, "switched to feat")

	if !repo.hasCall("create feat") {
		t.Fatalf("calls = %q, want create feat", repo.calls)
	}
}

func waitText(t *testing.T, h *rentest.Handle, want string) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for !strings.Contains(h.Text(), want) {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %q:\n%s", want, h.Text())
		}
		h.Tick(time.Millisecond)
	}
}

func waitGone(t *testing.T, h *rentest.Handle, want string) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for strings.Contains(h.Text(), want) {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %q to close:\n%s", want, h.Text())
		}
		h.Tick(time.Millisecond)
	}
}

func waitUntil(t *testing.T, h *rentest.Handle, cond func() bool, msg string) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out: %s\n%s", msg, h.Text())
		}
		h.Tick(time.Millisecond)
	}
}

func waitCall(t *testing.T, h *rentest.Handle, repo *fakeRepo, call string) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for !repo.hasCall(call) {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for call %q; calls = %q", call, repo.calls)
		}
		h.Tick(time.Millisecond)
	}
}

func TestCreateWorktreeShouldConfirmAndAdd(t *testing.T) {
	repo := newFakeRepo()
	repo.root = "/repo"
	app := mustNewApp(t, repo)
	h := rentest.Render(t, app, rentest.Size{Width: 120, Height: 30})
	defer h.Close()

	h.Key('2')
	h.Key('a')
	h.Type("feat")
	h.Key(ranch.KeyTab)
	h.Key(ranch.KeyEnter)
	h.Key(ranch.KeyTab)
	h.Key(ranch.KeyEnter)
	waitText(t, h, "Create worktree at .worktree/feat on new branch")
	h.Key('y')
	waitText(t, h, "worktree .worktree/feat on feat")

	if !repo.hasCall("worktreeadd /repo/.worktree/feat feat true") {
		t.Fatalf("calls = %q, want worktreeadd on new branch", repo.calls)
	}
}

func TestCreateWorktreeShouldReuseExistingBranch(t *testing.T) {
	repo := newFakeRepo()
	repo.root = "/repo"
	app := mustNewApp(t, repo)
	h := rentest.Render(t, app, rentest.Size{Width: 120, Height: 30})
	defer h.Close()

	h.Key('2')
	h.Key('a')
	h.Type("dev")
	h.Key(ranch.KeyTab)
	h.Key(ranch.KeyEnter)
	h.Key(ranch.KeyTab)
	h.Key(ranch.KeyEnter)
	waitText(t, h, "Create worktree at .worktree/dev on existing")
	h.Key('y')
	waitText(t, h, "worktree .worktree/dev on dev")

	if !repo.hasCall("worktreeadd /repo/.worktree/dev dev false") {
		t.Fatalf("calls = %q, want worktreeadd on existing branch", repo.calls)
	}
}

func TestBranchViewShouldOpenAndCheckout(t *testing.T) {
	repo := newFakeRepo()
	app := mustNewApp(t, repo)

	press(t, app, '2')
	press(t, app, ranch.KeyEnter)
	if !app.branchView.Get() {
		t.Fatal("enter on branches should open the branch view")
	}
	press(t, app, 'j')
	press(t, app, ranch.KeyEnter)
	if !repo.hasCall("checkout dev") {
		t.Fatalf("calls = %q, want checkout dev", repo.calls)
	}
	press(t, app, ranch.KeyEsc)
	if app.branchView.Get() {
		t.Fatal("escape should close the branch view")
	}
}

func TestRefreshShouldTagBranchCheckedOutInWorktree(t *testing.T) {
	repo := newFakeRepo()
	repo.root = "/repo"
	repo.worktrees = []git.Worktree{
		{Path: "/repo", Branch: "main"},
		{Path: "/repo/.worktree/dev", Branch: "dev"},
	}
	app := mustNewApp(t, repo)

	found := false
	for _, b := range app.branches.Items() {
		if b.Name == "main" && b.Worktree != "" {
			t.Fatalf("main worktree = %q, want empty for current branch", b.Worktree)
		}
		if b.Name == "dev" {
			found = true
			if b.Worktree != ".worktree/dev" {
				t.Fatalf("dev worktree = %q, want .worktree/dev", b.Worktree)
			}
		}
	}
	if !found {
		t.Fatal("dev branch missing")
	}
}

func TestBranchMenuShouldPruneWorktrees(t *testing.T) {
	repo := newFakeRepo()
	app := mustNewApp(t, repo)
	h := rentest.Render(t, app, rentest.Size{Width: 120, Height: 30})
	defer h.Close()

	h.Key('2')
	h.Key('b')
	h.Key('j')
	h.Key('j')
	h.Key('j')
	h.Key(ranch.KeyEnter)
	h.Key('y')
	waitText(t, h, "pruned worktrees")

	if !repo.hasCall("worktreeprune") {
		t.Fatalf("calls = %q, want worktreeprune", repo.calls)
	}
}

func TestBranchMenuShouldRemoveWorktree(t *testing.T) {
	repo := newFakeRepo()
	repo.root = "/repo"
	repo.worktrees = []git.Worktree{{Path: "/repo/.worktree/dev", Branch: "dev"}}
	app := mustNewApp(t, repo)
	h := rentest.Render(t, app, rentest.Size{Width: 120, Height: 30})
	defer h.Close()

	h.Key('2')
	h.Key('j')
	h.Key('b')
	for range 5 {
		h.Key('j')
	}
	h.Key(ranch.KeyEnter)
	h.Key('y')
	waitText(t, h, "removed worktree .worktree/dev")

	if !repo.hasCall("worktreeremove /repo/.worktree/dev false") {
		t.Fatalf("calls = %q, want worktreeremove", repo.calls)
	}
}

func TestConfigCommandShouldOpenSettings(t *testing.T) {
	app := mustNewApp(t, newFakeRepo())

	app.runCommandLine("config")

	if !app.settings.Get() {
		t.Fatal(":config should open settings")
	}
}

func TestSettingsShouldOpenMoveAndClose(t *testing.T) {
	app := mustNewApp(t, newFakeRepo())

	press(t, app, ',', ranch.ModCtrl)
	if !app.settings.Get() {
		t.Fatal("ctrl+, should open settings")
	}
	press(t, app, 'j')
	if _, ok := app.settingsUI.Selected(); !ok {
		t.Fatal("settings selection should be set")
	}
	press(t, app, ranch.KeyEsc)
	if app.settings.Get() {
		t.Fatal("esc should close settings")
	}
}
