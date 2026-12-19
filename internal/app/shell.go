package app

import (
	"time"

	"github.com/bluespada/ranch"
	"github.com/bluespada/sit/internal/components"
	"github.com/bluespada/sit/internal/state"
	"github.com/bluespada/sit/internal/util/git"
	"github.com/bluespada/sit/internal/util/watch"
)

func (a *App) Render() ranch.Element {
	size := ranch.TerminalSize()
	width, height := size.Width, size.Height
	if width <= 0 {
		width = 100
	}
	if height <= 0 {
		height = 30
	}
	if a.layout.Width.Get() != width || a.layout.Height.Get() != height {
		a.layout.Width.Set(width)
		a.layout.Height.Set(height)
	}
	sidebarWidth := state.ClampSidebarWidth(ranch.UseField(a.layout.SidebarWidth.Field()))
	if sidebarWidth > width-21 {
		sidebarWidth = max(width-21, 10)
	}
	bodyHeight := max(height-2, 3)
	changes := ranch.UseField(a.files.ChangesField())
	branches := ranch.UseField(a.branches.ItemsField())
	commits := ranch.UseField(a.commits.ItemsField())
	filesH, branchesH, commitsH, spacerH := components.SidebarHeights(
		bodyHeight,
		components.FileRowCount(changes, ranch.UseField(a.files.CollapsedField())),
		len(branches),
		len(commits),
	)
	if a.layout.FilesHeight.Get() != filesH {
		a.layout.FilesHeight.Set(filesH)
	}
	if a.layout.BranchesHeight.Get() != branchesH {
		a.layout.BranchesHeight.Set(branchesH)
	}
	if a.layout.CommitsHeight.Get() != commitsH {
		a.layout.CommitsHeight.Set(commitsH)
	}

	spacer := ranch.Box{
		Style: ranch.BoxStyle{
			Width:  sidebarWidth,
			Height: spacerH,
		},
	}
	sidebar := ranch.Box{
		Style: ranch.BoxStyle{
			Flex:   ranch.StyleFlexCol,
			Width:  sidebarWidth,
			Height: bodyHeight,
		},
		Children: []ranch.Element{a.files.Scope(), spacer, a.branches.Scope(), a.commits.Scope()},
	}
	body := ranch.Box{
		Style: ranch.BoxStyle{
			Flex:   ranch.StyleFlexRow,
			Gap:    1,
			Width:  width,
			Height: bodyHeight,
		},
		Children: []ranch.Element{sidebar, a.preview.Scope()},
	}
	return ranch.Box{
		Style: ranch.BoxStyle{
			Flex:   ranch.StyleFlexCol,
			Width:  width,
			Height: height,
		},
		Children: []ranch.Element{a.header.Scope(), body, a.footer.Scope()},
	}
}

func (a *App) ResizeSidebar(delta int) {
	width := state.ClampSidebarWidth(a.layout.SidebarWidth.Get() + delta)
	a.layout.SidebarWidth.Set(width)
}

func (a *App) EnableAsync() {
	if a.jobs != nil {
		return
	}
	a.jobs = make(chan func(), 64)
	a.stop = make(chan struct{})
	go func() {
		for {
			select {
			case fn := <-a.jobs:
				fn()
			case <-a.stop:
				return
			}
		}
	}()
}

type watchRepo interface {
	Root() string
	GitDir() (string, error)
}

func (a *App) OnMount() {
	if a.jobs == nil {
		return
	}
	if wr, ok := a.repo.(watchRepo); ok {
		gitDir, err := wr.GitDir()
		if err == nil {
			w, err := watch.New(wr.Root(), gitDir, func() {
				a.run(func() { a.refreshCore() })
			})
			if err == nil {
				a.watcher = w
				return
			}
		}
	}
	if a.tickerStop != nil {
		return
	}
	a.tickerStop = make(chan struct{})
	go func() {
		ticker := time.NewTicker(refreshInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				a.run(func() { a.refreshCore() })
			case <-a.tickerStop:
				return
			}
		}
	}()
}

