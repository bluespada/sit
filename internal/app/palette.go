package app

import (
	"fmt"
	"slices"
	"strings"

	"github.com/bluespada/ranch"
	"github.com/bluespada/sit/internal/components"
	"github.com/bluespada/sit/internal/review"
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
	{Name: "tab-new", Action: "tab_new", Desc: "open a project in a new tab"},
	{Name: "tab-close", Action: "tab_close", Desc: "close the active project tab"},
	{Name: "tab-next", Action: "tab_next", Desc: "next project tab"},
	{Name: "tab-prev", Action: "tab_prev", Desc: "previous project tab"},
	{Name: "settings", Aliases: []string{"config"}, Action: "settings", Desc: "open the settings page"},
	{Name: "projects", Aliases: []string{"project", "ps"}, Action: "projects", Desc: "open the project selector"},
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
	item  components.PaletteItem
	text  string
	fuzzy string
}

func baseName(title string) string {
	if i := strings.LastIndexByte(title, '/'); i >= 0 {
		return title[i+1:]
	}
	return title
}

func fuzzyScore(query, text string) (int, bool) {
	q := []rune(query)
	if len(q) == 0 {
		return 0, true
	}
	t := []rune(text)
	score := 0
	at := 0
	prev := -2
	for _, r := range q {
		found := -1
		for i := at; i < len(t); i++ {
			if t[i] == r {
				found = i
				break
			}
		}
		if found < 0 {
			return 0, false
		}
		score++
		gap := found - prev - 1
		if prev >= 0 {
			if gap == 0 {
				score += 4
			} else {
				score -= min(gap, 4)
			}
		}
		if found == 0 {
			score += 5
		} else if isWordBreak(t[found-1]) {
			score += 3
		}
		prev = found
		at = found + 1
	}
	return score, true
}

func isWordBreak(r rune) bool {
	switch r {
	case ' ', '/', '\\', '.', '_', '-', ':', '>', '(', '[':
		return true
	}
	return false
}

type paletteRanker struct {
	docs  []paletteDoc
	index *bm25.Index
}

func newPaletteRanker(docs []paletteDoc) *paletteRanker {
	r := &paletteRanker{docs: docs}
	bmDocs := make([]bm25.Document, 0, len(docs))
	for _, d := range docs {
		if d.text == "" {
			continue
		}
		bmDocs = append(bmDocs, bm25.Document{ID: d.item.ID, Text: d.text})
	}
	if len(bmDocs) == 0 {
		return r
	}
	if idx, err := bm25.New(bmDocs, bm25.DefaultOptions()); err == nil {
		r.index = idx
	}
	return r
}

