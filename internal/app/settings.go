package app

import (
	"fmt"
	"slices"

	"github.com/bluespada/ranch"
	"github.com/bluespada/sit/internal/components"
	"github.com/bluespada/sit/internal/config"
)

func (a *App) openSettings() {
	if a.settingsUI == nil {
		return
	}
	schemes := components.SchemeNames()
	current := a.cfg.Colorscheme
	if current == "" {
		current = "default"
	}
	cursor := max(slices.Index(schemes, current), 0)
	a.settingsUI.SetData(schemes, current, a.settingsSummary())
	a.settingsUI.SetCursor(cursor)
	a.settings.Set(true)
	a.bump()
}

func (a *App) settingsSummary() []string {
	graph := a.cfg.Graph
	if graph == "" {
		graph = "auto"
	}
	leader := a.cfg.Leader
	if leader == "" {
		leader = defaultLeader
	}
	return []string{
		fmt.Sprintf("graph: %s", graph),
		fmt.Sprintf("worktree_dir: %s", a.worktreeDir),
		fmt.Sprintf("leader: %s", leader),
		fmt.Sprintf("key overrides: %d", len(a.cfg.Keys)),
		fmt.Sprintf("theme overrides: %d", len(a.cfg.Theme)),
	}
}

func (a *App) applyScheme(name string) {
	if !components.ApplyScheme(name) {
		return
	}
	components.ApplyTheme(a.cfg.Theme)
	a.colorscheme = name
	a.cfg.Colorscheme = name
	if err := config.Save(a.gitDir, a.cfg); err != nil {
		a.footer.SetNotice("config: "+err.Error(), true)
	}
	a.settingsUI.SetData(components.SchemeNames(), name, a.settingsSummary())
	a.bump()
}

func (a *App) settingsKey(key ranch.Key) bool {
	if key.Mods != 0 {
		return false
	}
	switch key.Code {
	case ranch.KeyEsc, 'q':
		a.settings.Set(false)
		a.bump()
	case 'j', ranch.KeyDown:
		a.settingsUI.Move(1)
	case 'k', ranch.KeyUp:
		a.settingsUI.Move(-1)
	case ranch.KeyEnter:
		if scheme, ok := a.settingsUI.Selected(); ok {
			a.applyScheme(scheme)
		}
	default:
		return false
	}
	return true
}
