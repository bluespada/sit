package app

import (
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/bluespada/ranch"
	"github.com/bluespada/sit/internal/components"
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
	Log(limit int) ([]git.Commit, error)
	Diff(change git.Change) (string, error)
	Show(hash string) (string, error)
	BranchLog(name string) (string, error)
	ReadImage(path string) (string, error)
	Stage(path string) error
	Unstage(path string) error
	DiscardWorktree(path string) error
	DiscardAll(path string) error
	DiscardUntracked(path string) error
	Commit(message string) error
	Checkout(name string) error
}

type App struct {
	ranch.StateSet
	repo     Repo
	repoName string
	layout   *state.Layout
	header   *components.Header
	files    *components.Files
	branches *components.Branches
	commits  *components.Commits
	preview  *components.Preview
	footer   *components.Footer
	menu     *components.Menu

	previewSeq   atomic.Uint64
	previewStop  func()
	previewAfter func(d time.Duration, fn func()) (stop func())
	helpOpen     atomic.Bool
	menuOpen     atomic.Bool
	menuPick     func(int)
	jobs         chan func()
	stop         chan struct{}
	tickerStop   chan struct{}
	watcher      *watch.Watcher
}

func New(repo Repo, repoName string) (*App, error) {
	a := &App{repo: repo, repoName: repoName, layout: state.NewLayout()}
	a.previewAfter = func(d time.Duration, fn func()) func() {
		timer := time.AfterFunc(d, fn)
		return func() { timer.Stop() }
	}
	a.header = components.NewHeader(a.layout)
	a.files = components.NewFiles(a.layout, a.selectFile, a.ResizeSidebar)
	a.branches = components.NewBranches(a.layout, a.selectBranch, a.ResizeSidebar)
	a.commits = components.NewCommits(a.layout, a.selectCommit, a.ResizeSidebar)
	a.preview = components.NewPreview(a.layout, a.ScrollPreview, a.ScrollPreviewTo)
	a.footer = components.NewFooter(a.layout, a.SetDraft, a.toggleHelp)
	a.menu = components.NewMenu()

	a.Use(&a.layout.Focus)
	a.Use(&a.layout.SidebarWidth)
	a.Use(&a.layout.Width)
	a.Use(&a.layout.Height)
	a.Use(&a.layout.FilesHeight)
	a.Use(&a.layout.BranchesHeight)
	a.Use(&a.layout.CommitsHeight)
	a.header.Bind(&a.StateSet)
	a.files.Bind(&a.StateSet)
	a.branches.Bind(&a.StateSet)
	a.commits.Bind(&a.StateSet)
	a.preview.Bind(&a.StateSet)
	a.footer.Bind(&a.StateSet)
	a.menu.Bind(&a.StateSet)

	a.refreshCore()
	return a, nil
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
	commits, err := a.repo.Log(logLimit)
	if err != nil {
		a.footer.SetNotice("commits: "+err.Error(), true)
		return
	}
	a.header.Set(components.HeaderInfo{
		RepoName: a.repoName,
		Branch:   status.Branch,
		Head:     head,
		Upstream: status.Upstream,
		Ahead:    status.Ahead,
		Behind:   status.Behind,
		Detached: status.Detached,
		Unborn:   status.Unborn,
	})
	a.files.SetChanges(status.Changes)
	br := make([]components.Branch, 0, len(branches))
	for _, b := range branches {
		br = append(br, components.Branch{Name: b.Name, Current: b.Current})
	}
	a.branches.SetItems(br)
	cm := make([]components.Commit, 0, len(commits))
	tracking := status.Upstream != "" && !status.Detached
	for i, c := range commits {
		pushed := tracking && i >= status.Ahead
		cm = append(cm, components.Commit{Hash: c.Hash, Subject: c.Subject, Pushed: pushed})
	}
	a.commits.SetItems(cm)
	if a.footer.Notice().Error {
		a.footer.ClearNotice()
	}
	v := a.buildPreview()
	a.applyPreview(v, false)
}

func (a *App) applyPreview(v previewData, reset bool) {
	if v.image != "" {
		a.preview.SetImage(v.title, v.image)
		return
	}
	a.preview.Set(v.title, v.lines, reset)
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
			text, err := a.repo.BranchLog(b.Name)
			if err != nil {
				a.footer.SetNotice(err.Error(), true)
				return previewData{title: title}
			}
			return previewData{title: title, lines: components.HighlightDiff(text, "")}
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
	a.requestPreview(true)
}

func (a *App) selectFile() {
	a.layout.Focus.Set(state.FocusFiles)
	a.requestPreview(true)
}

func (a *App) selectBranch(index int) {
	a.layout.Focus.Set(state.FocusBranches)
	a.branches.Select(index)
	a.requestPreview(true)
}

func (a *App) selectCommit(index int) {
	a.layout.Focus.Set(state.FocusCommits)
	a.commits.Select(index)
	a.requestPreview(true)
}