func (r *paletteRanker) rank(query string, limit int) []components.PaletteItem {
	q := strings.TrimSpace(query)
	if q == "" {
		n := min(len(r.docs), limit)
		out := make([]components.PaletteItem, 0, n)
		for _, d := range r.docs[:n] {
			out = append(out, d.item)
		}
		return out
	}
	lower := strings.ToLower(q)
	scores := map[string]float64{}
	if r.index != nil {
		for _, res := range r.index.Search(q, len(r.docs)) {
			scores[res.ID] = res.Score
		}
	}
	type cand struct {
		doc   int
		tier  int
		fuzzy int
		score float64
	}
	cands := make([]cand, 0, len(r.docs))
	for i, d := range r.docs {
		title := strings.ToLower(d.item.Title)
		small := d.fuzzy
		if small == "" {
			small = d.item.Title
		}
		small = strings.ToLower(small)
		text := strings.ToLower(d.text)
		score, bm25Hit := scores[d.item.ID]
		fz, fuzzyOK := fuzzyScore(lower, small)
		tier := -1
		switch {
		case strings.HasPrefix(title, lower) || strings.HasPrefix(baseName(title), lower) || strings.HasPrefix(small, lower):
			tier = 0
		case strings.Contains(title, lower) || strings.Contains(small, lower):
			tier = 1
		case text != "" && strings.Contains(text, lower):
			tier = 2
		case fuzzyOK:
			tier = 3
		case bm25Hit:
			tier = 4
		}
		if tier < 0 {
			continue
		}
		cands = append(cands, cand{doc: i, tier: tier, fuzzy: fz, score: score})
	}
	slices.SortStableFunc(cands, func(a, b cand) int {
		if a.tier != b.tier {
			return a.tier - b.tier
		}
		if a.fuzzy != b.fuzzy {
			return b.fuzzy - a.fuzzy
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
		out = append(out, r.docs[c.doc].item)
	}
	return out
}

func rankDocs(docs []paletteDoc, query string, limit int) []components.PaletteItem {
	return newPaletteRanker(docs).rank(query, limit)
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
		if _, ok := findCommand(text); !ok || text == "" {
			if sel, ok := a.cmdline.Selected(); ok && sel.ID != "" {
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
	return a.quickRanker().rank(trimmed, 50)
}

type quickCacheKey struct {
	changes  uint64
	lines    uint64
	comments uint64
}

func (a *App) quickRanker() *paletteRanker {
	key := quickCacheKey{
		changes:  a.files.ChangesVersion(),
		lines:    a.preview.LinesVersion(),
		comments: a.preview.CommentsVersion(),
	}
	a.quickMu.Lock()
	defer a.quickMu.Unlock()
	if a.quickCache != nil && a.quickKey == key {
		return a.quickCache
	}
	a.quickCache = newPaletteRanker(a.quickDocs())
	a.quickKey = key
	return a.quickCache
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
			item:  components.PaletteItem{ID: "file:" + c.Path, Title: c.Path, Key: "file", Hint: code},
			fuzzy: c.Path,
		})
	}
	docs = appendHunkDocs(docs, a.preview.Lines())
	docs = appendCommentDocs(docs, a.review)
	return docs
}

func appendHunkDocs(docs []paletteDoc, lines []components.DiffLine) []paletteDoc {
	for i := 0; i < len(lines); i++ {
		header := lines[i]
		if header.Kind != components.LineHunk {
			continue
		}
		headerText := strings.TrimSpace(header.Text())
		var body strings.Builder
		fmt.Fprintf(&body, "hunk %s %s", header.Path, headerText)
		for j := i + 1; j < len(lines); j++ {
			line := lines[j]
			if line.Kind == components.LineHunk || line.Path != header.Path {
				break
			}
			switch line.Kind {
			case components.LineAdd, components.LineDel, components.LineCtx:
				body.WriteByte('\n')
				body.WriteString(line.Text())
			}
		}
		docs = append(docs, paletteDoc{
			item: components.PaletteItem{
				ID:    fmt.Sprintf("hunk:%d", i),
				Title: headerText,
				Key:   "hunk",
				Hint:  fmt.Sprintf("%s:%d", header.Path, header.New),
			},
			text:  body.String(),
			fuzzy: header.Path,
		})
	}
	return docs
}

func appendCommentDocs(docs []paletteDoc, r *review.Review) []paletteDoc {
	if r == nil {
		return docs
	}
	for _, c := range r.Comments {
		loc := fmt.Sprintf("%s:%d", c.Path, c.Line)
		body := strings.Join(strings.Fields(c.Body), " ")
		hint := loc
		if body != "" {
			hint = loc + " " + body
		}
		docs = append(docs, paletteDoc{
			item: components.PaletteItem{
				ID:    fmt.Sprintf("comment:%d", c.ID),
				Title: fmt.Sprintf("#%d %s · %s", c.ID, c.Severity, c.Status),
				Key:   "comment",
				Hint:  hint,
			},
			text: c.Body + "\n" + loc + " " + string(c.Severity) + " " + string(c.Status),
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
		name := cmd.Name + " " + strings.Join(cmd.Aliases, " ")
		docs = append(docs, paletteDoc{
			item:  components.PaletteItem{ID: "cmd:" + cmd.Name, Title: ":" + cmd.Name, Key: key, Hint: cmd.Desc},
			text:  cmd.Desc,
			fuzzy: strings.TrimSpace(name),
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
	case strings.HasPrefix(id, "comment:"):
		var cid int
		if _, err := fmt.Sscanf(strings.TrimPrefix(id, "comment:"), "%d", &cid); err == nil {
			a.jumpToComment(cid)
		}
	case strings.HasPrefix(id, "line:"):
		a.runCommandLine(strings.TrimPrefix(id, "line:"))
	case strings.HasPrefix(id, "project:"):
		if err := a.openProject(strings.TrimPrefix(id, "project:")); err != nil {
			a.footer.SetNotice("project: "+err.Error(), true)
		}
	}
}

func (a *App) jumpToComment(id int) {
	if a.review == nil {
		a.footer.SetNotice("no comments", true)
		return
	}
	for i, c := range a.review.Comments {
		if c.ID != id {
			continue
		}
		if !a.reviewMode.Load() && !a.lineMode.Load() {
			a.toggleReviewMode()
		}
		a.reviewIndex = i
		a.jumpComment(0)
		return
	}
	a.footer.SetNotice(fmt.Sprintf("comment #%d not found", id), true)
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
	a.pushJump()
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
	a.snapshotReview()
	a.review.Verdict = v
	a.saveReview()
	a.footer.SetNotice("verdict: "+verdictLabel(v), false)
}
