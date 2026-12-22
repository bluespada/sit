package app

import (
	uikit "github.com/bluespada/ranch-ui-kit"
	"github.com/bluespada/ranch-ui-kit/themes"
)

func (a *App) KitOptions() uikit.Options {
	return uikit.Options{
		Themes:       themes.All(),
		DefaultTheme: a.colorscheme,
	}
}
