package app

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/bluespada/ranch"
	"github.com/bluespada/sit/internal/components"
	"github.com/bluespada/sit/internal/config"
	"github.com/bluespada/sit/internal/projects"
	"github.com/bluespada/sit/internal/state"
	"github.com/bluespada/sit/internal/util/git"
)

type projectTab struct {
	Path string
	Name string
}

func NewHome(cwd string) *App {
	return &App{
		layout:     state.NewLayout(),
		home:       ranch.NewStore(true),
		homeCursor: ranch.NewStore(0),
		homeNotice: ranch.NewStore(""),
		renderTick: ranch.NewStore(0),
		history:    projects.Load(),
		cwd:        cwd,
		settings:   ranch.NewStore(false),
	}
}

func (a *App) SetPath(path string) {
	a.cwd = path
}

func (a *App) initUI() {
	a.header = components.NewHeader(a.layout)
	a.header.SetOnSelect(a.selectTab)
	a.files = components.NewFiles(a.layout, a.selectFile)
	a.branches = components.NewBranches(a.layout, a.selectBranch)
	a.branchVw = components.NewBranchView(a.layout, a.selectBranch)
	a.branchView = ranch.NewStore(false)
	a.commits = components.NewCommits(a.layout, a.selectCommit)
	a.preview = components.NewPreview(a.layout)
	a.footer = components.NewFooter(a.layout, a.SetDraft, a.toggleHelp)
	a.menu = components.NewMenu()
	a.cmdline = components.NewCommandLine(a.commandLineItems)
	a.settingsUI = components.NewSettings(a.layout)
	a.settings.Set(false)
	a.reviewIndex = -1
	a.reviewMode.Store(false)
	a.lineMode.Store(false)
	a.pending = ""
}

func (a *App) loadConfig() {
	cfg, cfgErr := config.Load(a.gitDir)
	a.cfg = cfg
	if components.ApplyScheme(cfg.Colorscheme) {
		a.colorscheme = cfg.Colorscheme
	}
	components.ApplyTheme(cfg.Theme)
	components.SetCommitGraphStyle(cfg.Graph)
	a.worktreeDir = cfg.WorktreeRoot()
	a.keys = buildKeymapWithLeader(cfg.Keys, cfg.Leader)
	if cfgErr != nil {
		a.footer.SetNotice("config: "+cfgErr.Error(), true)
	}
}

func (a *App) bump() {
	a.renderTick.Set(a.renderTick.Get() + 1)
}

func (a *App) stopWatch() {
	a.watchMu.Lock()
	watcher := a.watcher
	a.watcher = nil
	a.watchMu.Unlock()
	if watcher != nil {
		_ = watcher.Close()
	}
}

func (a *App) syncTabs() {
	if a.header == nil {
		return
	}
	tabs := make([]components.HeaderTab, len(a.projects))
	for i, project := range a.projects {
		tabs[i] = components.HeaderTab{Name: project.Name, Active: i == a.active}
	}
	a.header.SetTabs(tabs)
}

func (a *App) AddProject(path string) error {
	runner, err := git.Open(path)
	if err != nil {
		return err
	}
	root := runner.Root()
	if slices.IndexFunc(a.projects, func(tab projectTab) bool { return tab.Path == root }) >= 0 {
		return nil
	}
	a.projects = append(a.projects, projectTab{Path: root, Name: filepath.Base(root)})
	a.syncTabs()
	return nil
}

func (a *App) openProject(path string) error {
	path = strings.TrimSpace(path)
	if path == "" {
		return fmt.Errorf("empty path")
	}
	if strings.HasPrefix(path, "~") {
		if home, err := os.UserHomeDir(); err == nil {
			path = filepath.Join(home, strings.TrimPrefix(path, "~"))
		}
	}
	runner, err := git.Open(path)
	if err != nil {
		return err
	}
	root := runner.Root()
	index := slices.IndexFunc(a.projects, func(tab projectTab) bool { return tab.Path == root })
	if index < 0 {
		a.projects = append(a.projects, projectTab{Path: root, Name: filepath.Base(root)})
		index = len(a.projects) - 1
	}
	a.active = index
	a.history.Touch(root)
	a.loadProject(runner, a.projects[index].Name)
	return nil
}

