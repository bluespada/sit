package components

import (
	"github.com/bluespada/ranch"
)

var helpBackground = "#1F2233"

type shortcut struct {
	key   string
	desc  string
	scope string
}

var shortcuts = []shortcut{
	{"j / k, ↑ / ↓", "move selection", "global"},
	{"ctrl+p", "go to file or hunk (> for commands)", "global"},
	{"ctrl+shift+p", "command palette", "global"},
	{":", "command line: gpush, gpull, greview, …", "global"},
	{"g / G", "first / last row", "global"},
	{"tab / shift+tab", "next / previous panel", "global"},
	{"1 / 2 / 3", "focus files / branches / commits", "global"},
	{"z", "expand or restore focused panel", "global"},
	{"ctrl+s c r", "review mode (alias R)", "global"},
	{"ctrl+s c c", "commit staged changes (alias c)", "global"},
	{"ctrl+s a", "stage or unstage (alias space)", "global"},
	{"ctrl+s f/p/P", "fetch / push / pull", "global"},
	{"u / ctrl+s z", "undo commit / last action, keep changes staged", "global"},
	{"Z", "redo last undone reset", "global"},
	{"esc", "cancel input, clear marks, or clear notice", "global"},
	{"r", "refresh repository", "global"},
	{"J / K", "scroll diff preview", "global"},
	{"[ / ]", "resize sidebar", "global"},
	{"q", "quit", "global"},
	{"space", "stage or unstage file, marked files, or whole folder", "files"},
	{"a", "stage all or unstage all", "files"},
	{"enter", "collapse folder or review selected file", "files"},
	{"l", "review selected file", "files"},
	{"x", "mark file for a batch action", "files"},
	{"shift+x", "reset review for file, folder, or /", "files"},
	{"shift+↑ / shift+↓", "mark a range of files", "files"},
	{"d", "discard options for selected or marked files", "files"},
	{"A", "amend the last commit", "files"},
	{"/", "filter commits", "global"},
	{"enter", "open the full-screen branches view", "branches"},
	{"space", "checkout selected branch", "branches"},
	{"a", "create branch or worktree (at the selected commit in Commits)", "branches"},
	{"d / shift+d", "delete selected branch (confirm)", "branches"},
	{"b", "branch menu (create, rename, merge, delete, worktrees)", "branches"},
	{"f / p / P", "fetch / push / pull", "branches"},
	{"s", "stash menu", "branches"},
	{"j / k, /, esc", "move, filter, leave the branches view", "branches"},
	{"enter", "commit actions: revert, reset soft/mixed/hard", "commits"},
	{"a", "new branch at the selected commit", "commits"},
	{"u", "uncommit selected commit", "commits"},
	{"v", "line staging mode", "line"},
	{"space / d", "stage / discard picked lines or hunk", "line"},
	{"j / k, v", "move cursor and select a block", "review"},
	{"gg / G, gv", "first / last line, reselect range", "review"},
	{"click", "focus a diff line or comment anchor", "review"},
	{"ctrl+d / u, ctrl+f / b", "half / full page down and up", "review"},
	{"H / M / L, zz / zt / zb", "viewport jump, place cursor line", "review"},
	{"[h / ]h, [c / ]c", "previous / next hunk or comment", "review"},
	{"/, n / N", "search the diff, next / previous match", "review"},
	{"ctrl+o / ctrl+i, ''", "jump back / forward, previous position", "review"},
	{"m{a-z} / '{a-z}", "set a mark / jump to a mark", "review"},
	{"u / ctrl+r", "undo / redo review edits", "review"},
	{"o", "switch selection end", "review"},
	{"c", "comment on line or block (multi-line popup)", "review"},
	{"R", "reply to comment under cursor", "review"},
	{"t / r", "cycle severity / status", "review"},
	{"V / i / e / y / w", "verdict / summary / export / copy / save", "review"},
	{"x / X", "delete comment block / reset review (file, folder, /)", "review"},
	{"h / esc", "leave review mode", "review"},
}

type HelpModal struct {
	Context string
}

func (HelpModal) OnKey(key ranch.Key) bool {
	if isModalEscape(key) {
		ranch.Pop(nil)
		return true
	}
	if key.Mods != 0 {
		return false
	}
	switch key.Code {
	case '?', 'q', 'Q':
		ranch.Pop(nil)
	}
	return true
}

func (h HelpModal) Render() ranch.Element {
	rows := make([]ranch.Element, 0, len(shortcuts)+2)
	if h.Context != "" {
		rows = append(rows, ranch.Text{
			Style: clipped(ranch.TextStyle{Bold: true, Color: ranch.ColorCyan}),
			Child: "context: " + h.Context,
		})
	}
	for _, sc := range shortcuts {
		if h.Context != "" && sc.scope != "global" && sc.scope != h.Context {
			continue
		}
		if h.Context == "" && sc.scope != "global" {
			continue
		}
		rows = append(rows, ranch.Box{
			Style: ranch.BoxStyle{
				Flex: ranch.StyleFlexRow,
				Gap:  2,
			},
			Children: []ranch.Element{
				ranch.Text{
					Style: clipped(ranch.TextStyle{Bold: true, Color: ranch.ColorYellow}),
					Child: sc.key,
				},
				ranch.Text{
					Style: clipped(ranch.TextStyle{Color: ranch.ColorHex(defaultFg)}),
					Child: sc.desc,
				},
			},
		})
	}
	rows = append(rows, ranch.Text{
		Style: ranch.TextStyle{Dim: true, Color: ranch.ColorBrightBlack, Wrap: ranch.WrapStyle{Overflow: ranch.TextOverflowClip}},
		Child: "press ? or esc to close",
	})
	content := rows
	maxRows := 24
	if size := ranch.TerminalSize(); size.Height > 0 {
		maxRows = max(size.Height-8, 4)
	}
	if len(rows) > maxRows {
		content = []ranch.Element{
			ranch.ScrollView{
				Style: ranch.ScrollStyle{
					Height:          maxRows,
					ScrollBarCustom: thinScrollBar(),
					HideAfter:       scrollBarIdle,
				},
				Child: ranch.Box{
					Style:    ranch.BoxStyle{Flex: ranch.StyleFlexCol},
					Children: rows,
				},
			},
		}
	}
	return ranch.Box{
		Style: ranch.BoxStyle{
			Flex:       ranch.StyleFlexCol,
			Width:      modalWidth(56),
			Padding:    ranch.Padding{Top: 1, Right: 2, Bottom: 1, Left: 2},
			Border:     ranch.BorderOutline{BorderLabel: "Keybindings", Variant: ranch.BorderVariantRounded},
			Color:      borderActiveColor,
			Background: ranch.ColorHex(helpBackground),
		},
		Children: content,
	}
}

func modalWidth(preferred int) int {
	size := ranch.TerminalSize()
	if size.Width <= 0 {
		return preferred
	}
	return min(preferred, max(size.Width-4, 20))
}
