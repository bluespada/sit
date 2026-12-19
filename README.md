# sit

A terminal UI for reviewing git changes, written in Go with
[ranch](https://github.com/bluespada/ranch).

![sit screenshot](assets/screenshot.png)

## Features

- Header bar with repository name, branch, short HEAD hash, and upstream sync
  state (ahead/behind).
- Resizable sidebar with a file tree of staged, unstaged, and untracked
  changes, plus branches and recent commits pinned to the bottom.
- Selectable action popup for discarding changes, plus a `?` keybind modal.
- Diff preview with Chroma syntax highlighting, per-file lexers in commit and
  branch diffs, word wrapping, and auto-hiding scrollbars.
- Commit flow with staged-change checks, checkout from the branches panel, and
  manual or automatic refresh.
- fsnotify watches the git directory and worktree so external git activity,
  commits included, shows up without pressing `r`.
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

## Keys

Files panel:

- `space` or `enter`: stage or unstage the selected file.
- `d`: open the discard menu (delete untracked file, unstage, discard unstaged
  or staged changes).
- `c`: commit staged changes (opens the commit input; `enter` commits, `esc`
  cancels).

Every panel:

- `j`/`k` or arrows: move selection.
- `g`/`G` or Home/End: jump to first or last row.
- `tab`/`shift+tab` or `1`/`2`/`3`: switch panels.
- `r`: refresh repository state.
- `[`/`]`: resize the sidebar.
- `J`/`K` or PgUp/PgDn: scroll the diff preview.
- `?`: open keybind help.
- `q`, `esc`, or `ctrl+c`: quit (or close the active popup).

Branches panel:

- `enter`: checkout the selected branch.

## Development

```sh
go test -race ./...
go vet ./...
```

Runtime dependencies: `github.com/bluespada/ranch`,
`github.com/alecthomas/chroma/v2` for syntax highlighting, and
`github.com/fsnotify/fsnotify` for repository watching.
