package cli

import (
	"bytes"
	"os/exec"
	"strings"
	"testing"
)

func TestRunShouldFailFastWhenGitIsMissing(t *testing.T) {
	t.Setenv("PATH", "")
	var stdout, stderr bytes.Buffer

	code := Run(nil, &stdout, &stderr)

	if code != 1 {
		t.Fatalf("exit code = %d, want 1", code)
	}
	if !strings.Contains(stderr.String(), "git") {
		t.Fatalf("stderr = %q, want git message", stderr.String())
	}
}

func TestRunShouldFailOutsideRepository(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	var stdout, stderr bytes.Buffer

	code := Run([]string{"-C", t.TempDir()}, &stdout, &stderr)

	if code != 1 {
		t.Fatalf("exit code = %d, want 1 (stderr: %s)", code, stderr.String())
	}
	if !strings.Contains(stderr.String(), "not a git repository") {
		t.Fatalf("stderr = %q, want not a git repository", stderr.String())
	}
}

func TestRunShouldPrintUsageForHelp(t *testing.T) {
	var stdout, stderr bytes.Buffer

	code := Run([]string{"-h"}, &stdout, &stderr)

	if code != 0 {
		t.Fatalf("exit code = %d, want 0", code)
	}
	if !strings.Contains(stderr.String()+stdout.String(), "-C") {
		t.Fatalf("help = %q, want usage with -C", stderr.String()+stdout.String())
	}
}

func TestRunShouldRejectUnknownFlag(t *testing.T) {
	var stdout, stderr bytes.Buffer

	code := Run([]string{"-nope"}, &stdout, &stderr)

	if code != 2 {
		t.Fatalf("exit code = %d, want 2", code)
	}
}
