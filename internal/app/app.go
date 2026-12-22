package app

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/bluespada/ranch"
	"github.com/bluespada/sit/internal/components"
	"github.com/bluespada/sit/internal/config"
	"github.com/bluespada/sit/internal/projects"
	"github.com/bluespada/sit/internal/review"
	"github.com/bluespada/sit/internal/state"
	"github.com/bluespada/sit/internal/util/git"
	"github.com/bluespada/sit/internal/util/watch"
)

const logLimit = 50
const refreshInterval = 2 * time.Second
const previewDebounce = 80 * time.Millisecond
const folderDiffWorkers = 8

type Repo interface {
	Status() (git.Status, error)
	Head() (string, error)
	Branches() ([]git.Branch, error)
	Worktrees() ([]git.Worktree, error)
	WorktreeAdd(path, branch string, create bool, base string) error
	WorktreeRemove(path string, force bool) error
	WorktreePrune() error
	Log(limit int) ([]git.Commit, error)
	LogGraph(limit int) ([]git.Commit, error)
	Diff(change git.Change) (string, error)
	Show(hash string) (string, error)
	BranchLog(name string) (string, error)
	BranchLogEntries(name string) ([]git.LogEntry, error)
	ReadImage(path string) (string, error)
	Stage(path string) error
	Unstage(path string) error
	DiscardWorktree(path string) error
	DiscardAll(path string) error
	DiscardUntracked(path string) error
	Commit(message string) error
	Checkout(name string) error
	CreateBranch(name string) error
	CreateBranchAt(name, base string) error
	RenameBranch(old, name string) error
	DeleteBranch(name string) error
	Merge(name string) error
	Fetch() error
	Pull() error
	PullArgs(args ...string) error
	Push() error
	PushArgs(args ...string) error
	StashList() ([]git.Stash, error)
	StashPush(message string) error
	StashPop(ref string) error
	StashDrop(ref string) error
	StashApply(ref string) error
	StashShow(ref string) (string, error)
	PushUpstream(branch string) error
	Revert(hash string) error
	Reset(hash, mode string) error
	LastCommitMessage() (string, error)
	AmendCommit(message string) error
	ApplyCached(patch string, reverse bool) error
	ApplyWorktree(patch string, reverse bool) error
	Conflicts() ([]string, error)
	Reflog(limit int) ([]git.ReflogEntry, error)
	ResetSoft(hash string) error
	CommitParent(hash string) (string, error)
	Root() string
	GitDir() (string, error)
}

type App struct {
	repo     Repo
	repoName string
	layout   *state.Layout
	header   *components.Header
	files    *components.Files
	branches *components.Branches
	branchVw *components.BranchView
	commits  *components.Commits
	preview  *components.Preview
	footer   *components.Footer
	menu     *components.Menu
	cmdline  *components.CommandLine

	previewSeq       atomic.Uint64
	previewStop      func()
	previewAfter     func(d time.Duration, fn func()) (stop func())
	lineMode         atomic.Bool
	reviewMode       atomic.Bool
	branchView       *ranch.Store[bool]
	allBranches      []components.Branch
	branchFilter     string
	worktreeDir      string
	colorscheme      string
	jobs             chan func()
	stop             chan struct{}
	watchMu          sync.Mutex
	watchStart       bool
	unmounted        bool
	tickerStop       chan struct{}
	watcher          *watch.Watcher
	out              io.Writer
	allCommits       []components.Commit
	commitFilter     string
	review           *review.Review
	reviewPath       string
	gitDir           string
	reviewSaved      string
	reviewIndex      int
	reviewPending    byte
	reviewSearch     string
	reviewMarks      map[byte]int
	reviewPrevPos    int
	reviewHasPrev    bool
	reviewUndo       []reviewSnapshot
	reviewRedo       []reviewSnapshot
	jumpBackStack    []int
	jumpForwardStack []int
	keys             *keymap
	pending          string
	pendingAt        time.Time
	redoMu           sync.Mutex
	redoHash         string
	quickMu          sync.Mutex
	quickKey         quickCacheKey
	quickCache       *paletteRanker
	history          *projects.History
	home             *ranch.Store[bool]
	homeCursor       *ranch.Store[int]
	homeNotice       *ranch.Store[string]
	projects         []projectTab
	active           int
	renderTick       *ranch.Store[int]
	cwd              string
	cfg              config.Config
	settings         *ranch.Store[bool]
	settingsUI       *components.Settings
}

