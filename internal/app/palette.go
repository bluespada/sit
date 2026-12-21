package app

import (
	"fmt"
	"slices"
	"strings"

	"github.com/bluespada/ranch"
	"github.com/bluespada/sit/internal/components"
	"github.com/bluespada/sit/internal/state"
	"github.com/bluespada/sit/internal/util/bm25"
)

type command struct {
	Name    string
	Aliases []string
	Action  string
	Desc    string
	Args    string
	Options []string
}

var commandRegistry = []command{
	{Name: "review", Aliases: []string{"greview"}, Action: "review_mode", Desc: "enter or leave review mode", Args: "[approve|request-changes|comment|none]", Options: []string{"approve", "request-changes", "comment", "none"}},
	{Name: "review-file", Action: "review_file", Desc: "review the selected file"},
	{Name: "commit", Action: "commit", Desc: "commit staged changes"},
	{Name: "amend", Action: "amend", Desc: "amend the last commit"},
	{Name: "stage", Action: "stage", Desc: "stage or unstage the selection"},
	{Name: "discard", Action: "discard", Desc: "open the discard menu"},
	{Name: "mark", Action: "mark", Desc: "mark or unmark the selected file"},
	{Name: "branch", Action: "branch_menu", Desc: "open the branch menu"},
	{Name: "create", Action: "create", Desc: "stage all, create branch/worktree, or branch at commit"},
	{Name: "delete-branch", Action: "delete_branch", Desc: "delete the selected branch"},
	{Name: "push", Aliases: []string{"gpush"}, Action: "push", Desc: "push the current branch", Args: "[-u] [-f]", Options: []string{"-u", "--set-upstream", "-f", "--force-with-lease"}},
	{Name: "pull", Aliases: []string{"gpull"}, Action: "pull", Desc: "pull from upstream", Args: "[--rebase]", Options: []string{"--rebase"}},
	{Name: "fetch", Aliases: []string{"gfetch"}, Action: "fetch", Desc: "fetch from the remote"},
	{Name: "stash", Action: "stash", Desc: "open the stash menu"},
	{Name: "conflicts", Action: "conflicts", Desc: "resolve merge conflicts"},
	{Name: "undo", Action: "undo", Desc: "undo the last change"},
	{Name: "redo", Action: "redo", Desc: "redo the last undone change"},
	{Name: "refresh", Action: "refresh", Desc: "refresh repository state"},
	{Name: "filter", Action: "filter", Desc: "filter the current list"},
	{Name: "line", Action: "line_mode", Desc: "toggle line staging mode"},
	{Name: "reset-review", Action: "reset_review", Desc: "reset review for file, folder, or /"},
	{Name: "expand", Action: "expand_panel", Desc: "expand or restore the focused panel"},
	{Name: "files", Action: "focus_files", Desc: "focus the files panel"},
	{Name: "branches", Action: "focus_branches", Desc: "focus the branches panel"},
	{Name: "commits", Action: "focus_commits", Desc: "focus the commits panel"},
	{Name: "sidebar-narrow", Action: "sidebar_shrink", Desc: "narrow the sidebar"},
	{Name: "sidebar-wide", Action: "sidebar_grow", Desc: "widen the sidebar"},
	{Name: "help", Action: "help", Desc: "open keybindings help"},
	{Name: "quit", Action: "quit", Desc: "quit sit"},
}

func findCommand(name string) (command, bool) {
	name = strings.ToLower(strings.TrimSpace(name))
	for _, cmd := range commandRegistry {
		if cmd.Name == name || slices.Contains(cmd.Aliases, name) {
			return cmd, true
		}
	}
	return command{}, false
}

type paletteDoc struct {
	item components.PaletteItem
	text string
}

func baseName(title string) string {
	if i := strings.LastIndexByte(title, '/'); i >= 0 {
		return title[i+1:]
	}
	return title
}

