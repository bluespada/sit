package app

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/bluespada/ranch"
	"github.com/bluespada/sit/internal/components"
	"github.com/bluespada/sit/internal/util/git"
)

func (a *App) gitOp(name string, fn func() error, done string) {
	a.run(func() {
		if err := fn(); err != nil {
			a.footer.SetNotice(name+": "+err.Error(), true)
			return
		}
		a.refreshCore()
		a.footer.SetNotice(done, false)
	})
}

func (a *App) fetch() {
	a.gitOp("fetch", a.repo.Fetch, "fetched")
}

func (a *App) push() {
	info := a.header.Info()
	if info.Upstream == "" && info.Branch != "" {
		branch := info.Branch
		a.confirm("Push upstream", fmt.Sprintf("Push %s to origin and set its upstream?", branch), func() {
			a.gitOp("push", func() error { return a.repo.PushUpstream(branch) }, "pushed "+branch+" · upstream origin/"+branch)
		})
		return
	}
	a.gitOp("push", a.repo.Push, "pushed")
}

func (a *App) pull() {
	a.gitOp("pull", a.repo.Pull, "pulled")
}

func (a *App) branchNames() (selected, current string) {
	if b, ok := a.branches.Selected(); ok {
		selected = b.Name
		if b.Current {
			current = b.Name
		}
	}
	if current == "" {
		for _, b := range a.branches.Items() {
			if b.Current {
				current = b.Name
				break
			}
		}
	}
	if selected == "" {
		selected = current
	}
	return selected, current
}

func (a *App) deleteSelectedBranch() {
	branch, ok := a.branches.Selected()
	if !ok {
		a.footer.SetNotice("select a branch to delete", true)
		return
	}
	if branch.Current {
		a.footer.SetNotice("cannot delete the current branch "+branch.Name, true)
		return
	}
	name := branch.Name
	a.confirm("Delete branch", fmt.Sprintf("Delete branch %s? This uses git branch -D and cannot be undone.", name), func() {
		a.gitOp("delete", func() error { return a.repo.DeleteBranch(name) }, "deleted "+name)
	})
}

func (a *App) openBranchMenu() {
	selected, current := a.branchNames()
	choices := []menuChoice{{
		label: "Create branch…",
		run: func() {
			a.prompt("New branch", "", func(name string) {
				if name == "" {
					return
				}
				a.gitOp("branch", func() error { return a.repo.CreateBranch(name) }, "switched to "+name)
			})
		},
	}, {
		label: "Create worktree…",
		run:   func() { a.openCreateEditor(true, "") },
	}}
	if selected != "" {
		choices = append(choices, menuChoice{
			label: "Rename " + selected + "…",
			run: func() {
				a.prompt("Rename branch", selected, func(name string) {
					if name == "" || name == selected {
						return
					}
					a.gitOp("rename", func() error { return a.repo.RenameBranch(selected, name) }, "renamed to "+name)
				})
			},
		})
	}
	if selected != "" && selected != current {
		choices = append(choices, menuChoice{
			label: "Merge " + selected + " into " + current,
			run: func() {
				a.confirm("Merge", fmt.Sprintf("Merge %s into %s?", selected, current), func() {
					a.gitOp("merge", func() error { return a.repo.Merge(selected) }, "merged "+selected)
				})
			},
		})
		choices = append(choices, menuChoice{
			label: "Delete " + selected,
			run: func() {
				a.confirm("Delete branch", fmt.Sprintf("Delete branch %s?", selected), func() {
					a.gitOp("delete", func() error { return a.repo.DeleteBranch(selected) }, "deleted "+selected)
				})
			},
		})
	}
	if branch, ok := a.branches.Selected(); ok && branch.Worktree != "" {
		target := branch
		choices = append(choices, menuChoice{
			label: "Remove worktree " + branch.Worktree,
			run:   func() { a.removeWorktree(target) },
		})
	}
	choices = append(choices, menuChoice{
		label: "Prune worktrees",
		run:   func() { a.pruneWorktrees() },
	})
	title := "Branch"
	if selected != "" {
		title = "Branch · " + selected
	}
	a.openMenu(title, labelsOf(choices), func(i int) {
		if i >= 0 && i < len(choices) {
			choices[i].run()
		}
	})
}