func New(repo Repo, repoName string) (*App, error) {
	return newApp(repo, repoName, true)
}

func NewAsync(repo Repo, repoName string) (*App, error) {
	return newApp(repo, repoName, false)
}

func newApp(repo Repo, repoName string, eager bool) (*App, error) {
	a := &App{
		repo:       repo,
		repoName:   repoName,
		layout:     state.NewLayout(),
		out:        os.Stdout,
		home:       ranch.NewStore(false),
		homeCursor: ranch.NewStore(0),
		homeNotice: ranch.NewStore(""),
		renderTick: ranch.NewStore(0),
		history:    projects.Load(),
		settings:   ranch.NewStore(false),
	}
	a.previewAfter = func(d time.Duration, fn func()) func() {
		timer := time.AfterFunc(d, fn)
		return func() { timer.Stop() }
	}
	a.initUI()
	gitDir, _ := a.repo.GitDir()
	a.gitDir = gitDir
	a.loadConfig()
	a.projects = []projectTab{{Path: a.repo.Root(), Name: repoName}}
	a.active = 0
	a.syncTabs()
	if root := a.repo.Root(); root != "" {
		a.history.Touch(root)
	}
	loadErr := a.loadReview()
	if eager {
		a.refreshCore()
	}
	a.refreshHints()
	if loadErr != nil {
		a.footer.SetNotice("review: "+loadErr.Error(), true)
	}
	if !eager {
		a.footer.SetNotice(loadingNotice, false)
	}
	return a, nil
}

const loadingNotice = "loading repository…"

func (a *App) Start() {
	if a.home.Get() {
		return
	}
	a.run(func() {
		if a.footer.Notice().Text == loadingNotice {
			a.footer.ClearNotice()
		}
		a.refreshCore()
		a.refreshHints()
	})
}

func (a *App) run(fn func()) {
	if a.jobs == nil {
		fn()
		return
	}
	select {
	case a.jobs <- fn:
	case <-a.stop:
	}
}

func (a *App) refreshCore() {
	status, err := a.repo.Status()
	if err != nil {
		a.footer.SetNotice("status: "+err.Error(), true)
		return
	}
	head, err := a.repo.Head()
	if err != nil {
		a.footer.SetNotice("head: "+err.Error(), true)
		return
	}
	branches, err := a.repo.Branches()
	if err != nil {
		a.footer.SetNotice("branches: "+err.Error(), true)
		return
	}
	commits, err := a.repo.LogGraph(logLimit)
	if err != nil {
		a.footer.SetNotice("commits: "+err.Error(), true)
		return
	}
	staged, unstaged, untracked := 0, 0, 0
	for _, c := range status.Changes {
		switch {
		case c.Staged:
			staged++
		case c.Code == '?':
			untracked++
		default:
			unstaged++
		}
	}
	a.header.Set(components.HeaderInfo{
		RepoName:  a.repoName,
		Branch:    status.Branch,
		Head:      head,
		Upstream:  status.Upstream,
		Ahead:     status.Ahead,
		Behind:    status.Behind,
		Detached:  status.Detached,
		Unborn:    status.Unborn,
		Staged:    staged,
		Unstaged:  unstaged,
		Untracked: untracked,
	})
	a.files.SetChanges(status.Changes)
	a.footer.SetInfo(a.header.Info())
	worktrees, _ := a.repo.Worktrees()
	wtOf := map[string]string{}
	for _, wt := range worktrees {
		if wt.Branch == "" {
			continue
		}
		rel := "."
		if r, err := filepath.Rel(a.repo.Root(), wt.Path); err == nil {
			rel = r
		}
		wtOf[wt.Branch] = rel
	}
	br := make([]components.Branch, 0, len(branches))
	for _, b := range branches {
		entry := components.Branch{Name: b.Name, Current: b.Current, Age: formatAge(b.When)}
		if rel, ok := wtOf[b.Name]; ok && !b.Current {
			entry.Worktree = rel
		}
		if b.Current {
			entry.Ahead = status.Ahead
			entry.Behind = status.Behind
		}
		br = append(br, entry)
	}
	a.allBranches = br
	a.applyBranchFilter()
	cm := make([]components.Commit, 0, len(commits))
	tracking := status.Upstream != "" && !status.Detached
	for i, c := range commits {
		pushed := tracking && i >= status.Ahead
		cm = append(cm, components.Commit{Hash: c.Hash, Subject: c.Subject, Graph: c.Graph, Pushed: pushed, Merge: c.Merge, Parents: c.Parents})
	}
	a.allCommits = cm
	a.applyCommitFilter()
	if a.footer.Notice().Error {
		a.footer.ClearNotice()
	}
	v := a.buildPreview()
	a.applyPreview(v, false)
}

