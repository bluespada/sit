package app

import (
	"fmt"
	"path/filepath"

	"github.com/bluespada/ranch"
	"github.com/bluespada/sit/internal/components"
	"github.com/bluespada/sit/internal/state"
)

func (a *App) openBranchView() {
	a.layout.Focus.Set(state.FocusBranches)
	a.branchView.Set(true)
	a.branchVw.Select(a.branches.Cursor())
	a.refreshHints()
	a.footer.ClearNotice()
}

func (a *App) exitBranchView() {
	a.branchView.Set(false)
	a.branches.Select(a.branchVw.CursorIndex())
	a.refreshHints()
	a.footer.ClearNotice()
}

func (a *App) moveBranchView(delta int) {
	a.branchVw.Move(delta)
	a.branches.Select(a.branchVw.CursorIndex())
}

func (a *App) branchViewKey(key ranch.Key) bool {
	if isEscapeKey(key) {
		a.exitBranchView()
		return true
	}
	if key.Mods == ranch.ModShift && key.Code == 'g' {
		a.branchVw.Jump(false)
		a.branches.Select(a.branchVw.CursorIndex())
		return true
	}
	if key.Mods != 0 {
		return false
	}
	switch key.Code {
	case ranch.KeyDown, 'j':
		a.moveBranchView(1)
	case ranch.KeyUp, 'k':
		a.moveBranchView(-1)
	case 'g', ranch.KeyHome:
		a.branchVw.Jump(true)
		a.branches.Select(a.branchVw.CursorIndex())
	case ranch.KeyEnd:
		a.branchVw.Jump(false)
		a.branches.Select(a.branchVw.CursorIndex())
	case ranch.KeyEnter, ranch.KeySpace:
		a.checkout()
	case 'a':
		a.openCreateEditor(false, "")
	case 'd':
		a.deleteSelectedBranch()
	case 'b':
		a.openBranchMenu()
	case '/':
		a.startBranchFilter()
	case '?':
		a.toggleHelp()
	}
	return true
}

func (a *App) startBranchFilter() {
	a.prompt("Filter branches", a.branchFilter, func(value string) {
		a.branchFilter = value
		a.applyBranchFilter()
		if a.branchFilter == "" {
			a.footer.SetNotice("filter cleared", false)
			return
		}
		a.footer.SetNotice(fmt.Sprintf("filter: %s (%d)", a.branchFilter, len(a.branches.Items())), false)
	})
}

func (a *App) contextCreate() {
	switch a.layout.Focus.Get() {
	case state.FocusBranches:
		a.openCreateEditor(false, "")
	case state.FocusFiles:
		a.toggleStageFolder("")
	case state.FocusCommits:
		commit, ok := a.commits.Selected()
		if !ok {
			return
		}
		a.openCreateEditor(false, commit.Hash)
	}
}

func (a *App) openCreateEditor(worktree bool, base string) {
	editor := components.NewCreateEditor(a.worktreeDir, worktree)
	editor.Base = base
	if base != "" {
		editor.BranchOnly = true
	}
	ranch.ShowModal(ranch.Modal{
		Content: editor,
		OnClose: func(result any) {
			draft, ok := result.(components.CreateDraft)
			if !ok {
				return
			}
			a.createFromDraft(draft, base)
		},
	})
}

func (a *App) createFromDraft(draft components.CreateDraft, base string) {
	if !draft.Worktree {
		if base != "" {
			a.gitOp("branch", func() error { return a.repo.CreateBranchAt(draft.Name, base) }, "switched to "+draft.Name+" at "+base)
			return
		}
		a.gitOp("branch", func() error { return a.repo.CreateBranch(draft.Name) }, "switched to "+draft.Name)
		return
	}
	path := draft.Path
	if !filepath.IsAbs(path) {
		path = filepath.Join(a.repo.Root(), path)
	}
	exists := false
	for _, b := range a.allBranches {
		if b.Name == draft.Name {
			exists = true
			break
		}
	}
	message := fmt.Sprintf("Create worktree at %s on new branch %s?", draft.Path, draft.Name)
	if base != "" {
		message = fmt.Sprintf("Create worktree at %s on new branch %s at %s?", draft.Path, draft.Name, base)
	}
	if exists {
		message = fmt.Sprintf("Create worktree at %s on existing branch %s?", draft.Path, draft.Name)
	}
	a.confirm("Create worktree", message, func() {
		a.gitOp("worktree", func() error { return a.repo.WorktreeAdd(path, draft.Name, !exists, base) }, "worktree "+draft.Path+" on "+draft.Name)
	})
}

func (a *App) worktreePath(branch components.Branch) string {
	if branch.Worktree == "" {
		return ""
	}
	if branch.Worktree == "." {
		return a.repo.Root()
	}
	return filepath.Join(a.repo.Root(), branch.Worktree)
}

func (a *App) removeWorktree(branch components.Branch) {
	path := a.worktreePath(branch)
	if path == "" {
		a.footer.SetNotice("no worktree for "+branch.Name, true)
		return
	}
	a.confirm("Remove worktree", fmt.Sprintf("Remove worktree %s? The branch %s is kept.", branch.Worktree, branch.Name), func() {
		a.gitOp("worktree", func() error { return a.repo.WorktreeRemove(path, false) }, "removed worktree "+branch.Worktree)
	})
}

func (a *App) pruneWorktrees() {
	a.confirm("Prune worktrees", "Prune stale worktree entries?", func() {
		a.gitOp("worktree", func() error { return a.repo.WorktreePrune() }, "pruned worktrees")
	})
}
