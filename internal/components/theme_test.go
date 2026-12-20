package components

import "testing"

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