func (a *App) SetOut(w io.Writer) {
	if w != nil {
		a.out = w
	}
}

func (a *App) prompt(title, initial string, onValue func(string)) {
	ranch.ShowModal(ranch.Modal{
		Content: components.NewPrompt(title, initial),
		OnClose: func(result any) {
			value, ok := result.(string)
			if !ok {
				return
			}
			onValue(value)
		},
	})
}

func (a *App) confirm(title, message string, onYes func()) {
	ranch.ShowModal(ranch.Modal{
		Content: components.NewConfirm(title, message),
		OnClose: func(result any) {
			if ok, _ := result.(bool); ok {
				onYes()
			}
		},
	})
}

func formatAge(unix int64) string {
	if unix <= 0 {
		return ""
	}
	d := time.Since(time.Unix(unix, 0))
	switch {
	case d < time.Minute:
		return "now"
	case d < time.Hour:
		return fmt.Sprintf("%dm", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("%dh", int(d.Hours()))
	case d < 30*24*time.Hour:
		return fmt.Sprintf("%dd", int(d.Hours()/24))
	case d < 365*24*time.Hour:
		return fmt.Sprintf("%dmo", int(d.Hours()/24/30))
	default:
		return fmt.Sprintf("%dy", int(d.Hours()/24/365))
	}
}

func (a *App) applyBranchFilter() {
	filtered := a.allBranches
	if a.branchFilter != "" {
		needle := strings.ToLower(a.branchFilter)
		filtered = make([]components.Branch, 0, len(a.allBranches))
		for _, b := range a.allBranches {
			if strings.Contains(strings.ToLower(b.Name), needle) {
				filtered = append(filtered, b)
			}
		}
	}
	a.branches.SetItems(filtered)
	a.branchVw.SetItems(filtered)
	a.branchVw.SetFilter(a.branchFilter)
}

func (a *App) applyCommitFilter() {
	if a.commitFilter == "" {
		a.commits.SetItems(a.allCommits)
		return
	}
	a.commits.SetItems(filterCommits(a.allCommits, a.commitFilter))
}

func filterCommits(commits []components.Commit, filter string) []components.Commit {
	needle := strings.ToLower(filter)
	out := make([]components.Commit, 0, len(commits))
	for _, c := range commits {
		if strings.Contains(strings.ToLower(c.Hash+" "+c.Subject), needle) {
			out = append(out, c)
		}
	}
	return out
}

func (a *App) startFilter() {
	a.prompt("Filter commits", a.commitFilter, func(value string) {
		a.commitFilter = strings.TrimSpace(value)
		a.applyCommitFilter()
		if a.commitFilter == "" {
			a.footer.SetNotice("filter cleared", false)
			return
		}
		a.footer.SetNotice(fmt.Sprintf("filter: %s (%d)", a.commitFilter, len(a.commits.Items())), false)
	})
}

func (a *App) applyPreview(v previewData, reset bool) {
	a.jumpBackStack = nil
	a.jumpForwardStack = nil
	if v.image != "" {
		a.preview.SetImage(v.title, v.image)
		a.refreshMarks()
		return
	}
	a.preview.Set(v.title, v.lines, reset)
	a.refreshMarks()
}

type previewData struct {
	title string
	lines []components.DiffLine
	image string
}

func isImagePath(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".png", ".jpg", ".jpeg", ".gif", ".webp":
		return true
	}
	return false
}

