package app

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/bluespada/ranch"
	"github.com/bluespada/sit/internal/state"
)

const defaultLeader = "ctrl+s"

const pendingTimeout = 800 * time.Millisecond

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
	{"stage", []string{"space", "ctrl+s a"}},
	{"commit", []string{"c", "ctrl+s c c"}},
	{"enter", []string{"enter"}},
	{"escape", []string{"esc"}},
	{"quit", []string{"q", "shift+q"}},
	{"refresh", []string{"r"}},
	{"discard", []string{"d", "ctrl+s d"}},
	{"mark", []string{"x"}},
	{"branch_menu", []string{"b", "ctrl+s b"}},
	{"create", []string{"a"}},
	{"delete_branch", []string{"shift+d"}},
	{"fetch", []string{"f", "ctrl+s f"}},
	{"push", []string{"p", "ctrl+s p"}},
	{"pull", []string{"shift+p", "ctrl+s shift+p"}},
	{"stash", []string{"s", "ctrl+s s"}},
	{"line_mode", []string{"v"}},
	{"review_mode", []string{"shift+r", "ctrl+s c r"}},
	{"review_file", []string{"l"}},
	{"reset_review", []string{"shift+x"}},
	{"amend", []string{"shift+a"}},
	{"undo", []string{"u", "ctrl+s z"}},
	{"redo", []string{"shift+z"}},
	{"conflicts", []string{"m", "ctrl+s m"}},
	{"filter", []string{"/"}},
	{"quick_open", []string{"ctrl+p"}},
	{"command_palette", []string{"ctrl+shift+p"}},
	{"command_line", []string{":"}},
	{"sidebar_shrink", []string{"["}},
	{"sidebar_grow", []string{"]"}},
	{"expand_panel", []string{"z"}},
	{"help", []string{"?"}},
	{"preview_down", []string{"shift+j", "pgdown"}},
	{"preview_up", []string{"shift+k", "pgup"}},
	{"range_down", []string{"shift+down"}},
	{"range_up", []string{"shift+up"}},
	{"tab_new", []string{"ctrl+t"}},
	{"tab_close", []string{"ctrl+w"}},
	{"tab_prev", []string{"shift+h"}},
	{"tab_next", []string{"shift+l"}},
	{"settings", []string{"ctrl+,"}},
}

var actionLabels = map[string]string{
	"down":            "move down",
	"up":              "move up",
	"top":             "first",
	"bottom":          "last",
	"panel_next":      "next panel",
	"panel_prev":      "previous panel",
	"focus_files":     "files",
	"focus_branches":  "branches",
	"focus_commits":   "commits",
	"stage":           "stage",
	"commit":          "commit",
	"enter":           "open",
	"escape":          "cancel",
	"quit":            "quit",
	"refresh":         "refresh",
	"discard":         "discard",
	"mark":            "mark",
	"branch_menu":     "branches",
	"create":          "create branch/worktree",
	"delete_branch":   "delete branch",
	"fetch":           "fetch",
	"push":            "push",
	"pull":            "pull",
	"stash":           "stash",
	"line_mode":       "line staging",
	"review_mode":     "review",
	"review_file":     "review file",
	"reset_review":    "reset review (file/folder/all)",
	"amend":           "amend",
	"undo":            "undo commit",
	"redo":            "redo",
	"conflicts":       "conflicts",
	"filter":          "filter",
	"quick_open":      "go to file",
	"command_palette": "commands",
	"command_line":    "command",
	"sidebar_shrink":  "sidebar narrower",
	"sidebar_grow":    "sidebar wider",
	"expand_panel":    "expand panel",
	"help":            "help",
	"preview_down":    "scroll diff down",
	"preview_up":      "scroll diff up",
	"range_down":      "mark range down",
	"range_up":        "mark range up",
	"tab_new":         "open project",
	"tab_close":       "close project tab",
	"tab_prev":        "previous project",
	"tab_next":        "next project",
	"settings":        "settings",
}