func rankDocs(docs []paletteDoc, query string, limit int) []components.PaletteItem {
	q := strings.TrimSpace(query)
	if q == "" {
		n := min(len(docs), limit)
		out := make([]components.PaletteItem, 0, n)
		for _, d := range docs[:n] {
			out = append(out, d.item)
		}
		return out
	}
	lower := strings.ToLower(q)
	scores := map[string]float64{}
	if len(docs) > 0 {
		bmDocs := make([]bm25.Document, 0, len(docs))
		for _, d := range docs {
			bmDocs = append(bmDocs, bm25.Document{ID: d.item.ID, Text: d.text})
		}
		if idx, err := bm25.New(bmDocs, bm25.DefaultOptions()); err == nil {
			for _, res := range idx.Search(q, len(bmDocs)) {
				scores[res.ID] = res.Score
			}
		}
	}
	type cand struct {
		doc   int
		tier  int
		score float64
	}
	cands := make([]cand, 0, len(docs))
	for i, d := range docs {
		title := strings.ToLower(d.item.Title)
		text := strings.ToLower(d.text)
		tier := -1
		switch {
		case strings.HasPrefix(title, lower) || strings.HasPrefix(baseName(title), lower):
			tier = 0
		case strings.Contains(title, lower):
			tier = 1
		case strings.Contains(text, lower):
			tier = 2
		default:
			if _, ok := scores[d.item.ID]; ok {
				tier = 3
			}
		}
		if tier < 0 {
			continue
		}
		cands = append(cands, cand{doc: i, tier: tier, score: scores[d.item.ID]})
	}
	slices.SortStableFunc(cands, func(a, b cand) int {
		if a.tier != b.tier {
			return a.tier - b.tier
		}
		switch {
		case a.score > b.score:
			return -1
		case a.score < b.score:
			return 1
		}
		return a.doc - b.doc
	})
	if len(cands) > limit {
		cands = cands[:limit]
	}
	out := make([]components.PaletteItem, 0, len(cands))
	for _, c := range cands {
		out = append(out, docs[c.doc].item)
	}
	return out
}

func (a *App) openQuickOpen(initial string) {
	palette := components.NewPalette("Go to", "file, hunk, or > commands", initial, a.quickOpenItems)
	ranch.ShowModal(ranch.Modal{
		Content: palette,
		OnClose: func(result any) {
			id, ok := result.(string)
			if !ok {
				return
			}
			a.paletteSelected(id)
		},
	})
}

func (a *App) openCommandPalette() {
	palette := components.NewPalette("Commands", "search commands", "", func(query string) []components.PaletteItem {
		return rankDocs(a.commandDocs(), query, 50)
	})
	ranch.ShowModal(ranch.Modal{
		Content: palette,
		OnClose: func(result any) {
			id, ok := result.(string)
			if !ok {
				return
			}
			a.paletteSelected(id)
		},
	})
}

func (a *App) openCommandLine(initial string) {
	a.cmdline.Open(initial)
}

func (a *App) cmdlineKey(key ranch.Key) bool {
	if isEscapeKey(key) {
		a.cmdline.Close()
		return true
	}
	if key.Mods != 0 {
		return false
	}
	switch key.Code {
	case ranch.KeyDown:
		a.cmdline.Move(1)
	case ranch.KeyUp:
		a.cmdline.Move(-1)
	case ranch.KeyTab:
		a.cmdline.Complete()
	case ranch.KeyEnter:
		text := strings.TrimSpace(a.cmdline.QueryText())
		if text == "" {
			if sel, ok := a.cmdline.Selected(); ok {
				text = sel.ID
			}
		}
		a.cmdline.Close()
		if text != "" {
			a.runCommandLine(text)
		}
	}
	return true
}

func (a *App) quickOpenItems(query string) []components.PaletteItem {
	trimmed := strings.TrimSpace(query)
	if strings.HasPrefix(trimmed, ">") {
		return rankDocs(a.commandDocs(), strings.TrimSpace(trimmed[1:]), 50)
	}
	return rankDocs(a.quickDocs(), trimmed, 50)
}