func (a *App) buildPreview() previewData {
	focus := a.layout.Focus.Get()
	switch focus {
	case state.FocusFiles:
		if marked := a.files.MarkedChanges(); len(marked) > 0 {
			return a.markedPreview(marked)
		}
		selection, ok := a.files.Selection()
		if !ok {
			return previewData{title: "Preview"}
		}
		if selection.Dir {
			title := "Folder · /"
			if selection.Path != "" {
				title = "Folder · " + selection.Path + "/"
			}
			path := selection.Path
			var matching []git.Change
			for _, c := range a.files.Changes() {
				if path != "" && c.Path != path && !strings.HasPrefix(c.Path, path+"/") {
					continue
				}
				matching = append(matching, c)
			}
			if len(matching) == 1 && isImagePath(matching[0].Path) {
				if data, err := a.repo.ReadImage(matching[0].Path); err == nil {
					return previewData{title: title, image: data}
				}
			}
			if a.jobs == nil || len(matching) <= 1 {
				var combined strings.Builder
				for _, c := range matching {
					if isImagePath(c.Path) {
						appendDiff(&combined, c.Path, "Binary files a/"+c.Path+" and b/"+c.Path+" differ\n")
						continue
					}
					text, err := a.repo.Diff(c)
					if err != nil {
						a.footer.SetNotice(err.Error(), true)
						return previewData{title: title}
					}
					appendDiff(&combined, c.Path, text)
				}
				return previewData{title: title, lines: components.HighlightDiff(combined.String(), "")}
			}
			results := make([]string, len(matching))
			errs := make([]error, len(matching))
			var wg sync.WaitGroup
			sem := make(chan struct{}, folderDiffWorkers)
			for i, c := range matching {
				if isImagePath(c.Path) {
					results[i] = "Binary files a/" + c.Path + " and b/" + c.Path + " differ\n"
					continue
				}
				wg.Add(1)
				go func() {
					defer wg.Done()
					sem <- struct{}{}
					defer func() { <-sem }()
					results[i], errs[i] = a.repo.Diff(c)
				}()
			}
			wg.Wait()
			var combined strings.Builder
			for i, c := range matching {
				if errs[i] != nil {
					a.footer.SetNotice(errs[i].Error(), true)
					return previewData{title: title}
				}
				appendDiff(&combined, c.Path, results[i])
			}
			return previewData{title: title, lines: components.HighlightDiff(combined.String(), "")}
		}
		c := selection.Change
		title := "Diff · " + c.Path
		if c.Staged {
			title = "Staged diff · " + c.Path
		}
		if isImagePath(c.Path) {
			data, err := a.repo.ReadImage(c.Path)
			if err == nil {
				return previewData{title: title, image: data}
			}
		}
		text, err := a.repo.Diff(c)
		if err != nil {
			a.footer.SetNotice(err.Error(), true)
			return previewData{title: title}
		}
		if text == "" && c.Code == '?' {
			text = "Binary files /dev/null and b/" + c.Path + " differ\n"
		}
		return previewData{title: title, lines: components.HighlightDiff(text, c.Path)}
	case state.FocusBranches:
		if b, ok := a.branches.Selected(); ok {
			title := "Log · " + b.Name
			entries, err := a.repo.BranchLogEntries(b.Name)
			if err != nil {
				a.footer.SetNotice(err.Error(), true)
				return previewData{title: title}
			}
			return previewData{title: title, lines: components.HighlightBranchLog(entries, a.preview.ContentWidth())}
		}
	case state.FocusCommits:
		if c, ok := a.commits.Selected(); ok {
			title := "Commit · " + c.Hash
			text, err := a.repo.Show(c.Hash)
			if err != nil {
				a.footer.SetNotice(err.Error(), true)
				return previewData{title: title}
			}
			return previewData{title: title, lines: components.HighlightDiff(text, "")}
		}
	}
	return previewData{title: "Preview"}
}

func (a *App) requestPreview(reset bool) {
	if a.jobs == nil {
		a.applyPreview(a.buildPreview(), reset)
		return
	}
	gen := a.previewSeq.Add(1)
	if a.previewStop != nil {
		a.previewStop()
	}
	schedule := a.previewAfter
	if schedule == nil {
		schedule = func(d time.Duration, fn func()) func() {
			timer := time.AfterFunc(d, fn)
			return func() { timer.Stop() }
		}
	}
	a.previewStop = schedule(previewDebounce, func() {
		a.run(func() {
			if a.previewSeq.Load() != gen {
				return
			}
			a.applyPreview(a.buildPreview(), reset)
		})
	})
}

func (a *App) markedPreview(marked []git.Change) previewData {
	title := fmt.Sprintf("Marked · %d files", len(marked))
	var combined strings.Builder
	for _, c := range marked {
		if isImagePath(c.Path) {
			continue
		}
		text, err := a.repo.Diff(c)
		if err != nil {
			a.footer.SetNotice(err.Error(), true)
			return previewData{title: title}
		}
		appendDiff(&combined, c.Path, text)
	}
	return previewData{title: title, lines: components.HighlightDiff(combined.String(), "")}
}

