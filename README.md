# sit

A terminal UI for reviewing, staging, and committing git changes, built with
[ranch](https://github.com/bluespada/ranch).

![sit screenshot](assets/screenshot.png)

## Features

- Commit log lane graph (`○` commit, `◎` merge, parent-topology lanes, branch
  drawing glyphs on kitty/ghostty, colors per lane; pushed hashes green,
  unpushed yellow).
- Project tabs on the top bar as filled pills (one per repository; active pill
  in the accent color), the status bar shows a mode pill, key hints, and the
  repository status (branch pill, HEAD hash, sync state, change counts), and a
  resizable sidebar holds the file tree with branches and recent commits below;
  collapses under 80 columns, `z` expands the focused panel.
- Settings page (`ctrl+,`, `:settings`, `:config`) listing the `ranch-ui-kit`
  colorschemes with live apply and a config summary; colorschemes and custom
  theme/key overrides are read from the global config and merged with
  `.git/sit.json`.
- Project home when launched outside a repository, backed by recent-project
  history (`internal/projects`, stored under the state dir), plus a
  `:projects` selector inside the app.
- Diff preview with line-number gutter, Chroma highlighting, word wrap, wrap
  markers, `+n −n` stats, and image preview.
- Review comments boxed around their anchored lines (`┌ ├ └ │`, header, body,
  folded `↳ ✓ #2 nit · resolved · body` replies); Files rows add an `R` prefix
  and color the code red, yellow, or green by state.
- Multi-select (`x`, `shift+↑/↓`), hunk and line staging, conflict resolver,
  stash, amend, reflog undo/redo.
- Branch and worktree management (default `.worktree`), fetch/pull/push.
- Review mode with threads, severity, status, a blocker gate, clipboard
  export, and a shared `.git/review.sit` file.
- Branch log preview: graph lanes, ref pills, subject, author, date, and hash
  in aligned columns (truncated with `…` to fit), using the same graph glyphs
  as the Commits panel.
- Command line (`:`), go-to (`ctrl+p`), command palette (`ctrl+shift+p`);
  theme and keybindings in the global config merged with `.git/sit.json`;
  fsnotify watching; background startup with git timeouts and disabled prompts.
- Project tabs on the top bar: one pill per repository (`ctrl+t` opens a
  project path, `H`/`L` switch, `ctrl+w` closes, `sit path...` opens several,
  `:projects` opens the recent-project selector).
  Launching outside a repository opens the project home with recent projects
  (`o` open path, `n` init here, `d` forget). Config/state dirs resolve per OS
  (`internal/util/resolver`).

## Build and run

Go 1.27 or newer to build; `git` on `PATH` at runtime.

```sh
go build -o sit ./cmd
./sit
```

Or with `just`:

```sh
just build         # writes build/sit
just build-install # installs to ${BIN_DIR:-$HOME/.local/bin}/sit
just run           # go run ./cmd
```

Or run directly from the repository:

```sh
go run ./cmd -C /path/to/repo
```

Flags:

- `-C dir` runs in the repository containing `dir` (default `.`).
- `-inline` draws below the prompt instead of the alternate screen.
- `-fps n` caps frame draws per second (default 60).
- `-debug-pprof` serves Go pprof on `http://127.0.0.1:6060/debug/pprof/` for
  CPU, heap, and goroutine profiles.

## Keys

Leader (`ctrl+s`, remappable with `leader` in config): `ctrl+s` alone does
nothing, the next key completes the command. A pending leader shows in the
status bar with its valid continuations; `esc` or any unknown key cancels it,
and it times out after 800 ms. Every chord has a single-key alias.

Panel-specific keys only act while their panel has focus. Global keys:
switching panels, `r` refresh, `R` review mode, `J`/`K` preview scroll, `[`/`]`,
`z`, `?`, `:` command line, `ctrl+p`, `ctrl+shift+p`, `ctrl+,` settings,
`ctrl+t` open project,
`ctrl+w` close project tab, `H`/`L` previous/next project, and the repository
keys `f`, `p`, `P`, `s`, `m`, `u`, `Z`. `a` is contextual: stage all in Files,
create in Branches, new branch at the selected commit in Commits.

- `ctrl+s c r`: review mode (alias `R`)
- `ctrl+s c c`: commit staged changes (alias `c`)
- `ctrl+s a`: stage or unstage selected or marked files (alias `space`)
- `ctrl+s d`: discard menu (alias `d`)
- `ctrl+s b`: branch menu (alias `b`)
- `ctrl+s s`: stash menu (alias `s`)
- `ctrl+s f` / `p` / `P`: fetch / push / pull
- `ctrl+s m`: resolve merge conflicts (alias `m`)
- `ctrl+s z`: undo via reflog (alias `u`)

Files panel:

- `space`: stage or unstage the selected file, all marked files when any are
  marked, or every change under a selected folder or `/`.
- `a`: stage all changes, or unstage all when everything is staged.
- `enter`: collapse or expand the selected folder; on a file, enter review mode
  for the selected diff (alias `R`).
- `l`: enter review mode for the selected file.
- `x`: mark or unmark the selected file.
- `shift+↑` / `shift+↓`: mark a range from the cursor.
- `d`: open the discard menu (delete untracked file, unstage, discard unstaged
  or staged changes), or discard/unstage the marked set.
- `c`: commit staged changes in a popup with a required `Summary` and an
  optional multi-line `Description`; `tab` switches fields, `enter` on Summary
  or `ctrl+enter` commits, `esc` cancels.
- `A`: amend the last commit, prefilled with its message.
- `v`: line staging mode (see below).

Every panel:

- `j`/`k` or arrows: move selection; `g`/`G` or Home/End: first or last row.
- `tab`/`shift+tab` or `1`/`2`/`3`: switch panels; `[`/`]`: resize the sidebar;
  `z`: expand the focused panel, or restore the layout.
- `J`/`K` or PgUp/PgDn: scroll the diff preview; `r`: refresh repository state;
  `R`: review mode; `Z`: redo the last undone reset (`git reset --soft` back to
  the saved hash).
- `ctrl+p`: go to file, hunk, or comment; type `>` to search commands instead.
- `ctrl+shift+p`: command palette over every action with its key.
- `:`: command line on the footer row (`:gpush -u`, `:gpull --rebase`,
  `:greview approve`); suggestions show above it, `tab` completes, `up`/`down`
  select, `enter` runs, `esc` cancels.
- `?`: keybind help for the focused panel or mode; `q` or `ctrl+c`: quit.
- `esc`: cancel the commit input, clear marks, or dismiss a notice (and close
  the active popup).

Branches panel:

- `enter`: open the full-screen branches view (branch list with `◉` current /
  `○` branch / `●` linked worktree nodes and `├─`/`╰─` connectors, filter line,
  `a` create, `enter` checkout, `d` delete, `b` menu, `/` filter, `esc` back).
- `space`: checkout the selected branch.
- `a`: open the create popup: `Name`, `Kind` (`branch` or `worktree`), and for a
  worktree a `Path` prefilled `<worktree_dir>/<name>` (default `.worktree`).
  `tab` switches fields, `enter` on Kind toggles, `enter` on Name/Path or
  `ctrl+enter` creates, `esc` cancels.
- `d` / `shift+d`: delete the selected branch (`git branch -D`), behind a
  confirmation popup; refuses the current branch.
- `b`: branch menu: create branch, create worktree, rename, merge, delete,
  remove worktree, prune worktrees.

Rows show the branch age (`21h`, `3d`), `*` for the current branch with `↑n` /
`↓n` ahead/behind, and `(worktree)` or `(worktree <path>)` when a branch is
checked out in another worktree.

Commits panel:

- `a`: create a new branch at the selected commit.
- `enter`: commit actions menu for the selected commit: revert it
  (`git revert --no-edit`), or reset soft / mixed / hard to it, each behind a
  confirmation (hard warns that staged and working tree changes are lost).
- `u`: uncommit the selected commit softly to its parent.

Repository:

- `f` / `p` / `P`: fetch / push / pull. `p` with no upstream asks before
  running `git push -u origin <branch>`.
- `s`: stash menu: push with a message, pop, apply, drop, or view any listed
  stash's diff (view opens in a scrollable text modal).
- `m`: resolve merge conflicts, ours or theirs per block.
- `u` on the Commits panel: uncommit the selected commit with `git reset
  --soft` to its parent; the index and working tree are kept, so the commit's
  changes (and any newer commits) come back staged. Elsewhere `u` undoes the
  last action by moving HEAD to the previous reflog entry with `git reset
  --soft`.
- `/`: filter commits by hash or subject substring.

Line staging mode (`v`):

- `j`/`k` or arrows: move the line cursor across added and removed lines;
  file and hunk headers are skipped.
- `v`: start or end a range selection.
- `x`: pick or unpick the cursor line.
- `space`: stage the picked lines, or the whole hunk when nothing is picked.
  Staged diffs unstage with a reverse apply.
- `d`: discard the picked lines or whole hunk after a confirmation; unstaged
  diffs reverse-apply to the worktree, staged diffs reverse-apply to the index
  and worktree. Untracked files are refused here.
- `esc`: leave line mode.

Review mode (`R`):

- `j`/`k`, `v`: move the line cursor and select a block (ranges cover added,
  removed, and context lines; `v` again clears the selection). Entering review
  mode starts on the first diff line and the cursor skips file and hunk
  headers; untracked files render as a new-file diff and can be commented too.
- `gg` / `G`: jump to the first or last diff line. Clicking a diff line or a
  comment row focuses that line (mouse clicks are ignored outside review mode).
- `ctrl+d` / `ctrl+u` half-page and `ctrl+f` / `ctrl+b` full-page cursor moves;
  `H` / `M` / `L` jump to the top, middle, or bottom of the viewport; `zz` /
  `zt` / `zb` place the cursor line center, top, or bottom.
- `]h` / `[h` next or previous hunk; `]c` / `[c` next or previous comment.
- `/` searches the diff for text (`n` / `N` next or previous match).
- `ctrl+o` / `ctrl+i` jump back or forward through the jumplist; `''` returns to
  the previous position; `m{a-z}` sets a mark and `'{a-z}` jumps to it.
- `o` switches the selection end; `gv` reselects the last range.
- `u` / `ctrl+r` undo or redo review edits (comments and verdict).
- `c`: add a comment on the cursor line or selected block in a bordered
  multi-line popup (`enter` newline, `tab` or `ctrl+enter` saves, `esc`
  cancels).
- `R`: reply to the comment under the cursor; the reply is stored with
  `parent` set to that comment.
- `t`: cycle severity (`blocker`, `major`, `minor`, `nit`).
- `r`: cycle status (`open`, `resolved`, `wontfix`).
- `V`: cycle the review verdict.
- `i`: review summary.
- `e`: export the unified diff with inline comments.
- `y`: copy the review in bracket form to the clipboard (OSC 52).
- `w`: save `.git/review.sit` (comments also autosave on change).
- `x`: delete the comment block under the cursor (with its replies).
- `X`: reset the review for the selected Files row after a confirmation: a
  file clears its comments, a folder clears every comment under it, and `/`
  clears all comments and the verdict.
- `esc` or `h`: leave review mode.

The first local comment records the current short HEAD in `head`; the summary
(`i`) warns when the review was written against a different HEAD so anchors may
have drifted.

While any `blocker` comment is open, staging that file and committing are
refused until it is resolved or marked `wontfix`.

## Commands

`:` opens the command line in the footer row with a suggestion list above it:
`tab` completes the selected command or option, `up`/`down` move the selection.
`ctrl+p` opens a go-to over changed files, preview hunks (searched by their
changed line contents), and review comments; typing `>` searches commands
there. `ctrl+shift+p` opens the command palette. Paths, command names, and
aliases match fuzzily as subsequences; hunk contents and comment bodies are
ranked by a BM25 index (`internal/util/bm25`).

- `:review [approve|request-changes|comment|none]` (alias `:greview`): enter
  or leave review mode, or set the verdict directly.
- `:push [-u] [-f]` (alias `:gpush`): push; `-u` sets upstream, `-f` pushes
  with `--force-with-lease`.
- `:pull [--rebase]` (alias `:gpull`): pull; `--rebase` runs `git pull --rebase`.
- `:fetch` (alias `:gfetch`): fetch from the remote.
- `:settings` (alias `:config`): open the settings page.
- `:projects` (aliases `:project`, `:ps`): open the project selector.
- `:tab-new`, `:tab-close`, `:tab-next`, `:tab-prev`: manage project tabs.
- Every keymap action has a command name: `:commit`, `:amend`, `:stage`,
  `:discard`, `:branch`, `:create`, `:stash`, `:conflicts`, `:undo`, `:redo`,
  `:refresh`, `:filter`, `:line`, `:review-file`, `:reset-review`, `:expand`,
  `:files`, `:branches`, `:commits`, `:help`, `:quit`, `:sidebar-narrow`,
  `:sidebar-wide`.

## Config

Config is read from the global `~/.config/sit/config.json` (`$XDG_CONFIG_HOME/sit`,
`~/Library/Application Support/sit` on macOS, `%AppData%\sit` on Windows, or
`$SIT_CONFIG_DIR`), then `.git/sit.json` is merged on top: scalars from the repo
replace the global value, `theme` and `keys` merge per key. The settings page
(`ctrl+,`, `:settings`, `:config`) writes the colorscheme to the global file.

```json
{
  "leader": "ctrl+s",
  "colorscheme": "tokyo-night",
  "graph": "auto",
  "worktree_dir": ".worktree",
  "theme": {
    "added_bg": "#1F3A2D",
    "removed_bg": "#3A2126",
    "selected_bg": "#2A2D3A",
    "marked_bg": "#2E5A44"
  },
  "keys": {
    "stage": "ctrl+s a"
  }
}
```

`graph` selects the commit graph glyphs: `auto` (default, branch-drawing on
kitty/ghostty), `branch` (force connected branch-drawing glyphs), or `box`
(force the plain `○ ◎ │ ─` symbols).

`colorscheme` applies a `ranch-ui-kit` theme palette (the active theme is
registered with the kit provider). Built-in names: `default`, `tokyo-night`,
`catppuccin-mocha`, `catppuccin-latte`, `dracula`, `nord`, `gruvbox-dark`,
`kanagawa`, `one-dark`, `graphite`, `aurora`, `bluloco-dark`, `brogrammer`,
`rose-pine`, `rose-pine-moon`. Unknown names are ignored and the built-in
colors stay. Theme overrides in `theme` still win over the scheme.

`worktree_dir` is the directory new worktrees are placed under, relative to the
repository root (default `.worktree`).

`leader` remaps the prefix used by every chord binding (`"leader": "ctrl+space"`
makes `ctrl+s c c` become `ctrl+space c c`). Key specs may be key sequences:
whitespace-separated keys, each a rune or a name, optionally prefixed with
`shift+`, `ctrl+`, or `alt+`.

Theme keys: `default_fg`, `header_dim`, `hunk`, `hash`, `added`, `removed`,
`added_bg`, `removed_bg`, `cursor_bg`, `picked_bg`, `selected_bg`,
`marked_bg`, `footer_bg`, `hint`, `chip_bg`, `mode`, `header_bg`, `help_bg`,
`border`, `border_active`. `help_bg` empty falls back to the terminal's
background (`COLORFGBG`) or a 256-color default.

Key overrides replace an action's default keys. Actions: `down`, `up`, `top`,
`bottom`, `panel_next`, `panel_prev`, `focus_files`, `focus_branches`,
`focus_commits`, `stage`, `commit`, `enter`, `escape`, `quit`, `refresh`,
`discard`, `mark`, `branch_menu`, `create`, `delete_branch`, `fetch`, `push`,
`pull`, `stash`, `line_mode`, `review_mode`, `review_file`, `reset_review`,
`amend`, `undo`, `redo`, `conflicts`, `filter`, `quick_open`,
`command_palette`, `command_line`, `sidebar_shrink`, `sidebar_grow`,
`expand_panel`, `help`, `preview_down`, `preview_up`, `range_down`,
`range_up`, `tab_new`, `tab_close`, `tab_prev`, `tab_next`, `settings`,
`projects`. Key specs use a single rune or a name (`enter`, `esc`, `tab`,
`space`, `up`, `down`, `left`, `right`, `home`, `end`, `pgup`, `pgdown`,
`backspace`, `delete`), optionally prefixed with `shift+`, `ctrl+`, or `alt+`.

## Review mode

Review mode never touches the worktree. Every diff line is selectable; a
comment anchors to one line or to a selected block. Comments carry a severity
(`blocker`, `major`, `minor`, `nit`), a body, and a state (`open`, `resolved`,
`wontfix`), with `parent` linking replies into a thread.

Reviews are stored at `.git/review.sit` in the current clone:

### `review.sit` format

Plain text, one record per line. A key/value header names the snapshot, then a
tab-separated table with a header row:

```text
sit-review	1
repo	github.com/bluespada/sit
head	17960e0
verdict	request-changes

id	parent	path	side	line	col	end	sev	status	body
1		internal/app/app.go	R	42		44	blocker	open	cancel the timer on unmount\notherwise the worker leaks
2	1	internal/app/app.go	R	42		42	nit	resolved	fixed in d3ac32f
```

- `side` is `R` for added/context lines in the new file and `L` for deleted
  lines, matching GitHub's review comment model (`path`, `side`, `line`,
  `end`, `body`), so tools and agents already know the fields.
