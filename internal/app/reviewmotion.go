package app

import (
	"slices"
	"strings"

	"github.com/bluespada/ranch"
	"github.com/bluespada/sit/internal/components"
	"github.com/bluespada/sit/internal/review"
)

type reviewSnapshot struct {
	comments []review.Comment
	verdict  string
}

func (a *App) snapshotReview() {
	if a.review == nil {
		return
	}
	a.reviewUndo = append(a.reviewUndo, a.currentReviewSnapshot())
	if len(a.reviewUndo) > 100 {
		a.reviewUndo = a.reviewUndo[1:]
	}
	a.reviewRedo = nil
}

func (a *App) currentReviewSnapshot() reviewSnapshot {
	if a.review == nil {
		return reviewSnapshot{}
	}
	return reviewSnapshot{comments: slices.Clone(a.review.Comments), verdict: a.review.Verdict}
}

func (a *App) restoreReview(s reviewSnapshot) {
	if a.review == nil {
		return
	}
	a.review.Comments = s.comments
	a.review.Verdict = s.verdict
	a.reviewIndex = -1
	a.saveReview()
	a.refreshMarks()
}

func (a *App) undoReview() {
	if len(a.reviewUndo) == 0 {
		a.footer.SetNotice("nothing to undo", false)
		return
	}
	prev := a.reviewUndo[len(a.reviewUndo)-1]
	a.reviewUndo = a.reviewUndo[:len(a.reviewUndo)-1]
	a.reviewRedo = append(a.reviewRedo, a.currentReviewSnapshot())
	a.restoreReview(prev)
	a.footer.SetNotice("review undone", false)
}

func (a *App) redoReview() {
	if len(a.reviewRedo) == 0 {
		a.footer.SetNotice("nothing to redo", false)
		return
	}
	next := a.reviewRedo[len(a.reviewRedo)-1]
	a.reviewRedo = a.reviewRedo[:len(a.reviewRedo)-1]
	a.reviewUndo = append(a.reviewUndo, a.currentReviewSnapshot())
	a.restoreReview(next)
	a.footer.SetNotice("review redone", false)
}

func (a *App) pushJump() {
	cur := a.preview.CursorLine()
	if cur < 0 {
		return
	}
	a.reviewPrevPos = cur
	a.reviewHasPrev = true
	n := len(a.jumpBackStack)
	if n > 0 && a.jumpBackStack[n-1] == cur {
		a.jumpForwardStack = nil
		return
	}
	a.jumpBackStack = append(a.jumpBackStack, cur)
	if len(a.jumpBackStack) > 100 {
		a.jumpBackStack = a.jumpBackStack[1:]
	}
	a.jumpForwardStack = nil
}

func (a *App) jumpBack() {
	if len(a.jumpBackStack) == 0 {
		a.footer.SetNotice("no earlier position", false)
		return
	}
	cur := a.preview.CursorLine()
	prev := a.jumpBackStack[len(a.jumpBackStack)-1]
	a.jumpBackStack = a.jumpBackStack[:len(a.jumpBackStack)-1]
	if cur >= 0 {
		a.jumpForwardStack = append(a.jumpForwardStack, cur)
		a.reviewPrevPos = cur
		a.reviewHasPrev = true
	}
	a.preview.SetCursor(prev)
}

func (a *App) jumpForward() {
	if len(a.jumpForwardStack) == 0 {
		a.footer.SetNotice("no later position", false)
		return
	}
	cur := a.preview.CursorLine()
	next := a.jumpForwardStack[len(a.jumpForwardStack)-1]
	a.jumpForwardStack = a.jumpForwardStack[:len(a.jumpForwardStack)-1]
	if cur >= 0 {
		a.jumpBackStack = append(a.jumpBackStack, cur)
		a.reviewPrevPos = cur
		a.reviewHasPrev = true
	}
	a.preview.SetCursor(next)
}

func (a *App) jumpPrevious() {
	if !a.reviewHasPrev {
		return
	}
	cur := a.preview.CursorLine()
	prev := a.reviewPrevPos
	a.reviewPrevPos = cur
	a.preview.SetCursor(prev)
}

func (a *App) jumpCursorEnd(top bool) {
	a.pushJump()
	a.preview.JumpCursor(top)
}

func (a *App) jumpViewport(where int) {
	line := a.preview.ViewportLine(where)
	if line < 0 {
		return
	}
	a.pushJump()
	a.preview.SetCursor(line)
}