func (a *App) openStashMenu() {
	a.run(func() {
		stashes, err := a.repo.StashList()
		if err != nil {
			a.footer.SetNotice("stash: "+err.Error(), true)
			return
		}
		choices := []menuChoice{{
			label: "Push stash…",
			run: func() {
				a.prompt("Stash message", "", func(message string) {
					a.gitOp("stash", func() error { return a.repo.StashPush(message) }, "stashed")
				})
			},
		}}
		for _, st := range stashes {
			ref := st.Ref
			choices = append(choices,
				menuChoice{
					label: "Pop " + stashLabel(st),
					run: func() {
						a.gitOp("stash pop", func() error { return a.repo.StashPop(ref) }, "popped "+ref)
					},
				},
				menuChoice{
					label: "Apply " + stashLabel(st),
					run: func() {
						a.gitOp("stash apply", func() error { return a.repo.StashApply(ref) }, "applied "+ref)
					},
				},
				menuChoice{
					label: "View " + stashLabel(st),
					run: func() {
						a.run(func() {
							text, err := a.repo.StashShow(ref)
							if err != nil {
								a.footer.SetNotice("stash show: "+err.Error(), true)
								return
							}
							ranch.ShowModal(ranch.Modal{Content: components.NewTextView("Stash · "+ref, text)})
						})
					},
				},
				menuChoice{
					label: "Drop " + stashLabel(st),
					run: func() {
						a.gitOp("stash drop", func() error { return a.repo.StashDrop(ref) }, "dropped "+ref)
					},
				},
			)
		}
		a.openMenu("Stash", labelsOf(choices), func(i int) {
			if i >= 0 && i < len(choices) {
				choices[i].run()
			}
		})
	})
}

func stashLabel(st git.Stash) string {
	msg := strings.TrimSpace(st.Message)
	if len(msg) > 36 {
		msg = msg[:36] + "…"
	}
	return st.Ref + " · " + msg
}

func (a *App) undo() {
	a.run(func() {
		entries, err := a.repo.Reflog(2)
		if err != nil {
			a.footer.SetNotice("reflog: "+err.Error(), true)
			return
		}
		if len(entries) < 2 {
			a.footer.SetNotice("nothing to undo", false)
			return
		}
		prev := entries[1]
		last := entries[0]
		a.confirm("Undo", fmt.Sprintf("Move HEAD to %s and keep changes staged; drop: %s", prev.Hash, last.Subject), func() {
			a.gitOp("undo", func() error {
				if err := a.repo.ResetSoft(prev.Hash); err != nil {
					return err
				}
				a.setRedo(last.Hash)
				return nil
			}, "HEAD moved to "+prev.Hash+" · changes kept staged")
		})
	})
}

func (a *App) setRedo(hash string) {
	a.redoMu.Lock()
	a.redoHash = hash
	a.redoMu.Unlock()
}

func (a *App) takeRedo() string {
	a.redoMu.Lock()
	hash := a.redoHash
	a.redoHash = ""
	a.redoMu.Unlock()
	return hash
}

func (a *App) redo() {
	hash := a.takeRedo()
	if hash == "" {
		a.footer.SetNotice("nothing to redo", false)
		return
	}
	a.confirm("Redo", fmt.Sprintf("Move HEAD to %s and keep changes staged?", hash), func() {
		a.gitOp("redo", func() error { return a.repo.ResetSoft(hash) }, "HEAD moved to "+hash+" · changes kept staged")
	})
}