func appendDiff(b *strings.Builder, path, text string) {
	if !strings.HasPrefix(text, "diff --git ") {
		b.WriteString("diff --git a/" + path + " b/" + path + "\n")
	}
	b.WriteString(text)
	if !strings.HasSuffix(text, "\n") {
		b.WriteString("\n")
	}
}

func (a *App) move(delta int) {
	focus := a.layout.Focus.Get()
	switch focus {
	case state.FocusBranches:
		a.branches.Move(delta)
	case state.FocusCommits:
		a.commits.Move(delta)
	default:
		a.files.Move(delta)
	}
	a.requestPreview(true)
}

func (a *App) jump(top bool) {
	focus := a.layout.Focus.Get()
	switch focus {
	case state.FocusBranches:
		a.branches.Jump(top)
	case state.FocusCommits:
		a.commits.Jump(top)
	default:
		a.files.Jump(top)
	}
	a.requestPreview(true)
}

func (a *App) setFocus(focus state.Focus) {
	if focus < 0 || focus >= state.FocusCount {
		return
	}
	a.layout.Focus.Set(focus)
	a.refreshHints()
	a.requestPreview(true)
}

func (a *App) selectFile() {
	a.layout.Focus.Set(state.FocusFiles)
	a.refreshHints()
	a.requestPreview(true)
}

func (a *App) selectBranch(index int) {
	a.layout.Focus.Set(state.FocusBranches)
	a.refreshHints()
	a.branches.Select(index)
	a.requestPreview(true)
}

func (a *App) selectCommit(index int) {
	a.layout.Focus.Set(state.FocusCommits)
	a.refreshHints()
	a.commits.Select(index)
	a.requestPreview(true)
}

func (a *App) toggleStage() {
	if a.layout.Focus.Get() != state.FocusFiles {
		return
	}
	if marked := a.files.MarkedChanges(); len(marked) > 0 {
		if blockers := a.openBlockersForMarked(marked); blockers > 0 {
			a.footer.SetNotice(fmt.Sprintf("blocked by %d open blocker comment(s)", blockers), true)
			return
		}
		a.stageMarked(marked)
		return
	}
	selection, ok := a.files.Selection()
	if !ok {
		return
	}
	if selection.Dir {
		a.toggleStageFolder(selection.Path)
		return
	}
	c := selection.Change
	if blockers := a.openBlockersFor(c.Path); blockers > 0 {
		a.footer.SetNotice(fmt.Sprintf("blocked by %d open blocker comment(s) on %s", blockers, c.Path), true)
		return
	}
	a.run(func() {
		if c.Staged {
			if err := a.repo.Unstage(c.Path); err != nil {
				a.footer.SetNotice("unstage: "+err.Error(), true)
				return
			}
		} else {
			if err := a.repo.Stage(c.Path); err != nil {
				a.footer.SetNotice("stage: "+err.Error(), true)
				return
			}
		}
		a.refreshCore()
		if c.Staged {
			a.footer.SetNotice("unstaged "+c.Path, false)
		} else {
			a.footer.SetNotice("staged "+c.Path, false)
		}
	})
}

func (a *App) toggleStageFolder(path string) {
	changes := make([]git.Change, 0)
	for _, c := range a.files.Changes() {
		if path == "" || c.Path == path || strings.HasPrefix(c.Path, path+"/") {
			changes = append(changes, c)
		}
	}
	if len(changes) == 0 {
		return
	}
	allStaged := true
	for _, c := range changes {
		if !c.Staged {
			allStaged = false
			break
		}
	}
	label := path
	if label == "" {
		label = "/"
	}
	if allStaged {
		a.run(func() {
			for _, c := range changes {
				if err := a.repo.Unstage(c.Path); err != nil {
					a.footer.SetNotice("unstage: "+err.Error(), true)
					return
				}
			}
			a.refreshCore()
			a.footer.SetNotice(fmt.Sprintf("unstaged %d files in %s", len(changes), label), false)
		})
		return
	}
	if blockers := a.openBlockersForMarked(changes); blockers > 0 {
		a.footer.SetNotice(fmt.Sprintf("blocked by %d open blocker comment(s)", blockers), true)
		return
	}
	a.run(func() {
		staged := 0
		for _, c := range changes {
			if c.Staged {
				continue
			}
			if err := a.repo.Stage(c.Path); err != nil {
				a.footer.SetNotice("stage: "+err.Error(), true)
				return
			}
			staged++
		}
		a.refreshCore()
		a.footer.SetNotice(fmt.Sprintf("staged %d files in %s", staged, label), false)
	})
}