func (a *App) OnUnmount() {
	if a.watcher != nil {
		_ = a.watcher.Close()
	}
	if a.tickerStop != nil {
		select {
		case <-a.tickerStop:
		default:
			close(a.tickerStop)
		}
	}
	if a.stop != nil {
		select {
		case <-a.stop:
		default:
			close(a.stop)
		}
	}
}

func (a *App) sync() {
	if a.jobs == nil {
		return
	}
	done := make(chan struct{})
	select {
	case a.jobs <- func() { close(done) }:
	case <-a.stop:
		return
	}
	<-done
}

func (a *App) toggleHelp() {
	if a.helpOpen.Load() {
		ranch.NavPop(nil)
		return
	}
	if !a.helpOpen.CompareAndSwap(false, true) {
		return
	}
	go func() {
		defer a.helpOpen.Store(false)
		_, _ = ranch.NavModal(components.HelpModal(), nil)
	}()
}

type menuChoice struct {
	label string
	run   func()
}

func (a *App) openDiscardMenu() {
	if a.layout.Focus.Get() != state.FocusFiles {
		return
	}
	c, ok := a.files.Selected()
	if !ok {
		return
	}
	choices := a.discardChoices(c)
	labels := make([]string, len(choices))
	for i := range choices {
		labels[i] = choices[i].label
	}
	a.openMenu("Discard · "+c.Path, labels, func(i int) {
		if i >= 0 && i < len(choices) {
			choices[i].run()
		}
	})
}

func (a *App) discardChoices(c git.Change) []menuChoice {
	path := c.Path
	if c.Code == '?' && !c.Staged {
		return []menuChoice{{
			label: "Delete untracked file",
			run: func() {
				if err := a.repo.DiscardUntracked(path); err != nil {
					a.footer.SetNotice("discard: "+err.Error(), true)
					return
				}
				a.refreshCore()
				a.footer.SetNotice("deleted "+path, false)
			},
		}}
	}
	if c.Staged {
		return []menuChoice{
			{
				label: "Unstage (keep changes)",
				run: func() {
					if err := a.repo.Unstage(path); err != nil {
						a.footer.SetNotice("unstage: "+err.Error(), true)
						return
					}
					a.refreshCore()
					a.footer.SetNotice("unstaged "+path, false)
				},
			},
			{
				label: "Discard staged changes",
				run: func() {
					if err := a.repo.DiscardAll(path); err != nil {
						a.footer.SetNotice("discard: "+err.Error(), true)
						return
					}
					a.refreshCore()
					a.footer.SetNotice("discarded "+path, false)
				},
			},
		}
	}
	return []menuChoice{{
		label: "Discard unstaged changes",
		run: func() {
			if err := a.repo.DiscardWorktree(path); err != nil {
				a.footer.SetNotice("discard: "+err.Error(), true)
				return
			}
			a.refreshCore()
			a.footer.SetNotice("discarded "+path, false)
		},
	}}
}

func (a *App) openMenu(title string, options []string, onPick func(int)) {
	if a.menuOpen.Load() || a.helpOpen.Load() {
		return
	}
	if !a.menuOpen.CompareAndSwap(false, true) {
		return
	}
	a.menu.Set(title, options)
	a.menuPick = onPick
	go func() {
		defer a.menuOpen.Store(false)
		_, _ = ranch.NavModal(a.menu, nil)
	}()
}

func (a *App) menuAccept() {
	pick := a.menuPick
	index := a.menu.Selected()
	ranch.NavPop(true)
	a.menuOpen.Store(false)
	if pick == nil {
		return
	}
	a.run(func() { pick(index) })
}

func (a *App) menuCancel() {
	ranch.NavPop(nil)
	a.menuOpen.Store(false)
}
