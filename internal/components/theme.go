package components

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
	"header_bg":   &headerBackground,
	"help_bg":     &helpBackground,
}

func ApplyTheme(theme map[string]string) {
	for key, value := range theme {
		if target, ok := themeKeys[key]; ok && value != "" {
			*target = value
		}
	}
}