func (a *App) stageMarked(marked []git.Change) {
	a.run(func() {
		unstaged := 0
		staged := 0
		for _, c := range marked {
			if c.Staged {
				if err := a.repo.Unstage(c.Path); err != nil {
					a.footer.SetNotice("unstage: "+err.Error(), true)
					return
				}
				unstaged++
				continue
			}
			if err := a.repo.Stage(c.Path); err != nil {
				a.footer.SetNotice("stage: "+err.Error(), true)
				return
			}
			staged++
		}
		a.files.ClearMarks()
		a.refreshCore()
		if staged > 0 && unstaged == 0 {
			a.footer.SetNotice(fmt.Sprintf("staged %d files", staged), false)
			return
		}
		if unstaged > 0 && staged == 0 {
			a.footer.SetNotice(fmt.Sprintf("unstaged %d files", unstaged), false)
			return
		}
		a.footer.SetNotice(fmt.Sprintf("staged %d, unstaged %d files", staged, unstaged), false)
	})
}

func (a *App) extendMark(delta int) {
	if a.layout.Focus.Get() != state.FocusFiles {
		return
	}
	a.files.ExtendMark(delta)
	a.requestPreview(false)
}

func (a *App) toggleMark() {
	if a.layout.Focus.Get() != state.FocusFiles {
		return
	}
	a.files.ToggleMark()
	a.requestPreview(false)
}

func (a *App) startAmend() {
	if a.footer.Editing() {
		return
	}
	a.run(func() {
		message, err := a.repo.LastCommitMessage()
		if err != nil {
			a.footer.SetNotice("amend: "+err.Error(), true)
			return
		}
		a.prompt("Amend last commit", message, func(value string) {
			if value == "" {
				return
			}
			a.run(func() {
				if err := a.repo.AmendCommit(value); err != nil {
					a.footer.SetNotice("amend: "+err.Error(), true)
					return
				}
				a.footer.SetNotice("amended: "+firstLine(value), false)
				a.refreshCore()
			})
		})
	})
}

func (a *App) enter() {
	if a.footer.Editing() {
		return
	}
	switch a.layout.Focus.Get() {
	case state.FocusFiles:
		if a.files.Activate() {
			a.requestPreview(true)
			return
		}
		if _, ok := a.files.Selected(); ok {
			a.toggleReviewMode()
		}
	case state.FocusBranches:
		a.openBranchView()
	case state.FocusCommits:
		a.openCommitMenu()
	}
}

func (a *App) checkout() {
	b, ok := a.branches.Selected()
	if !ok {
		return
	}
	if b.Current {
		a.footer.SetNotice("already on "+b.Name, false)
		return
	}
	a.run(func() {
		if err := a.repo.Checkout(b.Name); err != nil {
			a.footer.SetNotice("checkout: "+err.Error(), true)
			return
		}
		a.refreshCore()
		a.footer.SetNotice("switched to "+b.Name, false)
	})
}

func (a *App) startCommit() {
	if a.footer.Editing() {
		return
	}
	if a.review != nil {
		if blockers := a.review.OpenBlockers(); len(blockers) > 0 {
			a.footer.SetNotice(fmt.Sprintf("blocked by %d open blocker comment(s)", len(blockers)), true)
			return
		}
	}
	if !a.files.HasStaged() {
		a.footer.SetNotice("nothing staged to commit", true)
		return
	}
	a.footer.ClearNotice()
	editor := components.NewCommitEditor(a.header.Info().Branch)
	ranch.ShowModal(ranch.Modal{
		Content: editor,
		OnClose: func(result any) {
			draft, ok := result.(components.CommitDraft)
			if !ok {
				return
			}
			a.commitDraft(draft)
		},
	})
}

func (a *App) commitDraft(draft components.CommitDraft) {
	message := draft.Title
	if draft.Description != "" {
		message += "\n\n" + draft.Description
	}
	a.run(func() {
		if err := a.repo.Commit(message); err != nil {
			a.footer.SetNotice("commit: "+err.Error(), true)
			return
		}
		a.refreshCore()
		a.footer.SetNotice("committed: "+draft.Title, false)
	})
}

func (a *App) commit() {
	if a.footer.Editing() {
		a.commitDraft(components.CommitDraft{Title: strings.TrimSpace(a.footer.Draft())})
	}
}

