package git

import (
	"errors"
	"os"
	"strings"
	"testing"
)

func TestStatusShouldListUntrackedFilesIndividually(t *testing.T) {
	runner, args := recordingRunner("## main\x00")

	if _, err := runner.Status(); err != nil {
		t.Fatalf("Status: %v", err)
	}

	found := false
	for _, arg := range *args {
		if arg == "--untracked-files=all" {
			found = true
		}
	}
	if !found {
		t.Fatalf("args = %q, want --untracked-files=all", *args)
	}
}

func TestParseStatusShouldReportBranchUpstreamAndCounts(t *testing.T) {
	out := "## main...origin/main [ahead 1, behind 2]\x00M  a.go\x00"

	got := parseStatus(out)

	if got.Branch != "main" || got.Upstream != "origin/main" {
		t.Fatalf("branch/upstream = %q/%q, want main/origin/main", got.Branch, got.Upstream)
	}
	if got.Ahead != 1 || got.Behind != 2 {
		t.Fatalf("ahead/behind = %d/%d, want 1/2", got.Ahead, got.Behind)
	}
}

func TestParseStatusShouldReportDetachedHead(t *testing.T) {
	out := "## HEAD (no branch)\x00"

	got := parseStatus(out)

	if !got.Detached || got.Branch != "" {
		t.Fatalf("detached/branch = %v/%q, want true/empty", got.Detached, got.Branch)
	}
}

func TestParseStatusShouldReportUnbornBranch(t *testing.T) {
	out := "## No commits yet on main\x00?? a.go\x00"

	got := parseStatus(out)

	if !got.Unborn || got.Branch != "main" {
		t.Fatalf("unborn/branch = %v/%q, want true/main", got.Unborn, got.Branch)
	}
}

func TestParseStatusShouldSplitStagedAndUnstagedForModifiedFile(t *testing.T) {
	out := "## main\x00MM a.go\x00"

	got := parseStatus(out)
	want := []Change{
		{Path: "a.go", Code: 'M', Staged: true},
		{Path: "a.go", Code: 'M', Staged: false},
	}

	if len(got.Changes) != len(want) {
		t.Fatalf("changes = %+v, want %+v", got.Changes, want)
	}
	for i := range want {
		if got.Changes[i] != want[i] {
			t.Fatalf("change %d = %+v, want %+v", i, got.Changes[i], want[i])
		}
	}
}

func TestParseStatusShouldMarkUntrackedAsUnstaged(t *testing.T) {
	out := "## main\x00?? new.txt\x00"

	got := parseStatus(out)

	if len(got.Changes) != 1 || got.Changes[0] != (Change{Path: "new.txt", Code: '?', Staged: false}) {
		t.Fatalf("changes = %+v, want one untracked unstaged new.txt", got.Changes)
	}
}

func TestParseStatusShouldUseNewPathForRenamedFile(t *testing.T) {
	out := "## main\x00R  new.go\x00old.go\x00"

	got := parseStatus(out)

	if len(got.Changes) != 1 || got.Changes[0].Path != "new.go" || got.Changes[0].Code != 'R' || !got.Changes[0].Staged {
		t.Fatalf("changes = %+v, want staged rename to new.go", got.Changes)
	}
}

func TestParseStatusShouldKeepSpacesInPath(t *testing.T) {
	out := "## main\x00?? my notes.md\x00"

	got := parseStatus(out)

	if len(got.Changes) != 1 || got.Changes[0].Path != "my notes.md" {
		t.Fatalf("changes = %+v, want path %q", got.Changes, "my notes.md")
	}
}

func TestParseBranchesShouldMarkCurrentBranch(t *testing.T) {
	out := "main\x001700000000\x00*\ndev\x001700000100\x00 \n"

	got := parseBranches(out)

	if len(got) != 2 {
		t.Fatalf("branches = %+v, want 2", got)
	}
	if got[0].Name != "main" || !got[0].Current || got[0].When != 1700000000 {
		t.Fatalf("first branch = %+v, want current main with date", got[0])
	}
	if got[1].Name != "dev" || got[1].Current || got[1].When != 1700000100 {
		t.Fatalf("second branch = %+v, want dev with date", got[1])
	}
}

