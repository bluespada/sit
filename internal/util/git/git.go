package git

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

var ErrNotInstalled = errors.New("git binary not found in PATH")

var ErrUnsupportedImage = errors.New("unsupported image format")

const branchLogLimit = 20

type Change struct {
	Path   string
	Code   byte
	Staged bool
}

type Status struct {
	Branch   string
	Upstream string
	Ahead    int
	Behind   int
	Detached bool
	Unborn   bool
	Changes  []Change
}

type Branch struct {
	Name     string
	Current  bool
	When     int64
	Worktree string
}

type Worktree struct {
	Path     string
	Head     string
	Branch   string
	Bare     bool
	Detached bool
	Locked   bool
	Prunable bool
}

type Commit struct {
	Hash    string
	Subject string
	Graph   string
	Merge   bool
	Parents []string
}

type Stash struct {
	Ref     string
	Message string
}

type ReflogEntry struct {
	Hash    string
	Subject string
}

func CheckAvailable() error {
	if _, err := exec.LookPath("git"); err != nil {
		return fmt.Errorf("%w: install git and make sure it is on PATH", ErrNotInstalled)
	}
	return nil
}

type runFunc func(dir string, args ...string) (string, error)

type Runner struct {
	root     string
	run      func(args ...string) (string, error)
	runInput func(input string, args ...string) (string, error)
	runSlow  func(args ...string) (string, error)
}

func (r *Runner) Root() string { return r.root }

func (r *Runner) GitDir() (string, error) {
	out, err := r.run("rev-parse", "--absolute-git-dir")
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(out), nil
}

func Open(dir string) (*Runner, error) {
	if err := CheckAvailable(); err != nil {
		return nil, err
	}
	return open(dir, runGit)
}

func open(dir string, run runFunc) (*Runner, error) {
	out, err := run(dir, "rev-parse", "--show-toplevel")
	if err != nil {
		return nil, fmt.Errorf("not a git repository: %w", err)
	}
	root := strings.TrimSpace(out)
	if root == "" {
		return nil, errors.New("git rev-parse returned no repository root")
	}
	return &Runner{
		root: root,
		run: func(args ...string) (string, error) {
			return run(root, args...)
		},
		runInput: func(input string, args ...string) (string, error) {
			return runGitInput(root, input, args...)
		},
		runSlow: func(args ...string) (string, error) {
			return runGitInputTimeout(root, "", gitSlowTimeout, args...)
		},
	}, nil
}

func (r *Runner) slow(args ...string) (string, error) {
	if r.runSlow != nil {
		return r.runSlow(args...)
	}
	return r.run(args...)
}

func runGit(dir string, args ...string) (string, error) {
	return runGitInput(dir, "", args...)
}

func gitEnv() []string {
	return append(os.Environ(), "GIT_OPTIONAL_LOCKS=0", "GIT_TERMINAL_PROMPT=0")
}

const (
	gitTimeout     = 30 * time.Second
	gitSlowTimeout = 10 * time.Minute
)

func runGitInput(dir, input string, args ...string) (string, error) {
	return runGitInputTimeout(dir, input, gitTimeout, args...)
}

func runGitInputTimeout(dir, input string, timeout time.Duration, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = dir
	cmd.Env = gitEnv()
	cmd.WaitDelay = 2 * time.Second
	if input != "" {
		cmd.Stdin = strings.NewReader(input)
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		if ctx.Err() == context.DeadlineExceeded {
			return "", fmt.Errorf("git %s: timed out after %s", strings.Join(args, " "), timeout)
		}
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return "", fmt.Errorf("git %s: %s", strings.Join(args, " "), msg)
	}
	return stdout.String(), nil
}

func (r *Runner) Status() (Status, error) {
	out, err := r.run("status", "--porcelain=v1", "--branch", "-z", "--untracked-files=all")
	if err != nil {
		return Status{}, err
	}
	return parseStatus(out), nil
}

func (r *Runner) Head() (string, error) {
	out, err := r.run("rev-parse", "--short", "HEAD")
	if err != nil {
		return "", nil
	}
	return strings.TrimSpace(out), nil
}