func (a *App) escape() {
	if a.footer.Editing() {
		a.footer.SetEditing(false)
		a.footer.SetDraft("")
		a.footer.SetNotice("commit cancelled", false)
		return
	}
	if a.files.HasMarks() {
		a.files.ClearMarks()
		a.footer.SetNotice("marks cleared", false)
		a.requestPreview(true)
		return
	}
	if a.footer.Notice().Error {
		a.footer.ClearNotice()
	}
}

func (a *App) refresh() {
	a.run(func() {
		a.refreshCore()
	})
}

func (a *App) SetDraft(value string) {
	a.footer.SetDraft(value)
}

func (a *App) ScrollPreview(delta int) { a.preview.Scroll(delta) }

func (a *App) toggleLineMode() {
	if a.lineMode.Load() {
		a.exitLineMode()
		return
	}
	if len(a.preview.Lines()) == 0 {
		a.footer.SetNotice("no diff to stage", true)
		return
	}
	a.preview.SetRangeAll(false)
	a.preview.EnterLineMode()
	a.lineMode.Store(true)
	a.preview.SetFocused(true)
	a.footer.SetMode("STAGE")
	a.refreshHints()
	a.footer.ClearNotice()
}

func (a *App) exitLineMode() {
	a.lineMode.Store(false)
	a.preview.ExitLineMode()
	a.preview.SetFocused(a.reviewMode.Load())
	a.footer.SetMode("")
	a.refreshHints()
	a.footer.ClearNotice()
}

func isEscapeKey(key ranch.Key) bool {
	return key.Code == ranch.KeyEsc && (key.Mods == 0 || key.Mods == ranch.ModAlt)
}

func (a *App) lineKey(key ranch.Key) bool {
	if isEscapeKey(key) {
		a.exitLineMode()
		return true
	}
	if key.Mods != 0 {
		return false
	}
	switch key.Code {
	case ranch.KeyDown, 'j':
		a.preview.MoveCursor(1)
	case ranch.KeyUp, 'k':
		a.preview.MoveCursor(-1)
	case ranch.KeyHome, 'g':
		a.preview.JumpCursor(true)
	case ranch.KeyEnd:
		a.preview.JumpCursor(false)
	case 'v':
		a.preview.BeginRange()
	case 'x':
		a.preview.TogglePick()
	case ranch.KeySpace:
		a.applyLineStage()
	case 'd':
		a.applyLineDiscard()
	}
	return true
}

func (a *App) applyLineStage() {
	if a.layout.Focus.Get() != state.FocusFiles {
		a.footer.SetNotice("line staging needs a file diff", true)
		return
	}
	if len(a.files.MarkedChanges()) > 0 {
		a.footer.SetNotice("clear marks to stage lines", true)
		return
	}
	selection, ok := a.files.Selection()
	if !ok || selection.Dir {
		a.footer.SetNotice("select a single file diff", true)
		return
	}
	change := selection.Change
	picks := a.preview.PickedLines()
	if len(picks) == 0 {
		picks = a.preview.HunkPicks()
	}
	if len(picks) == 0 {
		a.footer.SetNotice("nothing to stage here", true)
		return
	}
	a.preview.ClearSelection()
	if change.Code == '?' {
		a.gitOp("stage", func() error { return a.repo.Stage(change.Path) }, "staged "+change.Path)
		return
	}
	patch, ok := components.BuildStagePatch(a.preview.Lines(), picks)
	if !ok {
		a.footer.SetNotice("nothing to stage here", true)
		return
	}
	reverse := change.Staged
	a.run(func() {
		if err := a.repo.ApplyCached(patch, reverse); err != nil {
			a.footer.SetNotice("apply: "+err.Error(), true)
			return
		}
		a.refreshCore()
		if reverse {
			a.footer.SetNotice("unstaged lines", false)
			return
		}
		a.footer.SetNotice("staged lines", false)
	})
}