func (a *App) toggleStage() {
	if a.layout.Focus.Get() != state.FocusFiles {
		return
	}
	if a.files.Activate() {
		a.requestPreview(true)
		return
	}
	c, ok := a.files.Selected()
	if !ok {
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

func (a *App) enter() {
	if a.footer.Editing() {
		a.commit()
		return
	}
	switch a.layout.Focus.Get() {
	case state.FocusFiles:
		if a.files.Activate() {
			a.requestPreview(true)
			return
		}
		a.toggleStage()
	case state.FocusBranches:
		a.checkout()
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
	if !a.files.HasStaged() {
		a.footer.SetNotice("nothing staged to commit", true)
		return
	}
	a.footer.ClearNotice()
	a.footer.SetEditing(true)
}

func (a *App) commit() {
	message := strings.TrimSpace(a.footer.Draft())
	if message == "" {
		a.footer.SetNotice("commit message is empty", true)
		return
	}
	a.run(func() {
		if err := a.repo.Commit(message); err != nil {
			a.footer.SetNotice("commit: "+err.Error(), true)
			return
		}
		a.footer.SetEditing(false)
		a.footer.SetDraft("")
		a.refreshCore()
		a.footer.SetNotice("committed: "+firstLine(message), false)
	})
}

func (a *App) escape() {
	if a.footer.Editing() {
		a.footer.SetEditing(false)
		a.footer.SetDraft("")
		a.footer.SetNotice("commit cancelled", false)
		return
	}
	ranch.Quit()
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

func (a *App) ScrollPreviewTo(fraction float64) { a.preview.ScrollTo(fraction) }

func (a *App) Keybinds() []ranch.Keybind {
	if a.helpOpen.Load() {
		return []ranch.Keybind{
			{Keys: []ranch.KeyCode{ranch.KeyEsc, '?', 'q', 'Q'}, Handler: a.toggleHelp},
			{Mods: ranch.ModCtrl, Key: 'c', Handler: ranch.Quit},
		}
	}
	if a.menuOpen.Load() {
		return []ranch.Keybind{
			{Keys: []ranch.KeyCode{ranch.KeyDown, 'j'}, Handler: func() { a.menu.Move(1) }},
			{Keys: []ranch.KeyCode{ranch.KeyUp, 'k'}, Handler: func() { a.menu.Move(-1) }},
			{Key: ranch.KeyEnter, Handler: a.menuAccept},
			{Keys: []ranch.KeyCode{ranch.KeyEsc, 'q'}, Handler: a.menuCancel},
			{Mods: ranch.ModCtrl, Key: 'c', Handler: ranch.Quit},
		}
	}
	return []ranch.Keybind{
		{Keys: []ranch.KeyCode{ranch.KeyDown, 'j'}, Handler: func() { a.move(1) }},
		{Keys: []ranch.KeyCode{ranch.KeyUp, 'k'}, Handler: func() { a.move(-1) }},
		{Keys: []ranch.KeyCode{ranch.KeyHome, 'g'}, Handler: func() { a.jump(true) }},
		{Mods: ranch.ModShift, Keys: []ranch.KeyCode{ranch.KeyEnd, ranch.KeyG}, Handler: func() { a.jump(false) }},
		{Key: ranch.KeyTab, Handler: func() { a.setFocus(a.layout.Focus.Get().Next()) }},
		{Mods: ranch.ModShift, Key: ranch.KeyTab, Handler: func() { a.setFocus(a.layout.Focus.Get().Prev()) }},
		{Key: '1', Handler: func() { a.setFocus(state.FocusFiles) }},
		{Key: '2', Handler: func() { a.setFocus(state.FocusBranches) }},
		{Key: '3', Handler: func() { a.setFocus(state.FocusCommits) }},
		{Key: ranch.KeySpace, Handler: a.toggleStage},
		{Key: 'c', Handler: a.startCommit},
		{Key: ranch.KeyEnter, Handler: a.enter},
		{Key: ranch.KeyEsc, Handler: a.escape},
		{Keys: []ranch.KeyCode{'q', 'Q'}, Handler: ranch.Quit},
		{Mods: ranch.ModCtrl, Key: 'c', Handler: ranch.Quit},
		{Key: 'r', Handler: a.refresh},
		{Key: 'd', Handler: a.openDiscardMenu},
		{Key: '[', Handler: func() { a.ResizeSidebar(-2) }},
		{Key: ']', Handler: func() { a.ResizeSidebar(2) }},
		{Key: '?', Handler: a.toggleHelp},
		{Mods: ranch.ModShift, Key: ranch.KeyJ, Handler: func() { a.ScrollPreview(1) }},
		{Mods: ranch.ModShift, Key: ranch.KeyK, Handler: func() { a.ScrollPreview(-1) }},
		{Key: ranch.KeyPgDown, Handler: func() { a.ScrollPreview(10) }},
		{Key: ranch.KeyPgUp, Handler: func() { a.ScrollPreview(-10) }},
	}
}

func firstLine(text string) string {
	line, _, _ := strings.Cut(text, "\n")
	return line
}

func clamp(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