func TestParseLogShouldSplitHashAndSubject(t *testing.T) {
	out := "abc1234\x00fix thing\ndef5678\x00add feature\n"

	got := parseLog(out)
	want := []Commit{{Hash: "abc1234", Subject: "fix thing"}, {Hash: "def5678", Subject: "add feature"}}

	if len(got) != len(want) || got[0].Hash != want[0].Hash || got[0].Subject != want[0].Subject ||
		got[1].Hash != want[1].Hash || got[1].Subject != want[1].Subject {
		t.Fatalf("commits = %+v, want %+v", got, want)
	}
}

func TestCheckAvailableShouldFailWhenPathHasNoGit(t *testing.T) {
	t.Setenv("PATH", "")

	err := CheckAvailable()

	if !errors.Is(err, ErrNotInstalled) {
		t.Fatalf("error = %v, want ErrNotInstalled", err)
	}
}

func TestOpenShouldFailOutsideRepository(t *testing.T) {
	dir := t.TempDir()
	run := func(dir string, args ...string) (string, error) {
		return "", errors.New("fatal: not a git repository")
	}

	_, err := open(dir, run)

	if err == nil {
		t.Fatal("expected an error outside a repository")
	}
}

func TestStageShouldPassPathAfterSeparator(t *testing.T) {
	runner, args := recordingRunner("")

	if err := runner.Stage("-weird name.go"); err != nil {
		t.Fatalf("Stage: %v", err)
	}

	want := []string{"add", "--", "-weird name.go"}
	if strings.Join(*args, "\x00") != strings.Join(want, "\x00") {
		t.Fatalf("args = %q, want %q", *args, want)
	}
}

func TestUnstageShouldRestoreIndexPath(t *testing.T) {
	runner, args := recordingRunner("")

	if err := runner.Unstage("a.go"); err != nil {
		t.Fatalf("Unstage: %v", err)
	}

	want := []string{"restore", "--staged", "--", "a.go"}
	if strings.Join(*args, "\x00") != strings.Join(want, "\x00") {
		t.Fatalf("args = %q, want %q", *args, want)
	}
}

func TestUnstageShouldFallBackToRemoveCachedWhenUnborn(t *testing.T) {
	var calls [][]string
	runner := &Runner{root: t.TempDir(), run: func(args ...string) (string, error) {
		calls = append(calls, append([]string(nil), args...))
		if len(calls) == 1 {
			return "", errors.New("fatal: could not resolve HEAD")
		}
		return "", nil
	}}

	if err := runner.Unstage("a.go"); err != nil {
		t.Fatalf("Unstage: %v", err)
	}

	want := []string{"rm", "--cached", "--quiet", "--", "a.go"}
	if len(calls) != 2 || strings.Join(calls[1], "\x00") != strings.Join(want, "\x00") {
		t.Fatalf("calls = %q, want fallback %q", calls, want)
	}
}

func TestDiffShouldUseCachedRangeForStagedChange(t *testing.T) {
	runner, args := recordingRunner("")

	if _, err := runner.Diff(Change{Path: "a.go", Code: 'M', Staged: true}); err != nil {
		t.Fatalf("Diff: %v", err)
	}

	want := []string{"diff", "--cached", "--", "a.go"}
	if strings.Join(*args, "\x00") != strings.Join(want, "\x00") {
		t.Fatalf("args = %q, want %q", *args, want)
	}
}

func TestDiffShouldUseWorktreeRangeForUnstagedChange(t *testing.T) {
	runner, args := recordingRunner("")

	if _, err := runner.Diff(Change{Path: "a.go", Code: 'M'}); err != nil {
		t.Fatalf("Diff: %v", err)
	}

	want := []string{"diff", "--", "a.go"}
	if strings.Join(*args, "\x00") != strings.Join(want, "\x00") {
		t.Fatalf("args = %q, want %q", *args, want)
	}
}