type keymap struct {
	table    map[string]string
	prefixes map[string]bool
	primary  map[string]string
	leader   string
}

func keySig(key ranch.Key) string {
	return fmt.Sprintf("%d:%d", key.Mods, key.Code)
}

func parseSequence(spec string) ([]ranch.Key, bool) {
	fields := strings.Fields(spec)
	if len(fields) == 0 {
		return nil, false
	}
	keys := make([]ranch.Key, 0, len(fields))
	for _, field := range fields {
		key, ok := ParseKey(field)
		if !ok {
			return nil, false
		}
		keys = append(keys, key)
	}
	return keys, true
}

func seqSig(keys []ranch.Key) string {
	parts := make([]string, len(keys))
	for i, key := range keys {
		parts[i] = keySig(key)
	}
	return strings.Join(parts, " ")
}

func buildKeymap(overrides map[string]string) *keymap {
	return buildKeymapWithLeader(overrides, defaultLeader)
}

func buildKeymapWithLeader(overrides map[string]string, leader string) *keymap {
	if leader == "" {
		leader = defaultLeader
	}
	leader = strings.ToLower(strings.TrimSpace(leader))
	km := &keymap{
		table:    map[string]string{},
		prefixes: map[string]bool{},
		primary:  map[string]string{},
		leader:   leader,
	}
	for _, binding := range defaultBindings {
		for _, spec := range binding.keys {
			km.add(binding.action, withLeader(spec, leader), true)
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
		km.remove(action)
		for _, spec := range strings.Split(override, ",") {
			km.add(action, withLeader(strings.TrimSpace(spec), leader), false)
		}
	}
	return km
}

func withLeader(spec, leader string) string {
	spec = strings.ToLower(strings.TrimSpace(spec))
	if leader == defaultLeader {
		return spec
	}
	if strings.HasPrefix(spec, defaultLeader+" ") {
		return leader + spec[len(defaultLeader):]
	}
	return spec
}

func (km *keymap) add(action, spec string, keepPrimary bool) {
	keys, ok := parseSequence(spec)
	if !ok {
		return
	}
	km.table[seqSig(keys)] = action
	for i := 1; i < len(keys); i++ {
		km.prefixes[seqSig(keys[:i])] = true
	}
	if !keepPrimary {
		km.primary[action] = strings.TrimSpace(spec)
		return
	}
	if _, exists := km.primary[action]; !exists {
		km.primary[action] = strings.TrimSpace(spec)
	}
}

func (km *keymap) remove(action string) {
	for sig, mapped := range km.table {
		if mapped == action {
			delete(km.table, sig)
		}
	}
	delete(km.primary, action)
}

func (km *keymap) display(sig string) string {
	parts := strings.Split(sig, " ")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		out = append(out, keyPartName(part))
	}
	return strings.Join(out, " ")
}

func keyPartName(sig string) string {
	mods, code, ok := strings.Cut(sig, ":")
	if !ok {
		return sig
	}
	var mod ranch.Mods
	fmt.Sscanf(mods, "%d", &mod)
	var value int
	fmt.Sscanf(code, "%d", &value)
	var prefix strings.Builder
	if mod&ranch.ModCtrl != 0 {
		prefix.WriteString("ctrl+")
	}
	if mod&ranch.ModAlt != 0 {
		prefix.WriteString("alt+")
	}
	if mod&ranch.ModShift != 0 {
		if value >= 32 && value < 127 {
			prefix.WriteString("shift+")
		}
	}
	name := keyCodeName(ranch.KeyCode(value))
	if prefix.Len() == 0 {
		return strings.ToLower(name)
	}
	return strings.ToLower(prefix.String()) + name
}

