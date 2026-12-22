package app

import (
	"os/exec"
	"testing"

	"github.com/bluespada/ranch"
	"github.com/bluespada/sit/internal/util/git"
)

func initRepo(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	dir := t.TempDir()
	if out, err := exec.Command("git", "init", dir).CombinedOutput(); err != nil {
		t.Fatalf("git init: %v %s", err, out)
	}
	return dir
}

func TestHomeShouldOpenSelectedProject(t *testing.T) {
	t.Setenv("SIT_STATE_DIR", t.TempDir())
	dir := initRepo(t)
	home := NewHome(dir)
	home.history.Touch(dir)

	if !home.home.Get() {
		t.Fatal("home should start active")
	}
	if !home.OnKey(ranch.Key{Code: ranch.KeyEnter}) {
		t.Fatal("enter should be handled")
	}
	if home.home.Get() {
		t.Fatal("home should close after opening a project")
	}
	if home.repo == nil || len(home.projects) != 1 {
		t.Fatalf("projects = %+v", home.projects)
	}
}

func TestAddProjectShouldRegisterTab(t *testing.T) {
	t.Setenv("SIT_STATE_DIR", t.TempDir())
	first := initRepo(t)
	second := initRepo(t)
	runner, err := git.Open(first)
	if err != nil {
		t.Fatalf("git.Open: %v", err)
	}
	app, err := New(runner, "first")
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	if err := app.AddProject(second); err != nil {
		t.Fatalf("AddProject: %v", err)
	}

	if len(app.projects) != 2 {
		t.Fatalf("projects = %+v, want 2 tabs", app.projects)
	}
}