func (a *App) loadProject(runner *git.Runner, name string) {
	a.stopWatch()
	a.repo = runner
	a.repoName = name
	a.gitDir, _ = runner.GitDir()
	a.home.Set(false)
	a.homeNotice.Set("")
	a.layout.Focus.Set(state.FocusFiles)
	a.initUI()
	a.loadConfig()
	a.syncTabs()
	loadErr := a.loadReview()
	if a.jobs != nil {
		a.Start()
	} else {
		a.refreshCore()
	}
	a.refreshHints()
	if loadErr != nil {
		a.footer.SetNotice("review: "+loadErr.Error(), true)
	}
	a.bump()
	if a.jobs != nil {
		go a.startWatch()
	}
}

func (a *App) selectTab(index int) {
	if index < 0 || index >= len(a.projects) || index == a.active {
		return
	}
	target := a.projects[index]
	runner, err := git.Open(target.Path)
	if err != nil {
		a.footer.SetNotice("project: "+err.Error(), true)
		return
	}
	a.active = index
	a.history.Touch(target.Path)
	a.loadProject(runner, target.Name)
}

func (a *App) cycleTab(delta int) {
	if len(a.projects) < 2 {
		return
	}
	next := (a.active + delta + len(a.projects)) % len(a.projects)
	a.selectTab(next)
}

func (a *App) closeTab() {
	if len(a.projects) == 0 {
		return
	}
	a.projects = slices.Delete(a.projects, a.active, a.active+1)
	if len(a.projects) == 0 {
		a.stopWatch()
		a.repo = nil
		a.active = 0
		a.home.Set(true)
		a.homeCursor.Set(0)
		a.bump()
		return
	}
	if a.active >= len(a.projects) {
		a.active = len(a.projects) - 1
	}
	target := a.projects[a.active]
	runner, err := git.Open(target.Path)
	if err != nil {
		a.footer.SetNotice("project: "+err.Error(), true)
		return
	}
	a.history.Touch(target.Path)
	a.loadProject(runner, target.Name)
}

func (a *App) openProjectSelector() {
	items := func(query string) []components.PaletteItem {
		out := make([]components.PaletteItem, 0, 8)
		trimmed := strings.ToLower(strings.TrimSpace(query))
		for _, entry := range a.history.List() {
			if trimmed != "" && !strings.Contains(strings.ToLower(entry.Path), trimmed) {
				continue
			}
			out = append(out, components.PaletteItem{ID: "project:" + entry.Path, Title: entry.Path, Hint: "recent project"})
		}
		out = append(out, components.PaletteItem{ID: "cmd:tab-new", Title: "open path…", Hint: "open a project by path"})
		return out
	}
	palette := components.NewPalette("Projects", "select a recent project", "", items)
	ranch.ShowModal(ranch.Modal{
		Content: palette,
		OnClose: func(result any) {
			id, ok := result.(string)
			if !ok {
				return
			}
			a.paletteSelected(id)
		},
	})
}

func (a *App) openProjectPrompt() {
	a.prompt("Open project", "", func(value string) {
		if err := a.openProject(value); err != nil {
			if a.home.Get() {
				a.homeNotice.Set(err.Error())
				return
			}
			a.footer.SetNotice("project: "+err.Error(), true)
		}
	})
}

func (a *App) goHome() {
	a.stopWatch()
	a.home.Set(true)
	a.homeCursor.Set(0)
	a.homeNotice.Set("")
	a.bump()
}

