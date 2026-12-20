# sit

A terminal UI for reviewing git changes and code, written in Go with
[ranch](https://github.com/bluespada/ranch).

![sit screenshot](assets/screenshot.png)

## Features

- Header bar with repository name, branch, short HEAD hash, and upstream sync
  state (ahead/behind).
- Resizable sidebar with a file tree of staged, unstaged, and untracked
  changes, plus branches and recent commits pinned to the bottom.
- Multi-select in the files panel: mark files with `x` or a range with
  `shift+↑/↓`, then stage, unstage, discard, or preview the set in one action.
- Branch management (create, rename, merge, delete), fetch/pull/push, stash
  push/pop/drop, amend, and reflog undo.
- Hunk and line staging from the diff preview through `git apply --cached`.
- Merge conflict resolver: choose ours or theirs per block.
- Diff preview with Chroma syntax highlighting, per-file lexers in commit and
  branch diffs, word wrapping, and auto-hiding scrollbars.
- Commit flow with staged-change checks, checkout from the branches panel,
  commit log graph with filters, and manual or automatic refresh.
- Review mode: comment on diff lines or blocks, threads, severity and status,
  a blocking gate, clipboard export, and live `.git/review.sit` collaboration
  with agents and editors.
- fsnotify watches the git directory and worktree so external git activity,
  commits, and review edits show up without pressing `r`.
- Configurable theme colors and keybindings in `.git/sit.json`.
- Fails fast with a clear message when `git` is missing from `PATH`.

## Requirements

- Go 1.27 or newer to build.
- `git` on `PATH` at runtime.

## Build and run

```sh
go build -o sit ./cmd
./sit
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

Files panel:

- `space` or `enter`: stage or unstage the selected file, or every marked file
  when any are marked.
- `x`: mark or unmark the selected file.
- `shift+↑` / `shift+↓`: mark a range from the cursor.
- `d`: open the discard menu (delete untracked file, unstage, discard unstaged
  or staged changes), or discard/unstage the marked set.
- `c`: commit staged changes (opens the commit input; `enter` commits, `esc`
  cancels).
- `A`: amend the last commit, prefilled with its message.
- `v`: line staging mode (see below).

Every panel:

- `j`/`k` or arrows: move selection.
- `g`/`G` or Home/End: jump to first or last row.
- `tab`/`shift+tab` or `1`/`2`/`3`: switch panels.
- `r`: refresh repository state.
- `[`/`]`: resize the sidebar.
- `J`/`K` or PgUp/PgDn: scroll the diff preview.
- `R`: enter review mode (see below).
- `?`: open keybind help.
- `q` or `ctrl+c`: quit.
- `esc`: cancel the commit input, clear marks, or dismiss a notice (and close
  the active popup).

Branches panel:

- `enter`: checkout the selected branch.
- `b`: branch menu: create, rename, merge, delete.

Repository:

- `f` / `p` / `P`: fetch / push / pull.
- `s`: stash menu: push with a message, pop, or drop any listed stash.
- `m`: resolve merge conflicts, ours or theirs per block.
- `u`: undo the last action by resetting to the previous reflog entry.
- `/`: filter commits by hash or subject substring.

Line staging mode (`v`):

- `j`/`k` or arrows: move the line cursor.
- `v`: start or end a range selection.
- `x`: pick or unpick the cursor line.
- `space`: apply the picked lines, or the whole hunk when nothing is picked.
  Staged diffs unstage with a reverse apply.
- `esc`: leave line mode.

Review mode (`R`):

- `j`/`k`, `v`: move the line cursor and select a block.
- `c`: add a comment on the cursor line or selected block.
- `t`: cycle severity (`blocker`, `major`, `minor`, `nit`).
- `r`: cycle status (`open`, `resolved`, `wontfix`).
- `n` / `p`: jump to the next or previous comment.
- `V`: cycle the review verdict.
- `i`: review summary.
- `e`: export the unified diff with inline comments.
- `y`: copy the review in bracket form to the clipboard (OSC 52).
- `w`: save `.git/review.sit` (comments also autosave on change).
- `esc`: leave review mode.

While any `blocker` comment is open, staging that file and committing are
refused until it is resolved or marked `wontfix`.

## Config

`.git/sit.json` is read at startup when present:

```json
{
  "theme": {
    "added_bg": "#1F3A2D",
    "removed_bg": "#3A2126",
    "selected_bg": "#2A2D3A"
  },
  "keys": {
    "stage": "enter"
  }
}
```

Theme keys: `default_fg`, `header_dim`, `hunk`, `hash`, `added`, `removed`,
`added_bg`, `removed_bg`, `cursor_bg`, `picked_bg`, `selected_bg`,
`footer_bg`, `hint`, `header_bg`, `help_bg`.

Key overrides replace an action's default keys. Actions: `down`, `up`, `top`,
`bottom`, `panel_next`, `panel_prev`, `focus_files`, `focus_branches`,
`focus_commits`, `stage`, `commit`, `enter`, `escape`, `quit`, `refresh`,
`discard`, `mark`, `branch_menu`, `fetch`, `push`, `pull`, `stash`,
`line_mode`, `review_mode`, `amend`, `undo`, `conflicts`, `filter`,
`sidebar_shrink`, `sidebar_grow`, `help`, `preview_down`, `preview_up`,
`range_down`, `range_up`. Key specs use a single rune or a name (`enter`,
`esc`, `tab`, `space`, `up`, `down`, `left`, `right`, `home`, `end`, `pgup`,
`pgdown`, `backspace`, `delete`), optionally prefixed with `shift+`, `ctrl+`,
or `alt+`.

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
`-> 1` marks a reply. It carries the same escapes plus `\]` and `\}` for bodies,
which is why the table is the storage shape and the bracket form the render
shape.

fsnotify reloads `.git/review.sit` when an agent or editor changes it, so both
sides can work on the same file; local edits autosave to the same path.

## Development

```sh
go test -race ./...
go vet ./...
```

Runtime dependencies: `github.com/bluespada/ranch`,
`github.com/alecthomas/chroma/v2` for syntax highlighting, and
`github.com/fsnotify/fsnotify` for repository watching.

## License

MIT. See [LICENSE](LICENSE).