func (a *App) openCommitMenu() {
	commit, ok := a.commits.Selected()
	if !ok {
		return
	}
	hash := commit.Hash
	choices := []menuChoice{
		{
			label: "Revert " + hash + " · " + commit.Subject,
			run: func() {
				a.confirm("Revert commit", fmt.Sprintf("Create a commit that reverts %s (%s)?", hash, commit.Subject), func() {
					a.gitOp("revert", func() error { return a.repo.Revert(hash) }, "reverted "+hash)
				})
			},
		},
		{
			label: "Reset soft to " + hash,
			run: func() {
				a.confirm("Reset soft", fmt.Sprintf("Move HEAD to %s and keep changes staged?", hash), func() {
					a.gitOp("reset", func() error { return a.repo.Reset(hash, "soft") }, "reset soft to "+hash)
				})
			},
		},
		{
			label: "Reset mixed to " + hash,
			run: func() {
				a.confirm("Reset mixed", fmt.Sprintf("Move HEAD to %s and unstage changes?", hash), func() {
					a.gitOp("reset", func() error { return a.repo.Reset(hash, "mixed") }, "reset mixed to "+hash)
				})
			},
		},
		{
			label: "Reset hard to " + hash,
			run: func() {
				a.confirm("Reset hard", fmt.Sprintf("Reset --hard to %s? Staged and working tree changes will be discarded.", hash), func() {
					a.gitOp("reset", func() error { return a.repo.Reset(hash, "hard") }, "reset hard to "+hash)
				})
			},
		},
	}
	a.openMenu("Commit · "+hash, labelsOf(choices), func(i int) {
		if i >= 0 && i < len(choices) {
			choices[i].run()
		}
	})
}

func (a *App) undoCommit() {
	commit, ok := a.commits.Selected()
	if !ok {
		a.footer.SetNotice("select a commit to undo", true)
		return
	}
	newer := a.commits.Cursor()
	a.run(func() {
		parent, err := a.repo.CommitParent(commit.Hash)
		if err != nil {
			a.footer.SetNotice("undo commit: "+err.Error(), true)
			return
		}
		message := fmt.Sprintf("Reset HEAD to %s and keep changes staged; drop: %s %s", parent, commit.Hash, commit.Subject)
		if newer > 0 {
			message += fmt.Sprintf(" (also drops %d newer commits into staged changes)", newer)
		}
		head, _ := a.repo.Head()
		a.confirm("Undo commit", message, func() {
			a.gitOp("undo-commit", func() error {
				if err := a.repo.ResetSoft(parent); err != nil {
					return err
				}
				if head != "" {
					a.setRedo(head)
				}
				return nil
			}, "uncommitted "+commit.Hash+" · changes kept staged")
		})
	})
}

func (a *App) openConflicts() {
	a.run(func() {
		paths, err := a.repo.Conflicts()
		if err != nil {
			a.footer.SetNotice("conflicts: "+err.Error(), true)
			return
		}
		if len(paths) == 0 {
			a.footer.SetNotice("no conflicts", false)
			return
		}
		if len(paths) == 1 {
			a.openResolver(paths[0])
			return
		}
		choices := make([]menuChoice, 0, len(paths))
		for _, path := range paths {
			path := path
			choices = append(choices, menuChoice{label: path, run: func() { a.openResolver(path) }})
		}
		a.openMenu("Conflicts", labelsOf(choices), func(i int) {
			if i >= 0 && i < len(choices) {
				choices[i].run()
			}
		})
	})
}

func (a *App) openResolver(path string) {
	root := a.repo.Root()
	content, err := os.ReadFile(filepath.Join(root, path))
	if err != nil {
		a.footer.SetNotice("conflict: "+err.Error(), true)
		return
	}
	blocks, err := components.ParseConflictBlocks(string(content))
	if err != nil || len(blocks) == 0 {
		a.footer.SetNotice("conflict: no markers in "+path, true)
		return
	}
	ranch.ShowModal(ranch.Modal{
		Content: components.NewResolver(path, blocks),
		OnClose: func(result any) {
			choices, ok := result.([]byte)
			if !ok {
				return
			}
			a.run(func() {
				resolved, err := components.ResolveSelections(string(content), choices)
				if err != nil {
					a.footer.SetNotice("conflict: "+err.Error(), true)
					return
				}
				if err := os.WriteFile(filepath.Join(root, path), []byte(resolved), 0o644); err != nil {
					a.footer.SetNotice("conflict: "+err.Error(), true)
					return
				}
				if err := a.repo.Stage(path); err != nil {
					a.footer.SetNotice("conflict: "+err.Error(), true)
					return
				}
				a.refreshCore()
				a.footer.SetNotice("resolved "+path, false)
			})
		},
	})
}
