package app

import (
	"fmt"
	"slices"
	"strings"

	"github.com/bluespada/ranch"
	"github.com/bluespada/sit/internal/state"
)

type keyBinding struct {
	action string
	keys   []string
}

var defaultBindings = []keyBinding{
	{"down", []string{"j", "down"}},
	{"up", []string{"k", "up"}},
	{"top", []string{"g", "home"}},
	{"bottom", []string{"shift+g", "shift+end"}},
	{"panel_next", []string{"tab"}},
	{"panel_prev", []string{"shift+tab"}},
	{"focus_files", []string{"1"}},
	{"focus_branches", []string{"2"}},
	{"focus_commits", []string{"3"}},
	{"stage", []string{"space"}},
	{"commit", []string{"c"}},
	{"enter", []string{"enter"}},
	{"escape", []string{"esc"}},
	{"quit", []string{"q", "shift+q"}},
	{"refresh", []string{"r"}},
	{"discard", []string{"d"}},
	{"mark", []string{"x"}},
	{"branch_menu", []string{"b"}},
	{"fetch", []string{"f"}},
	{"push", []string{"p"}},
	{"pull", []string{"shift+p"}},
	{"stash", []string{"s"}},
	{"line_mode", []string{"v"}},
	{"review_mode", []string{"shift+r"}},
	{"amend", []string{"shift+a"}},
	{"undo", []string{"u"}},
	{"conflicts", []string{"m"}},
	{"filter", []string{"/"}},
	{"sidebar_shrink", []string{"["}},
	{"sidebar_grow", []string{"]"}},
	{"help", []string{"?"}},
	{"preview_down", []string{"shift+j", "pgdown"}},
	{"preview_up", []string{"shift+k", "pgup"}},
	{"range_down", []string{"shift+down"}},
	{"range_up", []string{"shift+up"}},
}

func keySig(key ranch.Key) string {
	return fmt.Sprintf("%d:%d", key.Mods, key.Code)
}

func buildKeymap(overrides map[string]string) map[string]string {
	table := map[string]string{}
	for _, binding := range defaultBindings {
		for _, spec := range binding.keys {
			if key, ok := ParseKey(strings.TrimSpace(spec)); ok {
				table[keySig(key)] = binding.action
			}
		}
	}
	actions := make([]string, 0, len(overrides))
	for action := range overrides {
		actions = append(actions, action)
	}
	slices.Sort(actions)
	for _, action := range actions {
		override := overrides[action]
		if override == "" {
			continue
		}
		for sig, mapped := range table {
			if mapped == action {
				delete(table, sig)
			}
		}
		for _, spec := range strings.Split(override, ",") {
			if key, ok := ParseKey(strings.TrimSpace(spec)); ok {
				table[keySig(key)] = action
			}
		}
	}
	return table
}

func ParseKey(spec string) (ranch.Key, bool) {
	if spec == "" {
		return ranch.Key{}, false
	}
	parts := strings.Split(spec, "+")
	var mods ranch.Mods
	for _, part := range parts[:len(parts)-1] {
		switch strings.ToLower(part) {
		case "shift":
			mods |= ranch.ModShift
		case "ctrl":
			mods |= ranch.ModCtrl
		case "alt":
			mods |= ranch.ModAlt
		case "super":
			mods |= ranch.ModSuper
		default:
			return ranch.Key{}, false
		}
	}
	code, ok := keyCode(parts[len(parts)-1])
	if !ok {
		return ranch.Key{}, false
	}
	return ranch.Key{Code: code, Mods: mods}, true
}

func keyCode(name string) (ranch.KeyCode, bool) {
	if runes := []rune(name); len(runes) == 1 {
		r := runes[0]
		if r >= 'A' && r <= 'Z' {
			r = r - 'A' + 'a'
		}
		return ranch.KeyCode(r), true
	}
	switch strings.ToLower(name) {
	case "enter":
		return ranch.KeyEnter, true
	case "esc", "escape":
		return ranch.KeyEsc, true
	case "tab":
		return ranch.KeyTab, true
	case "space":
		return ranch.KeySpace, true
	case "up":
		return ranch.KeyUp, true
	case "down":
		return ranch.KeyDown, true
	case "left":
		return ranch.KeyLeft, true
	case "right":
		return ranch.KeyRight, true
	case "home":
		return ranch.KeyHome, true
	case "end":
		return ranch.KeyEnd, true
	case "pgup":
		return ranch.KeyPgUp, true
	case "pgdown":
		return ranch.KeyPgDown, true
	case "backspace":
		return ranch.KeyBackspace, true
	case "delete":
		return ranch.KeyDelete, true
	}
	return 0, false
}

func (a *App) runAction(action string) bool {
	switch action {
	case "down":
		a.move(1)
	case "up":
		a.move(-1)
	case "top":
		a.jump(true)
	case "bottom":
		a.jump(false)
	case "panel_next":
		a.setFocus(a.layout.Focus.Get().Next())
	case "panel_prev":
		a.setFocus(a.layout.Focus.Get().Prev())
	case "focus_files":
		a.setFocus(state.FocusFiles)
	case "focus_branches":
		a.setFocus(state.FocusBranches)
	case "focus_commits":
		a.setFocus(state.FocusCommits)
	case "stage":
		a.toggleStage()
	case "commit":
		a.startCommit()
	case "enter":
		a.enter()
	case "escape":
		a.escape()
	case "quit":
		ranch.Quit()
	case "refresh":
		a.refresh()
	case "discard":
		a.openDiscardMenu()
	case "mark":
		a.toggleMark()
	case "branch_menu":
		a.openBranchMenu()
	case "fetch":
		a.fetch()
	case "push":
		a.push()
	case "pull":
		a.pull()
	case "stash":
		a.openStashMenu()
	case "line_mode":
		a.toggleLineMode()
	case "review_mode":
		a.toggleReviewMode()
	case "amend":
		a.startAmend()
	case "undo":
		a.undo()
	case "conflicts":
		a.openConflicts()
	case "filter":
		a.startFilter()
	case "sidebar_shrink":
		a.ResizeSidebar(-2)
	case "sidebar_grow":
		a.ResizeSidebar(2)
	case "help":
		a.toggleHelp()
	case "preview_down":
		a.ScrollPreview(1)
	case "preview_up":
		a.ScrollPreview(-1)
	case "range_down":
		a.extendMark(1)
	case "range_up":
		a.extendMark(-1)
	default:
		return false
	}
	return true
}