func (a *App) quickDocs() []paletteDoc {
	changes := a.files.Changes()
	docs := make([]paletteDoc, 0, len(changes)+8)
	for _, c := range changes {
		code := "??"
		if c.Code != '?' {
			code = string(c.Code)
		}
		if c.Staged {
			code = "staged " + code
		}
		docs = append(docs, paletteDoc{
			item: components.PaletteItem{ID: "file:" + c.Path, Title: c.Path, Key: "file", Hint: code},
			text: "file " + c.Path,
		})
	}
	for i, line := range a.preview.Lines() {
		if line.Kind != components.LineHunk {
			continue
		}
		header := strings.TrimSpace(line.Text())
		docs = append(docs, paletteDoc{
			item: components.PaletteItem{
				ID:    fmt.Sprintf("hunk:%d", i),
				Title: header,
				Key:   "hunk",
				Hint:  fmt.Sprintf("%s:%d", line.Path, line.New),
			},
			text: "hunk " + line.Path + " " + header,
		})
	}
	return docs
}

func (a *App) commandDocs() []paletteDoc {
	docs := make([]paletteDoc, 0, len(commandRegistry))
	for _, cmd := range commandRegistry {
		key := ""
		if a.keys != nil {
			if spec, ok := a.keys.primary[cmd.Action]; ok {
				key = spec
			}
		}
		docs = append(docs, paletteDoc{
			item: components.PaletteItem{ID: "cmd:" + cmd.Name, Title: ":" + cmd.Name, Key: key, Hint: cmd.Desc},
			text: cmd.Name + " " + strings.Join(cmd.Aliases, " ") + " " + cmd.Desc,
		})
	}
	return docs
}

func (a *App) commandLineItems(query string) []components.PaletteItem {
	trimmed := strings.TrimSpace(query)
	if trimmed == "" {
		return a.completeCommands(a.commandDocs())
	}
	name := trimmed
	rest := ""
	if i := strings.IndexAny(trimmed, " \t"); i >= 0 {
		name = trimmed[:i]
		rest = strings.TrimSpace(trimmed[i+1:])
	}
	cmd, ok := findCommand(name)
	if ok {
		items := make([]components.PaletteItem, 0, len(cmd.Options))
		prefix := strings.ToLower(rest)
		for _, opt := range cmd.Options {
			if rest == "" || strings.HasPrefix(strings.ToLower(opt), prefix) {
				items = append(items, components.PaletteItem{
					ID:    cmd.Name + " " + opt,
					Title: ":" + cmd.Name + " " + opt,
					Hint:  cmd.Desc,
				})
			}
		}
		if len(items) > 0 {
			return items
		}
		if rest == "" {
			return []components.PaletteItem{{ID: cmd.Name, Title: ":" + cmd.Name, Hint: cmd.Desc}}
		}
		return nil
	}
	if rest != "" {
		return nil
	}
	return completeItems(rankDocs(a.commandDocs(), name, 50))
}

func (a *App) completeCommands(docs []paletteDoc) []components.PaletteItem {
	items := make([]components.PaletteItem, 0, len(docs))
	for _, d := range docs {
		items = append(items, d.item)
	}
	return completeItems(items)
}

func completeItems(items []components.PaletteItem) []components.PaletteItem {
	out := make([]components.PaletteItem, 0, len(items))
	for _, it := range items {
		it.ID = strings.TrimPrefix(it.Title, ":")
		out = append(out, it)
	}
	return out
}