- `end` and `col` are optional: empty `end` is a single line, empty `col` is
  the whole line; a filled `end` is a block comment.
- `parent` points at the comment an entry replies to; every row is flat, so a
  thread is a set of rows and status stays one field away.
- `\n`, `\t`, and `\\` are escaped inside `body` so each record stays on one
  line and `rg`, `awk`, `cut`, and a tab splitter all work on it.
- `head` records the commit the comments were written against; a reader can
  flag anchors whose line has drifted.

The clipboard and export view uses the compact bracketed form instead, with the
location first so `rg` finds it by path and a review index at the front:

```text
[#1 internal/app/app.go:42:1-44:1 R] review{blocker;open;cancel the timer on unmount\notherwise the worker leaks}
[#2 -> 1 internal/app/app.go:42:1 R] review{nit;resolved;fixed in d3ac32f}
```

`R` is the new-file side, `L` the deleted side, `#1` is the review index, and
`-> 1` marks a reply. It carries the same escapes plus `\]` and `\}` for bodies.
The table is the storage shape; the bracket form is the display shape.

fsnotify reloads `.git/review.sit` when an agent or editor changes it, so both
sides can work on the same file; local edits autosave to the same path.

## Development

```sh
just format # gofmt ./cmd ./internal
just lint   # gofmt check + go vet
just test   # go test -race ./...
just bench  # go test -bench . -benchmem ./...
just build  # optimized binary at build/sit
```

