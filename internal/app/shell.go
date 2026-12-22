package app

import (
	"fmt"
	"strings"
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
		if !a.home.Get() && a.jobs != nil {
			a.requestPreview(false)
		}
	}
	a.renderTick.Use()
	if a.home.Use() {
		return a.renderHome(width, height)
	}
	if a.settings.Use() {
		return a.settingsUI.Render()
	}
	sidebarWidth := components.SidebarWidth(width, a.layout.SidebarWidth.Use())
	cmdActive := a.cmdline.Active.Use()
	sugWidth := width
	var sugBox ranch.Element
	sugHeight := 0
	if cmdActive {
		if box, boxH, ok := a.cmdline.Suggestions(sugWidth, 8); ok {
			sugBox = box
			sugHeight = boxH
		}
	}
	bodyH := max(components.BodyHeight(height)-sugHeight, 3)
	changes := a.files.ChangesStore().Use()
	branches := a.branches.ItemsStore().Use()
	commits := a.commits.ItemsStore().Use()
	filesH, branchesH, commitsH := components.SidebarHeights(
		bodyH,
		components.FileRowCount(changes, a.files.CollapsedStore().Use()),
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
	expanded := a.layout.Expanded.Use()
	var body ranch.Element
	if a.branchView.Use() {
		body = ranch.Box{
			Style:    ranch.BoxStyle{Flex: ranch.StyleFlexRow, Width: width, Height: bodyH},
			Children: []ranch.Element{ranch.Mount(a.branchVw)},
		}
	} else if expanded {
		body = ranch.Box{
			Style:    ranch.BoxStyle{Flex: ranch.StyleFlexRow, Width: width, Height: bodyH},
			Children: []ranch.Element{a.expandedPanel(width, bodyH)},
		}
	} else if components.IsCompactWidth(width) {
		body = ranch.Box{
			Style:    ranch.BoxStyle{Flex: ranch.StyleFlexRow, Width: width, Height: bodyH},
			Children: []ranch.Element{ranch.Mount(a.preview)},
		}
	} else {
		limit := components.SidebarMaxWidth(width)
		sidebar := ranch.Box{
			Style: ranch.BoxStyle{
				Flex:     ranch.StyleFlexCol,
				Width:    sidebarWidth,
				Height:   bodyH,
				MinWidth: min(state.MinSidebarWidth, limit),
				MaxWidth: limit,
			},
			Resize: ranch.ResizeRight,
			OnResize: func(size ranch.Size) {
				a.layout.SidebarWidth.Set(state.ClampSidebarWidth(size.Width))
			},
			Children: []ranch.Element{ranch.Mount(a.files), ranch.Mount(a.branches), ranch.Mount(a.commits)},
		}
		body = ranch.Box{
			Style: ranch.BoxStyle{
				Flex:   ranch.StyleFlexRow,
				Width:  width,
				Height: bodyH,
			},
			Children: []ranch.Element{sidebar, ranch.Mount(a.preview)},
		}
	}
	children := []ranch.Element{ranch.Mount(a.header), body}
	if sugBox != nil {
		children = append(children, sugBox)
	}
	if cmdActive {
		children = append(children, a.cmdline.Render(width))
	} else {
		children = append(children, ranch.Mount(a.footer))
	}
	return ranch.Box{
		Style: ranch.BoxStyle{
			Flex:   ranch.StyleFlexCol,
			Width:  width,
			Height: height,
		},
		Children: children,
	}
}

func (a *App) expandedPanel(width, height int) ranch.Element {
	var content ranch.Element
	switch a.layout.Focus.Get() {
	case state.FocusBranches:
		content = ranch.Mount(a.branches)
	case state.FocusCommits:
		content = ranch.Mount(a.commits)
	case state.FocusFiles:
		content = ranch.Mount(a.files)
	default:
		content = ranch.Mount(a.preview)
	}
	return ranch.Box{
		Style:    ranch.BoxStyle{Flex: ranch.StyleFlexCol, Width: width, Height: height},
		Children: []ranch.Element{content},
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
	a.watchMu.Lock()
	if a.watchStart || a.unmounted {
		a.watchMu.Unlock()
		return
	}
	a.watchStart = true
	a.watchMu.Unlock()
	go a.startWatch()
}

func (a *App) startWatch() {
	if wr, ok := a.repo.(watchRepo); ok {
		gitDir, err := wr.GitDir()
		if err == nil {
			w, err := watch.New(wr.Root(), gitDir, func() {
				a.run(func() {
					a.reloadReview()
					a.refreshCore()
				})
			})
			if err == nil {
				a.watchMu.Lock()
				if a.unmounted {
					a.watchMu.Unlock()
					_ = w.Close()
					return
				}
				a.watcher = w
				a.watchMu.Unlock()
				return
			}
		}
	}
	a.startTicker()
}

func (a *App) startTicker() {
	a.watchMu.Lock()
	if a.unmounted || a.tickerStop != nil {
		a.watchMu.Unlock()
		return
	}
	stop := make(chan struct{})
	a.tickerStop = stop
	a.watchMu.Unlock()
	go func() {
		ticker := time.NewTicker(refreshInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				a.run(func() { a.refreshCore() })
			case <-stop:
				return
			}
		}
	}()
}