func keyCodeName(code ranch.KeyCode) string {
	switch code {
	case ranch.KeyEnter:
		return "enter"
	case ranch.KeyEsc:
		return "esc"
	case ranch.KeyTab:
		return "tab"
	case ranch.KeySpace:
		return "space"
	case ranch.KeyUp:
		return "up"
	case ranch.KeyDown:
		return "down"
	case ranch.KeyLeft:
		return "left"
	case ranch.KeyRight:
		return "right"
	case ranch.KeyHome:
		return "home"
	case ranch.KeyEnd:
		return "end"
	case ranch.KeyPgUp:
		return "pgup"
	case ranch.KeyPgDown:
		return "pgdown"
	case ranch.KeyBackspace:
		return "backspace"
	case ranch.KeyDelete:
		return "delete"
	}
	return string(rune(code))
}

func (km *keymap) hints(actions []string, overrides map[string]string) []string {
	out := make([]string, 0, len(actions))
	for _, action := range actions {
		spec, ok := km.primary[action]
		if !ok {
			continue
		}
		label := overrides[action]
		if label == "" {
			label = actionLabels[action]
		}
		if label == "" {
			label = action
		}
		out = append(out, spec+" "+label)
	}
	return out
}

func (km *keymap) continuations(prefix string) string {
	parts := make([]string, 0)
	for sig, action := range km.table {
		if !strings.HasPrefix(sig, prefix+" ") {
			continue
		}
		rest := strings.TrimPrefix(sig, prefix+" ")
		if strings.Contains(rest, " ") {
			continue
		}
		label := actionLabels[action]
		if label == "" {
			label = action
		}
		parts = append(parts, keyPartName(rest)+" "+label)
	}
	slices.Sort(parts)
	return strings.Join(parts, " · ")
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

var actionPanels = map[string][]state.Focus{
	"stage":         {state.FocusFiles, state.FocusBranches},
	"discard":       {state.FocusFiles, state.FocusBranches},
	"mark":          {state.FocusFiles},
	"range_down":    {state.FocusFiles},
	"range_up":      {state.FocusFiles},
	"review_file":   {state.FocusFiles},
	"reset_review":  {state.FocusFiles},
	"delete_branch": {state.FocusBranches},
	"branch_menu":   {state.FocusBranches},
	"filter":        {state.FocusCommits},
}

func (a *App) actionAllowed(action string) bool {
	panels, ok := actionPanels[action]
	if !ok {
		return true
	}
	focus := a.layout.Focus.Get()
	for _, panel := range panels {
		if panel == focus {
			return true
		}
	}
	return false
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
		if a.layout.Focus.Get() == state.FocusBranches {
			a.checkout()
		} else {
			a.toggleStage()
		}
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
		if a.layout.Focus.Get() == state.FocusBranches {
			a.deleteSelectedBranch()
		} else {
			a.openDiscardMenu()
		}
	case "delete_branch":
		a.deleteSelectedBranch()
	case "mark":
		a.toggleMark()
	case "branch_menu":
		a.openBranchMenu()
	case "create":
		a.contextCreate()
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
	case "review_file":
		a.reviewSelectedFile()
	case "amend":
		a.startAmend()
	case "undo":
		if a.layout.Focus.Get() == state.FocusCommits {
			a.undoCommit()
		} else {
			a.undo()
		}
	case "redo":
		a.redo()
	case "reset_review":
		a.resetReviewScope()
	case "conflicts":
		a.openConflicts()
	case "filter":
		a.startFilter()
	case "quick_open":
		a.openQuickOpen("")
	case "command_palette":
		a.openCommandPalette()
	case "command_line":
		a.openCommandLine("")
	case "sidebar_shrink":
		a.ResizeSidebar(-2)
	case "sidebar_grow":
		a.ResizeSidebar(2)
	case "expand_panel":
		a.toggleExpand()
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
	case "tab_new":
		a.openProjectPrompt()
	case "tab_close":
		a.closeTab()
	case "tab_prev":
		a.cycleTab(-1)
	case "tab_next":
		a.cycleTab(1)
	case "settings":
		a.openSettings()
	case "projects":
		a.openProjectSelector()
	default:
		return false
	}
	return true
}
