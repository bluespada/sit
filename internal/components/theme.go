package components

import (
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/bluespada/ranch"
	uikit "github.com/bluespada/ranch-ui-kit"
	"github.com/bluespada/ranch-ui-kit/themes"
)

var (
	borderColor       = ranch.ColorBrightBlack
	borderActiveColor = ranch.ColorCyan
)

var themeKeys = map[string]*string{
	"default_fg":  &defaultFg,
	"header_dim":  &headerDim,
	"hunk":        &hunkColor,
	"hash":        &hashColor,
	"added":       &addedColor,
	"removed":     &removedColor,
	"added_bg":    &addedBg,
	"removed_bg":  &removedBg,
	"cursor_bg":   &cursorBg,
	"picked_bg":   &pickedBg,
	"selected_bg": &selectedBackground,
	"marked_bg":   &markedBackground,
	"footer_bg":   &footerBackground,
	"hint":        &hintColor,
	"chip_bg":     &chipBackground,
	"mode":        &modeColor,
	"header_bg":   &headerBackground,
	"help_bg":     &helpBackground,
}

func ResetTheme() {
	borderColor = ranch.ColorBrightBlack
	borderActiveColor = ranch.ColorCyan
	defaultFg = "#CDD6F4"
	headerDim = "#6C7086"
	hunkColor = "#89B4FA"
	hashColor = "#F9E2AF"
	addedColor = "#A6E3A1"
	removedColor = "#F38BA8"
	addedBg = "#1F3A2D"
	removedBg = "#3A2126"
	cursorBg = "#3B4261"
	pickedBg = "#2E5A44"
	selectedBackground = "#2A2D3A"
	markedBackground = "#2E5A44"
	footerBackground = "#1e1e2e"
	hintColor = "#a6adc8"
	chipBackground = "#3b4252"
	modeColor = "#f38ba8"
	headerBackground = "#1F2233"
	helpBackground = ""
}

func popupBackground() ranch.Color {
	if color := ranch.ColorHex(helpBackground); color != ranch.ColorDefault {
		return color
	}
	if color, ok := terminalBackgroundColor(); ok {
		return color
	}
	return ranch.Palette(236)
}

func terminalBackgroundColor() (ranch.Color, bool) {
	value := strings.TrimSpace(os.Getenv("COLORFGBG"))
	if value == "" {
		return ranch.ColorDefault, false
	}
	parts := strings.Split(value, ";")
	index, err := strconv.Atoi(strings.TrimSpace(parts[len(parts)-1]))
	if err != nil || index < 0 || index > 15 {
		return ranch.ColorDefault, false
	}
	return ranch.Palette(uint8(index)), true
}

func SchemeNames() []string {
	all := themes.All()
	names := make([]string, 0, len(all))
	for _, theme := range all {
		names = append(names, theme.Name())
	}
	return names
}

func ApplyScheme(name string) bool {
	if name == "" {
		return false
	}
	for _, theme := range themes.All() {
		if theme.Name() != name {
			continue
		}
		ResetTheme()
		applyUIKitColors(theme.Colors())
		return true
	}
	return false
}

func applyUIKitColors(colors uikit.Colors) {
	set := func(target *string, color ranch.Color) {
		if hex, ok := colorHexOf(color); ok {
			*target = hex
		}
	}
	if colors.Border != ranch.ColorDefault {
		borderColor = colors.Border
	}
	if colors.BorderActive != ranch.ColorDefault {
		borderActiveColor = colors.BorderActive
	}
	set(&defaultFg, colors.Foreground)
	set(&headerDim, colors.Muted)
	set(&hunkColor, colors.Info)
	set(&hashColor, colors.Warning)
	set(&addedColor, colors.Success)
	set(&removedColor, colors.Danger)
	set(&addedBg, colors.Diff.AddedBg)
	set(&removedBg, colors.Diff.RemovedBg)
	set(&cursorBg, colors.SurfaceAlt)
	set(&pickedBg, colors.Diff.AddedBg)
	set(&selectedBackground, colors.SurfaceAlt)
	set(&markedBackground, colors.Diff.AddedBg)
	set(&footerBackground, colors.Surface)
	set(&hintColor, colors.Muted)
	set(&chipBackground, colors.SurfaceAlt)
	set(&modeColor, colors.Accent)
	set(&headerBackground, colors.Surface)
	set(&helpBackground, colors.Surface)
}

func colorHexOf(color ranch.Color) (string, bool) {
	red, green, blue, ok := color.RGB()
	if !ok {
		return "", false
	}
	return fmt.Sprintf("#%02X%02X%02X", red, green, blue), true
}

func ThemeTextColor() ranch.Color { return ranch.ColorHex(defaultFg) }

func ThemeDimColor() ranch.Color { return ranch.ColorHex(headerDim) }

func ThemeSelectedColor() ranch.Color { return ranch.ColorHex(selectedBackground) }

func ApplyTheme(theme map[string]string) {
	for key, value := range theme {
		if value == "" {
			continue
		}
		switch key {
		case "border":
			if color := ranch.ColorHex(value); color != ranch.ColorDefault {
				borderColor = color
			}
		case "border_active":
			if color := ranch.ColorHex(value); color != ranch.ColorDefault {
				borderActiveColor = color
			}
		default:
			if target, ok := themeKeys[key]; ok {
				*target = value
			}
		}
	}
}