func (a *App) OnUnmount() {
	a.watchMu.Lock()
	a.unmounted = true
	w := a.watcher
	a.watcher = nil
	tickerStop := a.tickerStop
	a.watchMu.Unlock()
	if w != nil {
		_ = w.Close()
	}
	if tickerStop != nil {
		select {
		case <-tickerStop:
		default:
			close(tickerStop)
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
	context := strings.ToLower(a.layout.Focus.Get().Title())
	if a.branchView.Get() {
		context = "branches"
	}
	if a.lineMode.Load() {
		context = "line"
	}
	if a.reviewMode.Load() {
		context = "review"
	}
	ranch.ShowModal(ranch.Modal{Content: components.HelpModal{Context: context}})
}

type menuChoice struct {
	label string
	run   func()
}

func (a *App) openDiscardMenu() {
	if a.layout.Focus.Get() != state.FocusFiles {
		return
	}
	if marked := a.files.MarkedChanges(); len(marked) > 0 {
		a.openMarkedMenu(marked)
		return
	}
	c, ok := a.files.Selected()
	if !ok {
		return
	}
	choices := a.discardChoices(c)
	a.openMenu("Discard · "+c.Path, labelsOf(choices), func(i int) {
		if i >= 0 && i < len(choices) {
			choices[i].run()
		}
	})
}

func labelsOf(choices []menuChoice) []string {
	labels := make([]string, len(choices))
	for i := range choices {
		labels[i] = choices[i].label
	}
	return labels
}

func (a *App) openMarkedMenu(marked []git.Change) {
	choices := []menuChoice{{
		label: fmt.Sprintf("Discard %d marked changes", len(marked)),
		run:   func() { a.discardMarked(marked) },
	}}
	staged := 0
	for _, c := range marked {
		if c.Staged {
			staged++
		}
	}
	if staged > 0 {
		choices = append(choices, menuChoice{
			label: fmt.Sprintf("Unstage %d marked files", staged),
			run: func() {
				a.run(func() {
					for _, c := range marked {
						if !c.Staged {
							continue
						}
						if err := a.repo.Unstage(c.Path); err != nil {
							a.footer.SetNotice("unstage: "+err.Error(), true)
							return
						}
					}
					a.files.ClearMarks()
					a.refreshCore()
					a.footer.SetNotice(fmt.Sprintf("unstaged %d files", staged), false)
				})
			},
		})
	}
	a.openMenu(fmt.Sprintf("Marked · %d files", len(marked)), labelsOf(choices), func(i int) {
		if i >= 0 && i < len(choices) {
			choices[i].run()
		}
	})
}

func (a *App) discardMarked(marked []git.Change) {
	a.run(func() {
		for _, c := range marked {
			var err error
			switch {
			case c.Staged:
				err = a.repo.DiscardAll(c.Path)
			case c.Code == '?':
				err = a.repo.DiscardUntracked(c.Path)
			default:
				err = a.repo.DiscardWorktree(c.Path)
			}
			if err != nil {
				a.footer.SetNotice("discard: "+err.Error(), true)
				return
			}
		}
		a.files.ClearMarks()
		a.refreshCore()
		a.footer.SetNotice(fmt.Sprintf("discarded %d files", len(marked)), false)
	})
}

func (a *App) discardChoices(c git.Change) []menuChoice {
	path := c.Path
	if c.Code == '?' && !c.Staged {
		return []menuChoice{{
			label: "Delete untracked file",
			run: func() {
				a.run(func() {
					if err := a.repo.DiscardUntracked(path); err != nil {
						a.footer.SetNotice("discard: "+err.Error(), true)
						return
					}
					a.refreshCore()
					a.footer.SetNotice("deleted "+path, false)
				})
			},
		}}
	}
	if c.Staged {
		return []menuChoice{
			{
				label: "Unstage (keep changes)",
				run: func() {
					a.run(func() {
						if err := a.repo.Unstage(path); err != nil {
							a.footer.SetNotice("unstage: "+err.Error(), true)
							return
						}
						a.refreshCore()
						a.footer.SetNotice("unstaged "+path, false)
					})
				},
			},
			{
				label: "Discard staged changes",
				run: func() {
					a.run(func() {
						if err := a.repo.DiscardAll(path); err != nil {
							a.footer.SetNotice("discard: "+err.Error(), true)
							return
						}
						a.refreshCore()
						a.footer.SetNotice("discarded "+path, false)
					})
				},
			},
		}
	}
	return []menuChoice{{
		label: "Discard unstaged changes",
		run: func() {
			a.run(func() {
				if err := a.repo.DiscardWorktree(path); err != nil {
					a.footer.SetNotice("discard: "+err.Error(), true)
					return
				}
				a.refreshCore()
				a.footer.SetNotice("discarded "+path, false)
			})
		},
	}}
}

func (a *App) openMenu(title string, options []string, onPick func(int)) {
	a.menu.Set(title, options)
	ranch.ShowModal(ranch.Modal{
		Content: a.menu,
		OnClose: func(result any) {
			index, ok := result.(int)
			if !ok || onPick == nil {
				return
			}
			onPick(index)
		},
	})
}
