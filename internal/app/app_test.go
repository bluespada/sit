package app

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/bluespada/ranch"
	"github.com/bluespada/sit/internal/components"
	"github.com/bluespada/sit/internal/state"
	"github.com/bluespada/sit/internal/util/git"
)

type fakeRepo struct {
	status    git.Status
	statusErr error
	branches  []git.Branch
	commits   []git.Commit
	branchLog string
	showOut   string
	imageData string
	longDiff  bool
	actionErr error
	calls     []string
}

func newFakeRepo() *fakeRepo {
	return &fakeRepo{
		status: git.Status{
			Branch: "main",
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

func (f *fakeRepo) Head() (string, error) { return "abc1234", nil }

func (f *fakeRepo) Branches() ([]git.Branch, error) { return f.branches, nil }

func (f *fakeRepo) Log(limit int) ([]git.Commit, error) { return f.commits, nil }

func (f *fakeRepo) Diff(c git.Change) (string, error) {
	f.record("diff " + c.Path)
	if f.actionErr != nil {
		return "", f.actionErr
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
	key := ranch.Key{Code: code, Mods: held}
	for _, bind := range app.Keybinds() {
		if bind.Matches(key) {
			if bind.Handler != nil {
				bind.Handler()
			}
			return
		}
	}
	t.Fatalf("no keybind for key %q mods %v", code, held)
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
	if focusOf(app) != state.FocusBranches || previewText(app) != "log main\n" {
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

	if repo.hasCall("checkout main") {
		t.Fatalf("calls = %q, want no checkout for current branch", repo.calls)
	}
	if notice := noticeOf(app); notice.Error || notice.Text != "already on main" {
		t.Fatalf("notice = %+v, want already on main", notice)
	}
}

func TestEnterOnFileShouldToggleStage(t *testing.T) {
	repo := newFakeRepo()
	app := mustNewApp(t, repo)
	press(t, app, 'j')

	press(t, app, ranch.KeyEnter)

	if !repo.hasCall("stage b.go") {
		t.Fatalf("calls = %q, want stage b.go", repo.calls)
	}
}

func TestCommitShouldRefuseWhenNothingStaged(t *testing.T) {
	repo := newFakeRepo()
	repo.status.Changes = []git.Change{{Path: "b.go", Code: 'M'}}
	app := mustNewApp(t, repo)

	press(t, app, 'c')

	notice := noticeOf(app)
	if app.footer.Editing() || !notice.Error || !strings.Contains(notice.Text, "nothing staged") {
		t.Fatalf("editing=%v notice=%+v, want refusal", app.footer.Editing(), notice)
	}
}

func TestCommitShouldOpenInputWhenChangesAreStaged(t *testing.T) {
	app := mustNewApp(t, newFakeRepo())

	press(t, app, 'c')

	if !app.footer.Editing() {
		t.Fatal("expected editing mode")
	}
}

func TestCommitShouldRecordDraftAndCommit(t *testing.T) {
	repo := newFakeRepo()
	app := mustNewApp(t, repo)
	press(t, app, 'c')

	app.SetDraft("feat: x")
	if got := app.footer.Draft(); got != "feat: x" {
		t.Fatalf("draft = %q, want feat: x", got)
	}
	press(t, app, ranch.KeyEnter)

	if !repo.hasCall("commit feat: x") {
		t.Fatalf("calls = %q, want commit feat: x", repo.calls)
	}
	if app.footer.Editing() || app.footer.Draft() != "" {
		t.Fatalf("editing=%v draft=%q, want closed empty input", app.footer.Editing(), app.footer.Draft())
	}
	if notice := noticeOf(app); notice.Error || !strings.Contains(notice.Text, "committed") {
		t.Fatalf("notice = %+v, want committed", notice)
	}
}

func TestCommitShouldRejectEmptyMessage(t *testing.T) {
	repo := newFakeRepo()
	app := mustNewApp(t, repo)
	press(t, app, 'c')

	press(t, app, ranch.KeyEnter)

	notice := noticeOf(app)
	if !app.footer.Editing() || !notice.Error || !strings.Contains(notice.Text, "message") {
		t.Fatalf("editing=%v notice=%+v, want empty message refusal", app.footer.Editing(), notice)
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
	press(t, app, 'c')
	app.SetDraft("msg")
	repo.actionErr = errors.New("hook failed")

	press(t, app, ranch.KeyEnter)

	notice := noticeOf(app)
	if !notice.Error || !strings.Contains(notice.Text, "hook failed") {
		t.Fatalf("notice = %+v, want hook failed", notice)
	}
	if !app.footer.Editing() {
		t.Fatal("expected editing to stay open after a failed commit")
	}
}

func TestEscShouldCancelEditing(t *testing.T) {
	app := mustNewApp(t, newFakeRepo())
	press(t, app, 'c')
	app.SetDraft("draft")

	press(t, app, ranch.KeyEsc)

	if app.footer.Editing() || app.footer.Draft() != "" {
		t.Fatalf("editing=%v draft=%q, want cancelled", app.footer.Editing(), app.footer.Draft())
	}
	if got := noticeOf(app); got.Text != "commit cancelled" {
		t.Fatalf("notice = %+v, want commit cancelled", got)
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

func bodyHeightForTest() int { return max(30-2, 3) }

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

func TestMenuKeysShouldMoveAndAcceptSelection(t *testing.T) {
	app := mustNewApp(t, newFakeRepo())
	app.menu.Set("Discard · a.go", []string{"one", "two"})
	app.menuOpen.Store(true)
	picked := -1
	app.menuPick = func(i int) { picked = i }

	press(t, app, 'j')
	press(t, app, ranch.KeyEnter)

	if picked != 1 {
		t.Fatalf("picked = %d, want 1", picked)
	}
	if app.menuOpen.Load() {
		t.Fatal("menu should close after accept")
	}
}

func TestMenuKeysShouldCancelWithoutRunning(t *testing.T) {
	app := mustNewApp(t, newFakeRepo())
	app.menu.Set("Discard · a.go", []string{"one"})
	app.menuOpen.Store(true)
	ran := false
	app.menuPick = func(int) { ran = true }

	press(t, app, ranch.KeyEsc)

	if ran {
		t.Fatal("escape should not run the selection")
	}
	if app.menuOpen.Load() {
		t.Fatal("menu should close on escape")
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

func TestRenderShouldReturnView(t *testing.T) {
	app := mustNewApp(t, newFakeRepo())

	if got := app.Render(); got == nil {
		t.Fatal("Render returned nil element")
	}
}