func (a *App) applyLineDiscard() {
	if a.layout.Focus.Get() != state.FocusFiles {
		a.footer.SetNotice("line discard needs a file diff", true)
		return
	}
	if len(a.files.MarkedChanges()) > 0 {
		a.footer.SetNotice("clear marks to discard lines", true)
		return
	}
	selection, ok := a.files.Selection()
	if !ok || selection.Dir {
		a.footer.SetNotice("select a single file diff", true)
		return
	}
	change := selection.Change
	if change.Code == '?' {
		a.footer.SetNotice("untracked file: discard from the files panel", true)
		return
	}
	picks := a.preview.PickedLines()
	if len(picks) == 0 {
		picks = a.preview.HunkPicks()
	}
	if len(picks) == 0 {
		a.footer.SetNotice("nothing to discard here", true)
		return
	}
	patch, ok := components.BuildStagePatch(a.preview.Lines(), picks)
	if !ok {
		a.footer.SetNotice("nothing to discard here", true)
		return
	}
	message := fmt.Sprintf("Discard %d lines from %s? This cannot be undone.", len(picks), change.Path)
	a.confirm("Discard lines", message, func() {
		a.preview.ClearSelection()
		a.run(func() {
			if change.Staged {
				if err := a.repo.ApplyCached(patch, true); err != nil {
					a.footer.SetNotice("discard: "+err.Error(), true)
					return
				}
				if err := a.repo.ApplyWorktree(patch, true); err != nil {
					a.footer.SetNotice("discard: "+err.Error(), true)
					return
				}
			} else if err := a.repo.ApplyWorktree(patch, true); err != nil {
				a.footer.SetNotice("discard: "+err.Error(), true)
				return
			}
			a.refreshCore()
			a.footer.SetNotice("discarded lines from "+change.Path, false)
		})
	})
}

func (a *App) OnKey(key ranch.Key) bool {
	if a.home.Get() {
		return a.homeKey(key)
	}
	if a.settings.Get() {
		return a.settingsKey(key)
	}
	if a.cmdline.Active.Get() {
		return a.cmdlineKey(key)
	}
	if a.branchView.Get() {
		return a.branchViewKey(key)
	}
	if a.lineMode.Load() {
		return a.lineKey(key)
	}
	if a.reviewMode.Load() {
		return a.reviewKey(key)
	}
	if key.Mods == ranch.ModCtrl && key.Code == 'c' {
		ranch.Quit()
		return true
	}
	if a.pending != "" && time.Since(a.pendingAt) > pendingTimeout {
		a.clearPending()
	}
	if a.pending != "" {
		next := a.pending + " " + keySig(key)
		if action, ok := a.keys.table[next]; ok {
			a.clearPending()
			if !a.actionAllowed(action) {
				return false
			}
			return a.runAction(action)
		}
		if a.keys.prefixes[next] {
			a.pending = next
			a.pendingAt = time.Now()
			a.footer.SetLeader(a.keys.display(next), a.keys.continuations(next))
			return true
		}
		a.clearPending()
		return true
	}
	if !a.footer.Editing() && a.keys.prefixes[keySig(key)] {
		a.pending = keySig(key)
		a.pendingAt = time.Now()
		a.footer.SetLeader(a.keys.display(a.pending), a.keys.continuations(a.pending))
		return true
	}
	action, ok := a.keys.table[keySig(key)]
	if !ok {
		return false
	}
	if !a.actionAllowed(action) {
		return false
	}
	return a.runAction(action)
}

func (a *App) clearPending() {
	a.pending = ""
	a.footer.SetLeader("", "")
}

func (a *App) toggleExpand() {
	a.layout.Expanded.Set(!a.layout.Expanded.Get())
}

func (a *App) refreshHints() {
	actions := []string{"stage", "create", "discard", "commit", "mark", "review_file", "help"}
	var overrides map[string]string
	if a.layout.Focus.Get() == state.FocusFiles {
		overrides = map[string]string{"create": "stage all"}
	}
	switch a.layout.Focus.Get() {
	case state.FocusBranches:
		actions = []string{"enter", "create", "delete_branch", "branch_menu", "fetch", "help"}
	case state.FocusCommits:
		actions = []string{"enter", "create", "undo", "redo", "filter", "help"}
	}
	if a.branchView.Get() {
		a.footer.SetHints([]string{"j/k move", "enter checkout", "a create", "d delete", "b menu", "/ filter", "esc back"})
		return
	}
	if a.lineMode.Load() {
		a.footer.SetHints([]string{"j/k move", "v range", "x pick", "space apply", "esc exit"})
		return
	}
	if a.reviewMode.Load() {
		a.footer.SetHints([]string{"c comment", "t severity", "r status", "n/p next", "V verdict", "i summary", "e export", "y copy", "w save", "esc/h exit"})
		return
	}
	a.footer.SetHints(a.keys.hints(actions, overrides))
}

func firstLine(text string) string {
	line, _, _ := strings.Cut(text, "\n")
	return line
}
