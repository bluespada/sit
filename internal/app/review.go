package app

import (
	"encoding/base64"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/bluespada/ranch"
	"github.com/bluespada/sit/internal/components"
	"github.com/bluespada/sit/internal/review"
	"github.com/bluespada/sit/internal/state"
	"github.com/bluespada/sit/internal/util/git"
)

func (a *App) openBlockersFor(path string) int {
	if a.review == nil {
		return 0
	}
	return len(a.review.BlockersFor(path))
}

func (a *App) openBlockersForMarked(marked []git.Change) int {
	total := 0
	for _, c := range marked {
		total += a.openBlockersFor(c.Path)
	}
	return total
}

func (a *App) loadReview() error {
	a.review = &review.Review{Repo: a.repoName}
	gitDir := a.gitDir
	if gitDir == "" {
		var err error
		gitDir, err = a.repo.GitDir()
		if err != nil {
			return nil
		}
	}
	if gitDir == "" {
		return nil
	}
	a.reviewPath = filepath.Join(gitDir, "review.sit")
	data, err := os.ReadFile(a.reviewPath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	a.reviewSaved = string(data)
	parsed, err := review.Parse(a.reviewSaved)
	if err != nil {
		return err
	}
	a.review = parsed
	return nil
}

func (a *App) saveReview() {
	if a.reviewPath == "" || a.review == nil {
		return
	}
	content := a.review.Write()
	if err := os.WriteFile(a.reviewPath, []byte(content), 0o644); err != nil {
		a.footer.SetNotice("review save: "+err.Error(), true)
		return
	}
	a.reviewSaved = content
}

func (a *App) reloadReview() {
	if a.reviewPath == "" {
		return
	}
	data, err := os.ReadFile(a.reviewPath)
	if err != nil {
		return
	}
	if string(data) == a.reviewSaved {
		return
	}
	parsed, err := review.Parse(string(data))
	if err != nil {
		a.footer.SetNotice("review reload: "+err.Error(), true)
		return
	}
	a.review = parsed
	a.reviewSaved = string(data)
	a.refreshMarks()
}

func (a *App) refreshMarks() {
	marks := map[int]int{}
	lines := a.preview.Lines()
	if a.review != nil {
		covered := make([]bool, len(lines))
		for i, line := range lines {
			if line.Path == "" || line.Kind == components.LineHunk || line.Kind == components.LinePlain {
				continue
			}
			ln := lineNumber(line)
			for _, c := range a.review.Comments {
				hi := c.End
				if hi < c.Line {
					hi = c.Line
				}
				if c.Path == line.Path && c.Side == line.Side() && ln >= c.Line && ln <= hi {
					covered[i] = true
					break
				}
			}
		}
		for i := 0; i < len(lines); i++ {
			if !covered[i] {
				continue
			}
			start := i
			for i < len(lines) && covered[i] {
				i++
			}
			ids := map[int]bool{}
			for k := start; k < i; k++ {
				line := lines[k]
				ln := lineNumber(line)
				for _, c := range a.review.Comments {
					hi := c.End
					if hi < c.Line {
						hi = c.Line
					}
					if c.Path == line.Path && c.Side == line.Side() && ln >= c.Line && ln <= hi {
						ids[c.ID] = true
					}
				}
			}
			marks[start] = len(ids)
		}
	}
	a.preview.SetMarks(marks)
	a.refreshReviewBadges()
	a.refreshPreviewComments()
}

func (a *App) refreshPreviewComments() {
	if a.review == nil || len(a.review.Comments) == 0 {
		a.preview.SetComments(nil)
		return
	}
	comments := make([]components.PreviewComment, 0, len(a.review.Comments))
	for _, c := range a.review.Comments {
		comments = append(comments, components.PreviewComment{
			ID:       c.ID,
			Parent:   c.Parent,
			Path:     c.Path,
			Side:     c.Side,
			Line:     c.Line,
			End:      c.End,
			Severity: string(c.Severity),
			Status:   string(c.Status),
			Body:     c.Body,
		})
	}
	a.preview.SetComments(comments)
}

func (a *App) resetReviewScope() {
	if a.review == nil {
		a.footer.SetNotice("no review loaded", false)
		return
	}
	if a.layout.Focus.Get() != state.FocusFiles {
		a.footer.SetNotice("reset review from the Files panel (file, folder, or /)", true)
		return
	}
	selection, ok := a.files.Selection()
	if !ok {
		a.footer.SetNotice("select a file, folder, or / to reset review", true)
		return
	}
	label := selection.Path
	full := selection.Dir && selection.Path == ""
	if full {
		label = "/"
	}
	matches := func(path string) bool {
		if full {
			return true
		}
		if selection.Dir {
			return path == selection.Path || strings.HasPrefix(path, selection.Path+"/")
		}
		return path == selection.Path
	}
	count := 0
	for _, c := range a.review.Comments {
		if matches(c.Path) {
			count++
		}
	}
	if count == 0 && !(full && a.review.Verdict != "") {
		a.footer.SetNotice("no review comments in "+label, false)
		return
	}
	message := fmt.Sprintf("Delete %d comments in %s", count, label)
	if full {
		message += " and clear the verdict"
	}
	message += " from .git/review.sit?"
	a.confirm("Reset review · "+label, message, func() {
		a.snapshotReview()
		if full {
			a.review = &review.Review{Repo: a.repoName}
		} else {
			kept := make([]review.Comment, 0, len(a.review.Comments))
			for _, c := range a.review.Comments {
				if !matches(c.Path) {
					kept = append(kept, c)
				}
			}
			a.review.Comments = kept
		}
		a.reviewIndex = -1
		a.saveReview()
		a.refreshMarks()
		a.footer.SetNotice("review reset · "+label, false)
	})
}

func (a *App) refreshReviewBadges() {
	badges := map[string]components.ReviewBadge{}
	if a.review != nil {
		for _, c := range a.review.Comments {
			badge := badges[c.Path]
			badge.Total++
			if c.Status == review.Open {
				badge.Open++
				if c.Severity == review.Blocker {
					badge.Blockers++
				}
			}
			badges[c.Path] = badge
		}
	}
	a.files.SetReviewBadges(badges)
}

func lineNumber(line components.DiffLine) int {
	if line.Side() == 'L' {
		return line.Old
	}
	return line.New
}

func (a *App) toggleReviewMode() {
	if a.reviewMode.Load() {
		a.exitReviewMode()
		return
	}
	if len(a.preview.Lines()) == 0 {
		a.footer.SetNotice("no diff to review", true)
		return
	}
	a.preview.SetRangeAll(true)
	a.preview.EnterLineMode()
	a.preview.SetClickMode(true)
	a.reviewPending = 0
	a.jumpBackStack = nil
	a.jumpForwardStack = nil
	a.reviewMode.Store(true)
	a.preview.SetFocused(true)
	a.footer.SetMode("REVIEW")
	a.refreshHints()
	a.footer.ClearNotice()
}

func (a *App) reviewSelectedFile() {
	if a.layout.Focus.Get() != state.FocusFiles {
		return
	}
	if a.reviewMode.Load() {
		return
	}
	if _, ok := a.files.Selected(); !ok {
		return
	}
	a.toggleReviewMode()
}

func (a *App) exitReviewMode() {
	a.reviewMode.Store(false)
	a.preview.SetFocused(a.lineMode.Load())
	a.preview.SetRangeAll(false)
	a.preview.SetClickMode(false)
	a.preview.ExitLineMode()
	a.reviewPending = 0
	a.jumpBackStack = nil
	a.jumpForwardStack = nil
	a.footer.SetMode("")
	a.refreshHints()
	a.footer.ClearNotice()
}

func (a *App) reviewKey(key ranch.Key) bool {
	if isEscapeKey(key) {
		a.reviewPending = 0
		a.exitReviewMode()
		return true
	}
	if a.reviewPending != 0 {
		pending := a.reviewPending
		a.reviewPending = 0
		if a.reviewPendingAction(pending, key) {
			return true
		}
	}
	if key.Mods == ranch.ModCtrl {
		return a.reviewCtrlKey(key)
	}
	if key.Mods == ranch.ModShift {
		switch key.Code {
		case 'v', 'V':
			a.cycleVerdict()
		case 'x', 'X':
			a.resetReviewScope()
		case 'r', 'R':
			a.replyToComment()
		case 'g', 'G':
			a.jumpCursorEnd(false)
		case 'h', 'H':
			a.jumpViewport(0)
		case 'm', 'M':
			a.jumpViewport(1)
		case 'l', 'L':
			a.jumpViewport(2)
		case 'n', 'N':
			a.searchReview(-1)
		default:
			return false
		}
		return true
	}
	if key.Mods != 0 {
		return false
	}
	switch key.Code {
	case 'h':
		a.exitReviewMode()
	case ranch.KeyDown, 'j':
		a.preview.MoveCursor(1)
	case ranch.KeyUp, 'k':
		a.preview.MoveCursor(-1)
	case ranch.KeyPgDown:
		a.preview.MoveCursor(a.preview.VisibleRows())
	case ranch.KeyPgUp:
		a.preview.MoveCursor(-a.preview.VisibleRows())
	case ranch.KeyHome:
		a.jumpCursorEnd(true)
	case ranch.KeyEnd:
		a.jumpCursorEnd(false)
	case 'g', 'z', 'm', '\'', ']', '[':
		a.reviewPending = byte(key.Code)
	case '/':
		a.startReviewSearch()
	case 'n':
		a.searchReview(1)
	case 'u':
		a.undoReview()
	case 'o':
		a.preview.SwapSelectionEnd()
	case 'v':
		a.preview.BeginRange()
	case 'c':
		a.addComment()
	case 't':
		a.cycleCommentSeverity()
	case 'r':
		a.cycleCommentStatus()
	case 'i':
		a.showSummary()
	case 'e':
		a.exportReview()
	case 'y':
		a.copyReview()
	case 'w':
		a.saveReview()
		a.footer.SetNotice("saved review", false)
	case 'x':
		a.deleteCommentAtCursor()
	case 'X':
		a.resetReviewScope()
	case 'q', 'Q':
		return false
	}
	return true
}

func (a *App) deleteCommentAtCursor() {
	target := a.commentAtCursor()
	if target == nil {
		a.footer.SetNotice("no comment on this line", true)
		return
	}
	id := target.ID
	drop := map[int]bool{id: true}
	for changed := true; changed; {
		changed = false
		for _, c := range a.review.Comments {
			if drop[c.Parent] && !drop[c.ID] {
				drop[c.ID] = true
				changed = true
			}
		}
	}
	kept := make([]review.Comment, 0, len(a.review.Comments))
	for _, c := range a.review.Comments {
		if !drop[c.ID] {
			kept = append(kept, c)
		}
	}
	a.snapshotReview()
	a.review.Comments = kept
	a.reviewIndex = -1
	a.saveReview()
	a.refreshMarks()
	a.footer.SetNotice(fmt.Sprintf("deleted comment #%d", id), false)
}

func (a *App) addComment() {
	lines := a.preview.Lines()
	cur := a.preview.CursorLine()
	if cur < 0 || cur >= len(lines) {
		a.footer.SetNotice("place the cursor on a diff line", true)
		return
	}
	target := lines[cur]
	if target.Path == "" || (target.Kind != components.LineAdd && target.Kind != components.LineDel && target.Kind != components.LineCtx) {
		a.footer.SetNotice("place the cursor on a diff line", true)
		return
	}
	start, end := a.anchorRange(lines, cur)
	path := target.Path
	side := target.Side()
	a.editComment(fmt.Sprintf("Comment · %s:%d", path, start), func(body string) {
		a.snapshotReview()
		a.ensureReviewHead()
		c := a.review.Add(review.Comment{
			Path:     path,
			Side:     side,
			Line:     start,
			End:      end,
			Severity: review.Minor,
			Status:   review.Open,
			Body:     body,
		})
		a.saveReview()
		a.refreshMarks()
		a.preview.ClearSelection()
		a.footer.SetNotice(fmt.Sprintf("comment #%d added", c.ID), false)
	})
}

func (a *App) editComment(title string, onBody func(string)) {
	editor := components.NewCommentEditor(title)
	ranch.ShowModal(ranch.Modal{
		Content: editor,
		OnClose: func(result any) {
			body, ok := result.(string)
			if !ok {
				return
			}
			onBody(body)
		},
	})
}

func (a *App) replyToComment() {
	target := a.commentAtCursor()
	if target == nil {
		a.footer.SetNotice("no comment on this line", true)
		return
	}
	parent := *target
	a.editComment(fmt.Sprintf("Reply · #%d %s:%d", parent.ID, parent.Path, parent.Line), func(body string) {
		a.snapshotReview()
		a.ensureReviewHead()
		c := a.review.Add(review.Comment{
			Parent:   parent.ID,
			Path:     parent.Path,
			Side:     parent.Side,
			Line:     parent.Line,
			End:      parent.End,
			Severity: parent.Severity,
			Status:   review.Open,
			Body:     body,
		})
		a.saveReview()
		a.refreshMarks()
		a.footer.SetNotice(fmt.Sprintf("reply #%d -> #%d", c.ID, parent.ID), false)
	})
}

func (a *App) ensureReviewHead() {
	if a.review == nil || a.review.Head != "" {
		return
	}
	if head := a.header.Info().Head; head != "" {
		a.review.Head = head
	}
}

func (a *App) anchorRange(lines []components.DiffLine, cur int) (int, int) {
	target := lines[cur]
	lo, hi := lineNumber(target), lineNumber(target)
	for i := range a.preview.PickedLines() {
		if i < 0 || i >= len(lines) {
			continue
		}
		line := lines[i]
		if line.Path != target.Path || line.Side() != target.Side() {
			continue
		}
		n := lineNumber(line)
		lo = min(lo, n)
		hi = max(hi, n)
	}
	return lo, hi
}

func (a *App) commentAtCursor() *review.Comment {
	lines := a.preview.Lines()
	cur := a.preview.CursorLine()
	if cur < 0 || cur >= len(lines) || a.review == nil {
		return nil
	}
	line := lines[cur]
	if line.Path == "" {
		return nil
	}
	ln := lineNumber(line)
	for i := range a.review.Comments {
		c := &a.review.Comments[i]
		hi := c.End
		if hi < c.Line {
			hi = c.Line
		}
		if c.Path == line.Path && c.Side == line.Side() && ln >= c.Line && ln <= hi {
			return c
		}
	}
	return nil
}

func (a *App) cycleCommentSeverity() {
	c := a.commentAtCursor()
	if c == nil {
		a.footer.SetNotice("no comment on this line", true)
		return
	}
	a.snapshotReview()
	c.Severity = review.NextSeverity(c.Severity)
	a.saveReview()
	a.refreshMarks()
	a.footer.SetNotice(fmt.Sprintf("#%d severity %s", c.ID, c.Severity), false)
}

func (a *App) cycleCommentStatus() {
	c := a.commentAtCursor()
	if c == nil {
		a.footer.SetNotice("no comment on this line", true)
		return
	}
	a.snapshotReview()
	c.Status = review.NextStatus(c.Status)
	a.saveReview()
	a.refreshMarks()
	a.footer.SetNotice(fmt.Sprintf("#%d status %s", c.ID, c.Status), false)
}

func (a *App) cycleVerdict() {
	if a.review == nil {
		return
	}
	a.snapshotReview()
	a.review.Verdict = review.NextVerdict(a.review.Verdict)
	a.saveReview()
	a.footer.SetNotice("verdict: "+verdictLabel(a.review.Verdict), false)
}

func verdictLabel(v string) string {
	if v == "" {
		return "none"
	}
	return v
}

func (a *App) jumpComment(delta int) {
	if a.review == nil || len(a.review.Comments) == 0 {
		a.footer.SetNotice("no comments", true)
		return
	}
	n := len(a.review.Comments)
	if a.reviewIndex < 0 || a.reviewIndex >= n {
		if delta > 0 {
			a.reviewIndex = 0
		} else {
			a.reviewIndex = n - 1
		}
	} else {
		a.reviewIndex = (a.reviewIndex + delta + n) % n
	}
	c := a.review.Comments[a.reviewIndex]
	for i, line := range a.preview.Lines() {
		if line.Path != c.Path || line.Side() != c.Side {
			continue
		}
		if lineNumber(line) == c.Line {
			a.pushJump()
			a.preview.SetCursor(i)
			a.preview.EnterLineMode()
			return
		}
	}
	a.footer.SetNotice("anchor drifted: line not in current diff", true)
}

func (a *App) showSummary() {
	if a.review == nil {
		return
	}
	s := a.review.Summary()
	var b strings.Builder
	fmt.Fprintf(&b, "verdict: %s\n", verdictLabel(a.review.Verdict))
	fmt.Fprintf(&b, "comments: %d\n", s.Total)
	fmt.Fprintf(&b, "blocker %d · major %d · minor %d · nit %d\n",
		s.BySeverity[review.Blocker], s.BySeverity[review.Major], s.BySeverity[review.Minor], s.BySeverity[review.Nit])
	fmt.Fprintf(&b, "open %d · resolved %d · wontfix %d\n",
		s.ByStatus[review.Open], s.ByStatus[review.Resolved], s.ByStatus[review.Wontfix])
	if a.review.Head != "" && a.header.Info().Head != "" && a.review.Head != a.header.Info().Head {
		fmt.Fprintf(&b, "review written at %s; HEAD is %s — anchors may have drifted\n", a.review.Head, a.header.Info().Head)
	}
	for _, c := range a.review.Comments {
		b.WriteString("\n")
		b.WriteString(review.Bracket(c))
	}
	a.showText("Review summary", b.String())
}

func (a *App) showText(title, body string) {
	ranch.ShowModal(ranch.Modal{Content: components.NewTextView(title, body)})
}

func (a *App) exportReview() {
	if a.review == nil {
		return
	}
	text := a.reviewExport()
	a.showText("Review export", text)
}

func (a *App) reviewExport() string {
	var b strings.Builder
	files := map[string]bool{}
	var order []string
	for _, c := range a.review.Comments {
		if !files[c.Path] {
			files[c.Path] = true
			order = append(order, c.Path)
		}
	}
	for _, path := range order {
		text := ""
		for _, change := range a.files.Changes() {
			if change.Path != path {
				continue
			}
			if diff, err := a.repo.Diff(change); err == nil {
				text = diff
			}
			break
		}
		if text == "" {
			continue
		}
		lines := components.HighlightDiff(text, path)
		for _, line := range lines {
			b.WriteString(line.Text())
			b.WriteString("\n")
			for _, c := range a.review.Comments {
				if c.Path != line.Path || c.Side != line.Side() {
					continue
				}
				ln := lineNumber(line)
				hi := c.End
				if hi < c.Line {
					hi = c.Line
				}
				if ln >= c.Line && ln <= hi {
					fmt.Fprintf(&b, "    %s\n", review.Bracket(c))
				}
			}
		}
	}
	return b.String()
}

func (a *App) copyReview() {
	if a.review == nil || len(a.review.Comments) == 0 {
		a.footer.SetNotice("no comments to copy", true)
		return
	}
	payload := a.review.Bracket()
	encoded := base64.StdEncoding.EncodeToString([]byte(payload))
	if _, err := fmt.Fprintf(a.out, "\x1b]52;c;%s\x07", encoded); err != nil {
		a.footer.SetNotice("copy: "+err.Error(), true)
		return
	}
	a.footer.SetNotice(fmt.Sprintf("copied %d comments", len(a.review.Comments)), false)
}