func (r *Runner) Branches() ([]Branch, error) {
	out, err := r.run("for-each-ref", "--sort=-committerdate", "--format=%(refname:short)%00%(committerdate:unix)%00%(HEAD)", "refs/heads")
	if err != nil {
		return nil, err
	}
	return parseBranches(out), nil
}

func (r *Runner) Worktrees() ([]Worktree, error) {
	out, err := r.run("worktree", "list", "--porcelain")
	if err != nil {
		return nil, err
	}
	return parseWorktrees(out), nil
}

func (r *Runner) WorktreeAdd(path, branch string, create bool, base string) error {
	if create {
		if base == "" {
			base = "HEAD"
		}
		_, err := r.run("worktree", "add", "-b", branch, path, base)
		return err
	}
	_, err := r.run("worktree", "add", path, branch)
	return err
}

func (r *Runner) WorktreeRemove(path string, force bool) error {
	args := []string{"worktree", "remove"}
	if force {
		args = append(args, "--force")
	}
	args = append(args, path)
	_, err := r.run(args...)
	return err
}

func (r *Runner) WorktreePrune() error {
	_, err := r.run("worktree", "prune")
	return err
}

func (r *Runner) Log(limit int) ([]Commit, error) {
	out, err := r.run("log", "--format=%h%x00%s", "-n", strconv.Itoa(limit))
	if err != nil {
		if _, headErr := r.run("rev-parse", "--verify", "--quiet", "HEAD"); headErr != nil {
			return nil, nil
		}
		return nil, err
	}
	return parseLog(out), nil
}

func (r *Runner) Diff(c Change) (string, error) {
	if c.Code == '?' {
		return r.untrackedDiff(c.Path)
	}
	if c.Staged {
		return r.run("diff", "--cached", "--", c.Path)
	}
	return r.run("diff", "--", c.Path)
}

func isBinary(data []byte) bool {
	if bytes.IndexByte(data, 0) >= 0 || !utf8.Valid(data) {
		return true
	}
	mime := http.DetectContentType(data)
	return !strings.HasPrefix(mime, "text/") && mime != "application/json" && mime != "application/xml" && mime != "application/javascript"
}

func (r *Runner) untrackedDiff(path string) (string, error) {
	data, err := os.ReadFile(filepath.Join(r.root, path))
	if err != nil {
		return "", err
	}
	if isBinary(data) {
		return "Binary files /dev/null and b/" + path + " differ\n", nil
	}
	text := strings.TrimSuffix(string(data), "\n")
	var lines []string
	if text != "" {
		lines = strings.Split(text, "\n")
	}
	var b strings.Builder
	b.WriteString("diff --git a/" + path + " b/" + path + "\n")
	b.WriteString("new file mode 100644\n")
	b.WriteString("--- /dev/null\n")
	b.WriteString("+++ b/" + path + "\n")
	fmt.Fprintf(&b, "@@ -0,0 +1,%d @@\n", len(lines))
	for _, line := range lines {
		b.WriteString("+")
		b.WriteString(line)
		b.WriteString("\n")
	}
	return b.String(), nil
}

func (r *Runner) Show(hash string) (string, error) {
	return r.run("show", "--no-color", hash)
}

func (r *Runner) BranchLog(name string) (string, error) {
	return r.run("log", "--no-color", "--oneline", "-n", strconv.Itoa(branchLogLimit), name)
}

type LogEntry struct {
	Hash    string
	Parents []string
	Refs    string
	Author  string
	Date    string
	Subject string
}

func (r *Runner) BranchLogEntries(name string) ([]LogEntry, error) {
	out, err := r.run("log", "--format=%H%x1f%P%x1f%D%x1f%an%x1f%ad%x1f%s", "--date=format:%Y-%m-%d %H:%M", "-n", strconv.Itoa(branchLogLimit), name)
	if err != nil {
		return nil, err
	}
	entries := make([]LogEntry, 0, 32)
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		parts := strings.Split(line, "\x1f")
		if len(parts) < 6 {
			continue
		}
		entry := LogEntry{
			Hash:    parts[0],
			Refs:    parts[2],
			Author:  parts[3],
			Date:    parts[4],
			Subject: parts[5],
		}
		if fields := strings.Fields(parts[1]); len(fields) > 0 {
			entry.Parents = fields
		}
		entries = append(entries, entry)
	}
	return entries, nil
}