Package layout:

- `cmd/`: entry point.
- `internal/cli/`: flags, pprof server, startup (stdlib only).
- `internal/app/`: shell, keymap (`keys.go`), git actions, review mode,
  command registry and palettes (`palette.go`), branch view (`branchview.go`),
  project tabs/home (`projects.go`), settings page (`settings.go`).
  `NewAsync` and `Start` defer repository loading until after the first frame.
- `internal/components/`: ranch components for panels, preview, footer, header
  tab pills, help, editors, palette, command line, settings, branch log,
  theme.
- `internal/state/`: shared `ranch.Store` state for layout/focus, changes,
  preview lines, cursor, comments.
- `internal/review/`: `.git/review.sit` model and formatting.
- `internal/config/`: global + repo config merge.
- `internal/projects/`: recent-project history.
- `internal/util/git/`: git runner with timeouts and prompt suppression.
- `internal/util/resolver/`: cross-platform config/state directory resolution.
- `internal/util/watch/`: fsnotify repository watcher.
- `internal/util/bm25/`: BM25 ranking index for the palettes.
- `internal/rentest/`: frame-settling wrapper for the ranch test harness.

Runtime dependencies: `github.com/bluespada/ranch`,
`github.com/bluespada/ranch-ui-kit` for themes and the provider,
`github.com/alecthomas/chroma/v2` for syntax highlighting, and
`github.com/fsnotify/fsnotify` for repository watching.

## License

MIT. See [LICENSE](LICENSE).