func (a *App) paletteSelected(id string) {
	switch {
	case strings.HasPrefix(id, "file:"):
		a.selectFileByPath(strings.TrimPrefix(id, "file:"))
	case strings.HasPrefix(id, "hunk:"):
		var idx int
		if _, err := fmt.Sscanf(strings.TrimPrefix(id, "hunk:"), "%d", &idx); err == nil {
			a.jumpHunk(idx)
		}
	case strings.HasPrefix(id, "cmd:"):
		if cmd, ok := findCommand(strings.TrimPrefix(id, "cmd:")); ok {
			a.runCommand(cmd, nil)
		}
	case strings.HasPrefix(id, "line:"):
		a.runCommandLine(strings.TrimPrefix(id, "line:"))
	}
}

func (a *App) selectFileByPath(path string) {
	idx := a.files.IndexByPath(path)
	if idx < 0 {
		a.footer.SetNotice("file not found: "+path, true)
		return
	}
	a.files.SelectVisible(idx)
	a.layout.Focus.Set(state.FocusFiles)
	a.refreshHints()
	a.requestPreview(true)
}

func (a *App) jumpHunk(lineIdx int) {
	lines := a.preview.Lines()
	if lineIdx < 0 || lineIdx >= len(lines) {
		return
	}
	if len(lines) == 0 {
		return
	}
	if !a.reviewMode.Load() && !a.lineMode.Load() {
		a.toggleReviewMode()
	}
	a.preview.SelectNearest(lineIdx)
}

func (a *App) runCommandLine(text string) {
	fields := strings.Fields(strings.TrimSpace(text))
	if len(fields) == 0 {
		return
	}
	cmd, ok := findCommand(fields[0])
	if !ok {
		a.footer.SetNotice("unknown command: "+fields[0], true)
		return
	}
	a.runCommand(cmd, fields[1:])
}

func (a *App) runCommand(cmd command, args []string) {
	switch cmd.Name {
	case "push":
		a.runPushArgs(args)
	case "pull":
		a.runPullArgs(args)
	case "review":
		if len(args) > 0 {
			a.setVerdict(args[0])
			return
		}
		a.toggleReviewMode()
	default:
		if len(args) > 0 {
			a.footer.SetNotice(cmd.Name+" takes no arguments", true)
			return
		}
		a.runAction(cmd.Action)
	}
}

func (a *App) runPushArgs(args []string) {
	force := false
	upstream := false
	for _, arg := range args {
		switch arg {
		case "-f", "--force-with-lease":
			force = true
		case "-u", "--set-upstream":
			upstream = true
		default:
			a.footer.SetNotice("push: unknown option "+arg, true)
			return
		}
	}
	if force {
		a.gitOp("push", func() error { return a.repo.PushArgs("--force-with-lease") }, "pushed --force-with-lease")
		return
	}
	if upstream {
		branch := a.header.Info().Branch
		if branch == "" {
			a.footer.SetNotice("push: no current branch", true)
			return
		}
		a.gitOp("push", func() error { return a.repo.PushUpstream(branch) }, "pushed "+branch+" · upstream origin/"+branch)
		return
	}
	a.push()
}

func (a *App) runPullArgs(args []string) {
	rebase := false
	for _, arg := range args {
		switch arg {
		case "--rebase", "-r":
			rebase = true
		default:
			a.footer.SetNotice("pull: unknown option "+arg, true)
			return
		}
	}
	if rebase {
		a.gitOp("pull", func() error { return a.repo.PullArgs("--rebase") }, "pulled --rebase")
		return
	}
	a.pull()
}

func (a *App) setVerdict(arg string) {
	if a.review == nil {
		return
	}
	v := strings.ToLower(strings.TrimSpace(arg))
	switch v {
	case "approve", "approved":
		v = "approve"
	case "request-changes", "request_changes", "requestchanges", "changes":
		v = "request-changes"
	case "comment":
		v = "comment"
	case "none", "clear", "reset":
		v = ""
	default:
		a.footer.SetNotice("review: unknown verdict "+arg, true)
		return
	}
	a.review.Verdict = v
	a.saveReview()
	a.footer.SetNotice("verdict: "+verdictLabel(v), false)
}