func (r *Runner) Stage(path string) error {
	_, err := r.run("add", "--", path)
	return err
}

func (r *Runner) Unstage(path string) error {
	if _, err := r.run("restore", "--staged", "--", path); err != nil {
		if _, rmErr := r.run("rm", "--cached", "--quiet", "--", path); rmErr != nil {
			return err
		}
	}
	return nil
}

func (r *Runner) Commit(message string) error {
	_, err := r.run("commit", "-m", message)
	return err
}

func (r *Runner) ReadImage(path string) (string, error) {
	data, err := os.ReadFile(filepath.Join(r.root, path))
	if err != nil {
		return "", err
	}
	switch http.DetectContentType(data) {
	case "image/png", "image/jpeg", "image/gif", "image/webp":
	default:
		return "", ErrUnsupportedImage
	}
	return base64.StdEncoding.EncodeToString(data), nil
}

func (r *Runner) DiscardWorktree(path string) error {
	_, err := r.run("checkout", "--", path)
	return err
}

func (r *Runner) DiscardAll(path string) error {
	if _, err := r.run("restore", "--source=HEAD", "--staged", "--worktree", "--", path); err != nil {
		if _, rmErr := r.run("rm", "--cached", "--quiet", "--", path); rmErr != nil {
			return err
		}
		if err := os.Remove(filepath.Join(r.root, path)); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	return nil
}

func (r *Runner) DiscardUntracked(path string) error {
	err := os.Remove(filepath.Join(r.root, path))
	if os.IsNotExist(err) {
		return nil
	}
	return err
}

func (r *Runner) Checkout(name string) error {
	_, err := r.run("switch", name)
	return err
}

func (r *Runner) CreateBranch(name string) error {
	_, err := r.run("switch", "-c", name)
	return err
}

func (r *Runner) CreateBranchAt(name, base string) error {
	_, err := r.run("switch", "-c", name, base)
	return err
}

func (r *Runner) RenameBranch(old, name string) error {
	_, err := r.run("branch", "-m", old, name)
	return err
}

func (r *Runner) DeleteBranch(name string) error {
	_, err := r.run("branch", "-D", name)
	return err
}

func (r *Runner) Merge(name string) error {
	_, err := r.run("merge", "--no-edit", name)
	return err
}

func (r *Runner) Fetch() error {
	_, err := r.slow("fetch")
	return err
}

func (r *Runner) Pull() error {
	_, err := r.slow("pull")
	return err
}

func (r *Runner) PullArgs(args ...string) error {
	_, err := r.slow(append([]string{"pull"}, args...)...)
	return err
}

func (r *Runner) Push() error {
	_, err := r.slow("push")
	return err
}

func (r *Runner) PushArgs(args ...string) error {
	_, err := r.slow(append([]string{"push"}, args...)...)
	return err
}

func (r *Runner) StashList() ([]Stash, error) {
	out, err := r.run("stash", "list", "--format=%gd%x00%gs")
	if err != nil {
		return nil, err
	}
	return parseStashes(out), nil
}

func (r *Runner) StashPush(message string) error {
	args := []string{"stash", "push"}
	if message != "" {
		args = append(args, "-m", message)
	}
	_, err := r.run(args...)
	return err
}

func (r *Runner) StashPop(ref string) error {
	_, err := r.run("stash", "pop", ref)
	return err
}

func (r *Runner) StashDrop(ref string) error {
	_, err := r.run("stash", "drop", ref)
	return err
}

func (r *Runner) StashApply(ref string) error {
	_, err := r.run("stash", "apply", ref)
	return err
}

func (r *Runner) StashShow(ref string) (string, error) {
	return r.run("stash", "show", "-p", ref)
}

func (r *Runner) PushUpstream(branch string) error {
	_, err := r.slow("push", "-u", "origin", branch)
	return err
}

func (r *Runner) Revert(hash string) error {
	_, err := r.run("revert", "--no-edit", hash)
	return err
}

func (r *Runner) Reset(hash, mode string) error {
	switch mode {
	case "soft", "mixed", "hard":
	default:
		return fmt.Errorf("invalid reset mode %q", mode)
	}
	_, err := r.run("reset", "--"+mode, hash)
	return err
}

func (r *Runner) LastCommitMessage() (string, error) {
	out, err := r.run("log", "-1", "--format=%B")
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(out), nil
}

func (r *Runner) AmendCommit(message string) error {
	_, err := r.run("commit", "--amend", "-m", message)
	return err
}

func (r *Runner) ApplyCached(patch string, reverse bool) error {
	args := []string{"apply", "--cached", "--whitespace=nowarn"}
	if reverse {
		args = append(args, "--reverse")
	}
	args = append(args, "-")
	if r.runInput != nil {
		_, err := r.runInput(patch, args...)
		return err
	}
	_, err := runGitInput(r.root, patch, args...)
	return err
}

func (r *Runner) ApplyWorktree(patch string, reverse bool) error {
	args := []string{"apply", "--whitespace=nowarn"}
	if reverse {
		args = append(args, "--reverse")
	}
	args = append(args, "-")
	if r.runInput != nil {
		_, err := r.runInput(patch, args...)
		return err
	}
	_, err := runGitInput(r.root, patch, args...)
	return err
}

func (r *Runner) Conflicts() ([]string, error) {
	out, err := r.run("diff", "--name-only", "--diff-filter=U", "-z")
	if err != nil {
		return nil, err
	}
	var paths []string
	for _, part := range strings.Split(out, "\x00") {
		if part != "" {
			paths = append(paths, part)
		}
	}
	return paths, nil
}

func (r *Runner) Reflog(limit int) ([]ReflogEntry, error) {
	out, err := r.run("reflog", "-n", strconv.Itoa(limit), "--format=%h%x00%gs")
	if err != nil {
		return nil, err
	}
	return parseReflog(out), nil
}

func (r *Runner) ResetSoft(hash string) error {
	return r.Reset(hash, "soft")
}

func (r *Runner) CommitParent(hash string) (string, error) {
	out, err := r.run("rev-parse", "--verify", hash+"^")
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(out), nil
}

func (r *Runner) LogGraph(limit int) ([]Commit, error) {
	out, err := r.run("log", "--graph", "--format=%h%x00%s%x00%D%x00%p", "-n", strconv.Itoa(limit))
	if err != nil {
		if _, headErr := r.run("rev-parse", "--verify", "--quiet", "HEAD"); headErr != nil {
			return nil, nil
		}
		return nil, err
	}
	return parseGraphLog(out), nil
}

func parseStatus(out string) Status {
	var st Status
	tokens := strings.Split(out, "\x00")
	i := 0
	if len(tokens) > 0 && strings.HasPrefix(tokens[0], "## ") {
		parseHeader(strings.TrimPrefix(tokens[0], "## "), &st)
		i = 1
	}
	for ; i < len(tokens); i++ {
		rec := tokens[i]
		if len(rec) < 4 {
			continue
		}
		x, y := rec[0], rec[1]
		path := rec[3:]
		if x == 'R' || x == 'C' || y == 'R' || y == 'C' {
			i++
		}
		if x == '!' && y == '!' {
			continue
		}
		if x == '?' && y == '?' {
			st.Changes = append(st.Changes, Change{Path: path, Code: '?', Staged: false})
			continue
		}
		if x != ' ' {
			st.Changes = append(st.Changes, Change{Path: path, Code: x, Staged: true})
		}
		if y != ' ' {
			st.Changes = append(st.Changes, Change{Path: path, Code: y, Staged: false})
		}
	}
	return st
}

func parseHeader(h string, st *Status) {
	if h == "HEAD (no branch)" {
		st.Detached = true
		return
	}
	if rest, ok := strings.CutPrefix(h, "No commits yet on "); ok {
		st.Unborn = true
		st.Branch = rest
		return
	}
	if rest, ok := strings.CutPrefix(h, "Initial commit on "); ok {
		st.Unborn = true
		st.Branch = rest
		return
	}
	local := h
	if idx := strings.Index(h, " ["); idx >= 0 {
		parseCounts(strings.TrimSuffix(h[idx+2:], "]"), st)
		local = h[:idx]
	}
	if left, right, ok := strings.Cut(local, "..."); ok {
		st.Branch = left
		st.Upstream = right
		return
	}
	st.Branch = local
}

func parseCounts(counts string, st *Status) {
	for _, part := range strings.Split(counts, ",") {
		part = strings.TrimSpace(part)
		switch {
		case strings.HasPrefix(part, "ahead "):
			st.Ahead, _ = strconv.Atoi(strings.TrimPrefix(part, "ahead "))
		case strings.HasPrefix(part, "behind "):
			st.Behind, _ = strconv.Atoi(strings.TrimPrefix(part, "behind "))
		}
	}
}

func parseBranches(out string) []Branch {
	var branches []Branch
	for _, line := range strings.Split(out, "\n") {
		if line == "" {
			continue
		}
		parts := strings.Split(line, "\x00")
		if len(parts) < 3 || parts[0] == "" {
			continue
		}
		when, _ := strconv.ParseInt(parts[1], 10, 64)
		branches = append(branches, Branch{
			Name:    parts[0],
			When:    when,
			Current: strings.TrimSpace(parts[2]) == "*",
		})
	}
	return branches
}

func parseWorktrees(out string) []Worktree {
	var list []Worktree
	var cur *Worktree
	flush := func() {
		if cur != nil {
			list = append(list, *cur)
			cur = nil
		}
	}
	for _, line := range strings.Split(out, "\n") {
		if line == "" {
			flush()
			continue
		}
		key, value, _ := strings.Cut(line, " ")
		if key == "worktree" {
			flush()
			cur = &Worktree{Path: value}
			continue
		}
		if cur == nil {
			continue
		}
		switch key {
		case "HEAD":
			cur.Head = value
		case "branch":
			cur.Branch = strings.TrimPrefix(value, "refs/heads/")
		case "bare":
			cur.Bare = true
		case "detached":
			cur.Detached = true
		case "locked":
			cur.Locked = true
		case "prunable":
			cur.Prunable = true
		}
	}
	flush()
	return list
}

func parseLog(out string) []Commit {
	var commits []Commit
	for _, line := range strings.Split(out, "\n") {
		if line == "" {
			continue
		}
		hash, subject, _ := strings.Cut(line, "\x00")
		commits = append(commits, Commit{Hash: hash, Subject: subject})
	}
	return commits
}

func parseStashes(out string) []Stash {
	var stashes []Stash
	for _, line := range strings.Split(out, "\n") {
		if line == "" {
			continue
		}
		ref, message, ok := strings.Cut(line, "\x00")
		if !ok {
			continue
		}
		stashes = append(stashes, Stash{Ref: ref, Message: message})
	}
	return stashes
}

func parseReflog(out string) []ReflogEntry {
	var entries []ReflogEntry
	for _, line := range strings.Split(out, "\n") {
		if line == "" {
			continue
		}
		hash, subject, _ := strings.Cut(line, "\x00")
		entries = append(entries, ReflogEntry{Hash: hash, Subject: subject})
	}
	return entries
}

func parseGraphLog(out string) []Commit {
	var commits []Commit
	for _, line := range strings.Split(out, "\n") {
		start := strings.IndexAny(line, "0123456789abcdef")
		if start < 0 {
			continue
		}
		graph := line[:start]
		parts := strings.SplitN(line[start:], "\x00", 4)
		if len(parts) < 2 {
			continue
		}
		subject := parts[1]
		if len(parts) >= 3 && parts[2] != "" {
			subject = subject + " (" + parts[2] + ")"
		}
		var parents []string
		if len(parts) == 4 {
			parents = strings.Fields(parts[3])
		}
		commits = append(commits, Commit{Hash: parts[0], Subject: subject, Graph: graph, Merge: len(parents) > 1, Parents: parents})
	}
	return commits
}