func TestDiffShouldRenderAddedLinesForUntrackedFile(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(root+"/new.txt", []byte("one\ntwo\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runner := &Runner{root: root, run: func(args ...string) (string, error) {
		t.Fatalf("untracked diff should not run git, got %q", args)
		return "", nil
	}}

	got, err := runner.Diff(Change{Path: "new.txt", Code: '?'})
	if err != nil {
		t.Fatalf("Diff: %v", err)
	}

	want := "diff --git a/new.txt b/new.txt\nnew file mode 100644\n--- /dev/null\n+++ b/new.txt\n@@ -0,0 +1,2 @@\n+one\n+two\n"
	if got != want {
		t.Fatalf("diff = %q, want new file diff header and added lines", got)
	}
}

func TestDiscardWorktreeShouldCheckoutPath(t *testing.T) {
	runner, args := recordingRunner("")

	if err := runner.DiscardWorktree("a.go"); err != nil {
		t.Fatalf("DiscardWorktree: %v", err)
	}

	want := []string{"checkout", "--", "a.go"}
	if strings.Join(*args, "\x00") != strings.Join(want, "\x00") {
		t.Fatalf("args = %q, want %q", *args, want)
	}
}

func TestDiscardUntrackedShouldRemoveFile(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(root+"/junk.txt", []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	runner := &Runner{root: root, run: func(args ...string) (string, error) {
		t.Fatalf("unexpected git call %q", args)
		return "", nil
	}}

	if err := runner.DiscardUntracked("junk.txt"); err != nil {
		t.Fatalf("DiscardUntracked: %v", err)
	}
	if _, err := os.Stat(root + "/junk.txt"); !os.IsNotExist(err) {
		t.Fatalf("file still exists, stat err = %v", err)
	}
}

func TestDiscardUntrackedShouldIgnoreMissingFile(t *testing.T) {
	runner := &Runner{root: t.TempDir(), run: func(args ...string) (string, error) {
		t.Fatalf("unexpected git call %q", args)
		return "", nil
	}}

	if err := runner.DiscardUntracked("gone.txt"); err != nil {
		t.Fatalf("DiscardUntracked: %v", err)
	}
}

func TestUntrackedPNGShouldBeTreatedAsBinaryForDiff(t *testing.T) {
	root := t.TempDir()
	png := []byte("\x89PNG\r\n\x1a\nabc")
	if err := os.WriteFile(root+"/shot.png", png, 0o644); err != nil {
		t.Fatal(err)
	}
	runner := &Runner{root: root, run: func(args ...string) (string, error) {
		t.Fatalf("unexpected git call %q", args)
		return "", nil
	}}

	got, err := runner.Diff(Change{Path: "shot.png", Code: '?'})

	if err != nil || got != "Binary files /dev/null and b/shot.png differ\n" {
		t.Fatalf("Diff = %q, %v; want binary message", got, err)
	}
}

func TestDiffUntrackedShouldShowBinaryMessageForBinaryFile(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(root+"/blob.bin", []byte{0, 1, 2, 0}, 0o644); err != nil {
		t.Fatal(err)
	}
	runner := &Runner{root: root, run: func(args ...string) (string, error) {
		t.Fatalf("unexpected git call %q", args)
		return "", nil
	}}

	got, err := runner.Diff(Change{Path: "blob.bin", Code: '?'})

	if err != nil || got != "Binary files /dev/null and b/blob.bin differ\n" {
		t.Fatalf("Diff = %q, %v; want binary message", got, err)
	}
}

func TestReadImageShouldRejectUnsupportedFormat(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(root+"/blob.bin", []byte{0, 1, 2, 0}, 0o644); err != nil {
		t.Fatal(err)
	}
	runner := &Runner{root: root, run: func(args ...string) (string, error) {
		t.Fatalf("unexpected git call %q", args)
		return "", nil
	}}

	_, err := runner.ReadImage("blob.bin")

	if err != ErrUnsupportedImage {
		t.Fatalf("error = %v, want ErrUnsupportedImage", err)
	}
}

func TestReadImageShouldEncodeFileAsBase64(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(root+"/pic.png", []byte("\x89PNG\r\n\x1a\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runner := &Runner{root: root, run: func(args ...string) (string, error) {
		t.Fatalf("unexpected git call %q", args)
		return "", nil
	}}

	got, err := runner.ReadImage("pic.png")

	if err != nil || got != "iVBORw0KGgo=" {
		t.Fatalf("ReadImage = %q, %v; want iVBORw0KGgo=", got, err)
	}
}

func TestCommitShouldPassMessageAsOneArgument(t *testing.T) {
	runner, args := recordingRunner("")

	if err := runner.Commit("feat: two\n\nbody"); err != nil {
		t.Fatalf("Commit: %v", err)
	}

	want := []string{"commit", "-m", "feat: two\n\nbody"}
	if strings.Join(*args, "\x00") != strings.Join(want, "\x00") {
		t.Fatalf("args = %q, want %q", *args, want)
	}
}

func TestCheckoutShouldSwitchToBranch(t *testing.T) {
	runner, args := recordingRunner("")

	if err := runner.Checkout("dev"); err != nil {
		t.Fatalf("Checkout: %v", err)
	}

	want := []string{"switch", "dev"}
	if strings.Join(*args, "\x00") != strings.Join(want, "\x00") {
		t.Fatalf("args = %q, want %q", *args, want)
	}
}

func TestLogShouldReportEmptyListWhenHeadIsUnborn(t *testing.T) {
	var calls [][]string
	runner := &Runner{root: "/repo", run: func(args ...string) (string, error) {
		calls = append(calls, append([]string(nil), args...))
		if args[0] == "log" {
			return "", errors.New("fatal: your current branch 'main' does not have any commits yet")
		}
		return "", errors.New("fatal: Needed a single revision")
	}}

	got, err := runner.Log(50)

	if err != nil || len(got) != 0 {
		t.Fatalf("Log = %v, %v; want empty list and nil error", got, err)
	}
}

func TestLogShouldReturnErrorWhenHeadExists(t *testing.T) {
	boom := errors.New("fatal: bad object")
	runner := &Runner{root: "/repo", run: func(args ...string) (string, error) {
		if args[0] == "log" {
			return "", boom
		}
		return "abc1234\n", nil
	}}

	_, err := runner.Log(50)

	if !errors.Is(err, boom) {
		t.Fatalf("error = %v, want %v", err, boom)
	}
}

func TestShowShouldPassCommitHash(t *testing.T) {
	runner, args := recordingRunner("")

	if _, err := runner.Show("abc1234"); err != nil {
		t.Fatalf("Show: %v", err)
	}

	if len(*args) < 2 || (*args)[len(*args)-1] != "abc1234" {
		t.Fatalf("args = %q, want trailing hash", *args)
	}
}

func TestHeadShouldTrimShortHash(t *testing.T) {
	runner, args := recordingRunner("abc1234\n")

	got, err := runner.Head()
	if err != nil {
		t.Fatalf("Head: %v", err)
	}

	if got != "abc1234" {
		t.Fatalf("head = %q, want abc1234", got)
	}
	want := []string{"rev-parse", "--short", "HEAD"}
	if strings.Join(*args, "\x00") != strings.Join(want, "\x00") {
		t.Fatalf("args = %q, want %q", *args, want)
	}
}

func TestHeadShouldReportEmptyOnUnbornHead(t *testing.T) {
	runner := &Runner{root: "/repo", run: func(args ...string) (string, error) {
		return "", errors.New("fatal: ambiguous argument 'HEAD'")
	}}

	got, err := runner.Head()
	if err != nil {
		t.Fatalf("Head: %v", err)
	}

	if got != "" {
		t.Fatalf("head = %q, want empty", got)
	}
}

func TestBranchLogShouldLimitCommits(t *testing.T) {
	runner, args := recordingRunner("")

	if _, err := runner.BranchLog("dev"); err != nil {
		t.Fatalf("BranchLog: %v", err)
	}

	if len(*args) != 6 || (*args)[0] != "log" || (*args)[5] != "dev" {
		t.Fatalf("args = %q, want log with commit count and branch", *args)
	}
}

func recordingRunner(output string) (*Runner, *[]string) {
	args := new([]string)
	runner := &Runner{root: "/repo", run: func(got ...string) (string, error) {
		*args = append([]string(nil), got...)
		return output, nil
	}}
	return runner, args
}
