package git

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestGitEnvShouldDisableOptionalLocks(t *testing.T) {
	found := false
	for _, entry := range gitEnv() {
		if entry == "GIT_OPTIONAL_LOCKS=0" {
			found = true
		}
	}
	if !found {
		t.Fatal("gitEnv must set GIT_OPTIONAL_LOCKS=0 so status polling does not touch .git")
	}
}

func TestGitEnvShouldDisableTerminalPrompt(t *testing.T) {
	found := false
	for _, entry := range gitEnv() {
		if entry == "GIT_TERMINAL_PROMPT=0" {
			found = true
		}
	}
	if !found {
		t.Fatal("gitEnv must set GIT_TERMINAL_PROMPT=0 so git never blocks on a prompt")
	}
}

func TestRunGitShouldTimeOut(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	start := time.Now()
	_, err := runGitInputTimeout(t.TempDir(), "", 100*time.Millisecond, "-c", "alias.hang=!sleep 5", "hang")
	if err == nil || !strings.Contains(err.Error(), "timed out") {
		t.Fatalf("err = %v, want timeout", err)
	}
	if time.Since(start) > 3*time.Second {
		t.Fatalf("timed out slowly: %v", time.Since(start))
	}
}

func TestStatusShouldNotModifyGitDir(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	dir := t.TempDir()
	run := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %s: %v: %s", strings.Join(args, " "), err, out)
		}
	}
	run("init", "-q")
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("one\n"), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	run("add", "a.txt")
	run("-c", "user.email=a@b", "-c", "user.name=a", "commit", "-qm", "init")
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("two\n"), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	runner, err := Open(dir)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	gitDir := filepath.Join(dir, ".git")
	before, err := os.Stat(gitDir)
	if err != nil {
		t.Fatalf("stat .git: %v", err)
	}
	time.Sleep(10 * time.Millisecond)

	if _, err := runner.Status(); err != nil {
		t.Fatalf("Status: %v", err)
	}

	after, err := os.Stat(gitDir)
	if err != nil {
		t.Fatalf("stat .git: %v", err)
	}
	if !before.ModTime().Equal(after.ModTime()) {
		t.Fatalf(".git mtime changed from %v to %v; status took a lock", before.ModTime(), after.ModTime())
	}
}

func TestApplyCachedShouldSendPatchOnStdin(t *testing.T) {
	var gotArgs []string
	var gotInput string
	runner := &Runner{root: "/repo", runInput: func(input string, args ...string) (string, error) {
		gotInput = input
		gotArgs = append([]string(nil), args...)
		return "", nil
	}}

	if err := runner.ApplyCached("patch body", false); err != nil {
		t.Fatalf("ApplyCached: %v", err)
	}

	want := "apply --cached --whitespace=nowarn -"
	if strings.Join(gotArgs, " ") != want || gotInput != "patch body" {
		t.Fatalf("args=%q input=%q, want %q and patch body", gotArgs, gotInput, want)
	}
}

func TestApplyWorktreeShouldSendReversePatchOnStdin(t *testing.T) {
	var gotArgs []string
	var gotInput string
	runner := &Runner{root: "/repo", runInput: func(input string, args ...string) (string, error) {
		gotInput = input
		gotArgs = append([]string(nil), args...)
		return "", nil
	}}

	if err := runner.ApplyWorktree("patch body", true); err != nil {
		t.Fatalf("ApplyWorktree: %v", err)
	}

	want := "apply --whitespace=nowarn --reverse -"
	if strings.Join(gotArgs, " ") != want || gotInput != "patch body" {
		t.Fatalf("args=%q input=%q, want %q and patch body", gotArgs, gotInput, want)
	}
}

func TestApplyCachedShouldPassReverseFlag(t *testing.T) {
	var gotArgs []string
	runner := &Runner{root: "/repo", runInput: func(input string, args ...string) (string, error) {
		gotArgs = append([]string(nil), args...)
		return "", nil
	}}

	if err := runner.ApplyCached("patch", true); err != nil {
		t.Fatalf("ApplyCached: %v", err)
	}

	if strings.Join(gotArgs, " ") != "apply --cached --whitespace=nowarn --reverse -" {
		t.Fatalf("args = %q, want reverse flag", gotArgs)
	}
}

