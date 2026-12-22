package components

import (
	"testing"

	"github.com/bluespada/ranch-ui-kit/themes"
)

func TestApplyThemeShouldOverrideKnownKeys(t *testing.T) {
	saved := addedBg
	defer func() { addedBg = saved }()

	ApplyTheme(map[string]string{"added_bg": "#010203", "unknown": "#ffffff"})

	if addedBg != "#010203" {
		t.Fatalf("addedBg = %q, want #010203", addedBg)
	}
}

func TestApplyThemeShouldIgnoreEmptyValues(t *testing.T) {
	saved := addedBg
	defer func() { addedBg = saved }()

	ApplyTheme(map[string]string{"added_bg": ""})

	if addedBg != saved {
		t.Fatalf("addedBg = %q, want unchanged %q", addedBg, saved)
	}
}

func TestApplySchemeShouldMapUIKitColors(t *testing.T) {
	t.Cleanup(ResetTheme)

	ApplyScheme("tokyo-night")

	want, ok := colorHexOf(themes.TokyoNight.Colors().Diff.AddedBg)
	if !ok {
		t.Fatal("tokyo-night added bg has no RGB color")
	}
	if addedBg != want {
		t.Fatalf("addedBg = %q, want %q", addedBg, want)
	}
	foreground, ok := colorHexOf(themes.TokyoNight.Colors().Foreground)
	if !ok {
		t.Fatal("tokyo-night foreground has no RGB color")
	}
	if defaultFg != foreground {
		t.Fatalf("defaultFg = %q, want %q", defaultFg, foreground)
	}
}

func TestApplySchemeShouldKeepDefaultsForUnknownName(t *testing.T) {
	t.Cleanup(ResetTheme)

	if ApplyScheme("no-such-scheme") {
		t.Fatal("ApplyScheme(no-such-scheme) = true, want false")
	}
}

func TestResetThemeShouldRestoreDefaults(t *testing.T) {
	ApplyTheme(map[string]string{"added_bg": "#010203"})
	ApplyScheme("nord")

	ResetTheme()

	if addedBg != "#1F3A2D" {
		t.Fatalf("addedBg = %q, want #1F3A2D", addedBg)
	}
}