func (a *App) homeKey(key ranch.Key) bool {
	entries := a.history.List()
	cursor := a.homeCursor.Get()
	if len(entries) > 0 {
		cursor = clampRange(cursor, 0, len(entries)-1)
	} else {
		cursor = 0
	}
	move := func(delta int) {
		if len(entries) == 0 {
			return
		}
		a.homeCursor.Set(clampRange(cursor+delta, 0, len(entries)-1))
	}
	if key.Mods == ranch.ModCtrl && key.Code == 'c' {
		ranch.Quit()
		return true
	}
	if key.Mods != 0 {
		return false
	}
	switch key.Code {
	case 'j', ranch.KeyDown:
		move(1)
	case 'k', ranch.KeyUp:
		move(-1)
	case 'g', ranch.KeyHome:
		a.homeCursor.Set(0)
	case 'G', ranch.KeyEnd:
		if len(entries) > 0 {
			a.homeCursor.Set(len(entries) - 1)
		}
	case ranch.KeyEnter:
		if cursor < len(entries) {
			if err := a.openProject(entries[cursor].Path); err != nil {
				a.homeNotice.Set(err.Error())
			}
		}
	case 'o':
		a.openProjectPrompt()
	case 'n':
		a.initRepository()
	case 'd':
		if cursor < len(entries) {
			a.history.Remove(entries[cursor].Path)
			a.homeCursor.Set(0)
		}
	case 'q':
		ranch.Quit()
	default:
		return false
	}
	return true
}

func (a *App) initRepository() {
	if a.cwd == "" {
		return
	}
	out, err := exec.Command("git", "init", a.cwd).CombinedOutput()
	if err != nil {
		a.homeNotice.Set(strings.TrimSpace(string(out)))
		if a.homeNotice.Get() == "" {
			a.homeNotice.Set(err.Error())
		}
		return
	}
	if err := a.openProject(a.cwd); err != nil {
		a.homeNotice.Set(err.Error())
	}
}

func textStyleFor(style ranch.TextStyle) ranch.TextStyle {
	style.Wrap.Overflow = ranch.TextOverflowClip
	return style
}

func (a *App) renderHome(width, height int) ranch.Element {
	a.renderTick.Use()
	entries := a.history.List()
	cursor := a.homeCursor.Use()
	notice := a.homeNotice.Use()
	if len(entries) > 0 {
		cursor = clampRange(cursor, 0, len(entries)-1)
	} else {
		cursor = 0
	}
	rows := make([]ranch.Element, 0, len(entries)+6)
	rows = append(rows,
		ranch.Text{Style: textStyleFor(ranch.TextStyle{Bold: true, Color: components.ThemeTextColor()}), Child: "sit"},
		ranch.Text{Style: textStyleFor(ranch.TextStyle{Dim: true, Color: components.ThemeDimColor()}), Child: "projects"},
		ranch.Text{},
	)
	if len(entries) == 0 {
		rows = append(rows, ranch.Text{
			Style: textStyleFor(ranch.TextStyle{Dim: true, Color: components.ThemeDimColor()}),
			Child: "no recent projects — o opens a path, n initializes a repository here",
		})
	}
	for i, entry := range entries {
		selected := i == cursor
		style := ranch.TextStyle{Color: components.ThemeTextColor()}
		boxStyle := ranch.BoxStyle{Flex: ranch.StyleFlexRow}
		label := "  " + entry.Path
		if selected {
			label = "▸ " + entry.Path
			style.Bold = true
			boxStyle.Background = components.ThemeSelectedColor()
		}
		index := i
		path := entry.Path
		rows = append(rows, ranch.Box{
			Style: boxStyle,
			OnClick: func() {
				a.homeCursor.Set(index)
				if err := a.openProject(path); err != nil {
					a.homeNotice.Set(err.Error())
				}
			},
			Children: []ranch.Element{ranch.Text{Style: textStyleFor(style), Child: label}},
		})
	}
	if notice != "" {
		rows = append(rows, ranch.Text{Style: textStyleFor(ranch.TextStyle{Color: ranch.ColorRed}), Child: notice})
	}
	rows = append(rows, ranch.Text{
		Style: textStyleFor(ranch.TextStyle{Dim: true, Color: components.ThemeDimColor()}),
		Child: "j/k move · enter open · o open path · n init repository · d forget · q quit",
	})
	return ranch.Box{
		Style: ranch.BoxStyle{
			Flex:    ranch.StyleFlexCol,
			Width:   width,
			Height:  height,
			Padding: ranch.Padding{Top: 1, Left: 2, Right: 2},
		},
		Children: rows,
	}
}

func clampRange(value, low, high int) int {
	if value < low {
		return low
	}
	if value > high {
		return high
	}
	return value
}