func TestStashPushShouldOnlyPassMessageWhenSet(t *testing.T) {
	runner, args := recordingRunner("")

	if err := runner.StashPush("wip"); err != nil {
		t.Fatalf("StashPush: %v", err)
	}
	if strings.Join(*args, " ") != "stash push -m wip" {
		t.Fatalf("args = %q, want stash push -m wip", *args)
	}
	if err := runner.StashPush(""); err != nil {
		t.Fatalf("StashPush empty: %v", err)
	}
	if strings.Join(*args, " ") != "stash push" {
		t.Fatalf("args = %q, want stash push", *args)
	}
}

func TestOpsShouldPassExpectedArgs(t *testing.T) {
	cases := []struct {
		name string
		run  func(*Runner) error
		want string
	}{
		{"create", func(r *Runner) error { return r.CreateBranch("feat") }, "switch -c feat"},
		{"create-at", func(r *Runner) error { return r.CreateBranchAt("feat", "abc1234") }, "switch -c feat abc1234"},
		{"rename", func(r *Runner) error { return r.RenameBranch("old", "new") }, "branch -m old new"},
		{"delete", func(r *Runner) error { return r.DeleteBranch("dev") }, "branch -D dev"},
		{"merge", func(r *Runner) error { return r.Merge("dev") }, "merge --no-edit dev"},
		{"fetch", func(r *Runner) error { return r.Fetch() }, "fetch"},
		{"pull", func(r *Runner) error { return r.Pull() }, "pull"},
		{"push", func(r *Runner) error { return r.Push() }, "push"},
		{"reset", func(r *Runner) error { return r.ResetSoft("old0000") }, "reset --soft old0000"},
		{"parent", func(r *Runner) error { _, err := r.CommitParent("abc"); return err }, "rev-parse --verify abc^"},
		{"revert", func(r *Runner) error { return r.Revert("abc") }, "revert --no-edit abc"},
		{"reset-mixed", func(r *Runner) error { return r.Reset("abc", "mixed") }, "reset --mixed abc"},
		{"reset-hard", func(r *Runner) error { return r.Reset("abc", "hard") }, "reset --hard abc"},
		{"stash-apply", func(r *Runner) error { return r.StashApply("stash@{0}") }, "stash apply stash@{0}"},
		{"stash-show", func(r *Runner) error { _, err := r.StashShow("stash@{0}"); return err }, "stash show -p stash@{0}"},
		{"push-upstream", func(r *Runner) error { return r.PushUpstream("main") }, "push -u origin main"},
		{"amend", func(r *Runner) error { return r.AmendCommit("msg") }, "commit --amend -m msg"},
		{"stashpop", func(r *Runner) error { return r.StashPop("stash@{0}") }, "stash pop stash@{0}"},
		{"stashdrop", func(r *Runner) error { return r.StashDrop("stash@{0}") }, "stash drop stash@{0}"},
		{"worktree-add-new", func(r *Runner) error { return r.WorktreeAdd("/wt", "feat", true, "") }, "worktree add -b feat /wt HEAD"},
		{"worktree-add-at", func(r *Runner) error { return r.WorktreeAdd("/wt", "feat", true, "abc1234") }, "worktree add -b feat /wt abc1234"},
		{"worktree-add-existing", func(r *Runner) error { return r.WorktreeAdd("/wt", "feat", false, "") }, "worktree add /wt feat"},
		{"worktree-remove", func(r *Runner) error { return r.WorktreeRemove("/wt", false) }, "worktree remove /wt"},
		{"worktree-remove-force", func(r *Runner) error { return r.WorktreeRemove("/wt", true) }, "worktree remove --force /wt"},
		{"worktree-prune", func(r *Runner) error { return r.WorktreePrune() }, "worktree prune"},
	}
	for _, tc := range cases {
		runner, args := recordingRunner("")
		if err := tc.run(runner); err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if got := strings.Join(*args, " "); got != tc.want {
			t.Fatalf("%s args = %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestBranchesShouldReadForEachRefWithDates(t *testing.T) {
	runner, args := recordingRunner("main\x001700000000\x00*\ndev\x001700000100\x00 \n")

	got, err := runner.Branches()

	if err != nil {
		t.Fatalf("Branches: %v", err)
	}
	if len(got) != 2 || got[0].Name != "main" || !got[0].Current || got[0].When != 1700000000 {
		t.Fatalf("branches = %+v", got)
	}
	want := "for-each-ref --sort=-committerdate --format=%(refname:short)%00%(committerdate:unix)%00%(HEAD) refs/heads"
	if strings.Join(*args, " ") != want {
		t.Fatalf("args = %q, want %q", strings.Join(*args, " "), want)
	}
}

func TestParseWorktreesShouldReadPorcelainBlocks(t *testing.T) {
	out := "worktree /repo\nHEAD abc1234\nbranch refs/heads/main\n\n" +
		"worktree /repo/.worktree/feat\nHEAD def5678\nbranch refs/heads/feat\nlocked\nprunable\n\n" +
		"worktree /repo/detached\nHEAD 1234567\ndetached\n"

	got := parseWorktrees(out)

	if len(got) != 3 {
		t.Fatalf("worktrees = %d, want 3: %+v", len(got), got)
	}
	if got[0].Path != "/repo" || got[0].Branch != "main" || got[0].Head != "abc1234" {
		t.Fatalf("first = %+v", got[0])
	}
	if got[1].Path != "/repo/.worktree/feat" || got[1].Branch != "feat" || !got[1].Locked || !got[1].Prunable {
		t.Fatalf("second = %+v", got[1])
	}
	if got[2].Path != "/repo/detached" || !got[2].Detached || got[2].Branch != "" {
		t.Fatalf("third = %+v", got[2])
	}
}

func TestConflictsShouldSplitNulSeparatedPaths(t *testing.T) {
	runner, _ := recordingRunner("a.go\x00b.go\x00")

	got, err := runner.Conflicts()

	if err != nil {
		t.Fatalf("Conflicts: %v", err)
	}
	if len(got) != 2 || got[0] != "a.go" || got[1] != "b.go" {
		t.Fatalf("conflicts = %q, want a.go b.go", got)
	}
}

func TestParseStashesShouldSplitRefAndMessage(t *testing.T) {
	got := parseStashes("stash@{0}\x00WIP: first\nstash@{1}\x00WIP: second\n")

	if len(got) != 2 || got[0].Ref != "stash@{0}" || got[0].Message != "WIP: first" || got[1].Ref != "stash@{1}" {
		t.Fatalf("stashes = %+v", got)
	}
}

func TestParseReflogShouldSplitHashAndSubject(t *testing.T) {
	got := parseReflog("abc1234\x00commit: thing\ndef5678\x00checkout: moving\n")

	if len(got) != 2 || got[0].Hash != "abc1234" || got[0].Subject != "commit: thing" || got[1].Hash != "def5678" {
		t.Fatalf("reflog = %+v", got)
	}
}

func TestParseGraphLogShouldSplitGraphHashSubjectAndRefs(t *testing.T) {
	out := "* abc1234\x00Fix parser\x00HEAD -> main, origin/main\x00parent1\n" +
		"| * def5678\x00Add tests\x00\x00parent1 parent2\n" +
		"|/\n"

	got := parseGraphLog(out)

	if len(got) != 2 {
		t.Fatalf("commits = %d, want 2", len(got))
	}
	if got[0].Hash != "abc1234" || got[0].Subject != "Fix parser (HEAD -> main, origin/main)" || got[0].Graph != "* " || got[0].Merge {
		t.Fatalf("first = %+v", got[0])
	}
	if got[1].Hash != "def5678" || got[1].Subject != "Add tests" || got[1].Graph != "| * " || !got[1].Merge {
		t.Fatalf("second = %+v", got[1])
	}
}

func TestLogGraphShouldRequestGraphFormat(t *testing.T) {
	runner, args := recordingRunner("")

	if _, err := runner.LogGraph(10); err != nil {
		t.Fatalf("LogGraph: %v", err)
	}

	got := strings.Join(*args, " ")
	if !strings.Contains(got, "--graph") || !strings.Contains(got, "--format=%h%x00%s%x00%D%x00%p") || !strings.Contains(got, "-n 10") {
		t.Fatalf("args = %q, want graph format with limit", got)
	}
}

func TestReflogShouldRequestLimit(t *testing.T) {
	runner, args := recordingRunner("")

	if _, err := runner.Reflog(2); err != nil {
		t.Fatalf("Reflog: %v", err)
	}

	if got := strings.Join(*args, " "); got != "reflog -n 2 --format=%h%x00%gs" {
		t.Fatalf("args = %q", got)
	}
}