func (a *App) jumpHunkBy(delta int) {
	lines := a.preview.Lines()
	if len(lines) == 0 {
		return
	}
	cur := a.preview.CursorLine()
	target := -1
	if delta > 0 {
		for i := max(cur+1, 0); i < len(lines); i++ {
			if lines[i].Kind == components.LineHunk {
				target = i
				break
			}
		}
	} else {
		h := cur
		for h >= 0 && lines[h].Kind != components.LineHunk {
			h--
		}
		for i := h - 1; i >= 0; i-- {
			if lines[i].Kind == components.LineHunk {
				target = i
				break
			}
		}
	}
	if target < 0 {
		return
	}
	a.pushJump()
	a.preview.SelectNearest(target)
}

func (a *App) movePageCursor(dir, denom int) {
	step := max(a.preview.VisibleRows()/max(denom, 1), 1)
	a.preview.MoveCursor(dir * step)
}

func (a *App) startReviewSearch() {
	a.prompt("Search diff", a.reviewSearch, func(pattern string) {
		a.reviewSearch = pattern
		if pattern == "" {
			a.footer.SetNotice("search cleared", false)
			return
		}
		if !a.searchReview(1) {
			a.footer.SetNotice("no match: "+pattern, true)
			return
		}
		a.footer.SetNotice("search: "+pattern, false)
	})
}

func (a *App) searchReview(dir int) bool {
	pattern := a.reviewSearch
	if pattern == "" {
		a.footer.SetNotice("no search pattern", true)
		return false
	}
	lines := a.preview.Lines()
	n := len(lines)
	if n == 0 {
		return false
	}
	cur := a.preview.CursorLine()
	if cur < 0 {
		if dir > 0 {
			cur = -1
		} else {
			cur = n
		}
	}
	lower := strings.ToLower(pattern)
	for step := 1; step <= n; step++ {
		idx := ((cur+dir*step)%n + n) % n
		line := lines[idx]
		if line.Kind != components.LineAdd && line.Kind != components.LineDel && line.Kind != components.LineCtx {
			continue
		}
		if strings.Contains(strings.ToLower(line.Text()), lower) {
			a.pushJump()
			a.preview.SetCursor(idx)
			return true
		}
	}
	return false
}

func (a *App) setReviewMark(ch byte) {
	cur := a.preview.CursorLine()
	if cur < 0 {
		return
	}
	if a.reviewMarks == nil {
		a.reviewMarks = map[byte]int{}
	}
	a.reviewMarks[ch] = cur
	a.footer.SetNotice("mark "+string(ch), false)
}

func (a *App) jumpReviewMark(ch byte) {
	pos, ok := a.reviewMarks[ch]
	if !ok {
		a.footer.SetNotice("mark not set: "+string(ch), true)
		return
	}
	if pos < 0 || pos >= len(a.preview.Lines()) {
		a.footer.SetNotice("mark outside diff", true)
		return
	}
	a.pushJump()
	a.preview.SetCursor(pos)
}

func (a *App) reviewCtrlKey(key ranch.Key) bool {
	switch key.Code {
	case 'd':
		a.movePageCursor(1, 2)
	case 'u':
		a.movePageCursor(-1, 2)
	case 'f':
		a.movePageCursor(1, 1)
	case 'b':
		a.movePageCursor(-1, 1)
	case 'o':
		a.jumpBack()
	case 'i':
		a.jumpForward()
	case 'r':
		a.redoReview()
	default:
		return false
	}
	return true
}

func (a *App) reviewPendingAction(pending byte, key ranch.Key) bool {
	if key.Mods != 0 {
		return false
	}
	switch pending {
	case 'g':
		switch key.Code {
		case 'g':
			a.jumpCursorEnd(true)
			return true
		case 'v':
			a.preview.Reselect()
			return true
		}
	case 'z':
		switch key.Code {
		case 'z':
			a.preview.PlaceCursor(1)
			return true
		case 't':
			a.preview.PlaceCursor(0)
			return true
		case 'b':
			a.preview.PlaceCursor(2)
			return true
		}
	case 'm':
		if key.Code >= 'a' && key.Code <= 'z' {
			a.setReviewMark(byte(key.Code))
			return true
		}
	case '\'':
		if key.Code == '\'' {
			a.jumpPrevious()
			return true
		}
		if key.Code >= 'a' && key.Code <= 'z' {
			a.jumpReviewMark(byte(key.Code))
			return true
		}
	case ']', '[':
		switch key.Code {
		case 'c':
			if pending == ']' {
				a.jumpComment(1)
			} else {
				a.jumpComment(-1)
			}
			return true
		case 'h':
			if pending == ']' {
				a.jumpHunkBy(1)
			} else {
				a.jumpHunkBy(-1)
			}
			return true
		}
	}
	return false
}
