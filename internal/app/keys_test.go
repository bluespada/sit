package app

import (
	"testing"

	"github.com/bluespada/ranch"
	"github.com/bluespada/sit/internal/state"
	"github.com/bluespada/sit/internal/util/git"
)

func TestParseKeyShouldParseNamedAndModifiedKeys(t *testing.T) {
	cases := []struct {
		spec string
		want ranch.Key
	}{
		{"j", ranch.Key{Code: 'j'}},
		{"?", ranch.Key{Code: '?'}},
		{"shift+g", ranch.Key{Code: 'g', Mods: ranch.ModShift}},
		{"ctrl+c", ranch.Key{Code: 'c', Mods: ranch.ModCtrl}},
		{"enter", ranch.Key{Code: ranch.KeyEnter}},
		{"pgdown", ranch.Key{Code: ranch.KeyPgDown}},
		{"shift+pgup", ranch.Key{Code: ranch.KeyPgUp, Mods: ranch.ModShift}},
	}
	for _, tc := range cases {
		got, ok := ParseKey(tc.spec)
		if !ok || got != tc.want {
			t.Fatalf("ParseKey(%q) = %+v/%v, want %+v", tc.spec, got, ok, tc.want)
		}
	}
}

func TestParseKeyShouldRejectUnknownInput(t *testing.T) {
	for _, spec := range []string{"", "meta+a", "notakey", "shift+nope"} {
		if got, ok := ParseKey(spec); ok {
			t.Fatalf("ParseKey(%q) = %+v, want rejected", spec, got)
		}
	}
}

func TestKeySigShouldIncludeMods(t *testing.T) {
	plain := keySig(ranch.Key{Code: 'r'})
	shifted := keySig(ranch.Key{Code: 'r', Mods: ranch.ModShift})

	if plain == shifted {
		t.Fatalf("signatures collide: %q", plain)
	}
}

func TestBuildKeymapShouldRegisterLeaderChords(t *testing.T) {
	km := buildKeymap(nil)
	leader := keySig(ranch.Key{Code: 's', Mods: ranch.ModCtrl})
	if !km.prefixes[leader] {
		t.Fatal("ctrl+s should arm a pending prefix")
	}
	review := leader + " " + keySig(ranch.Key{Code: 'c'}) + " " + keySig(ranch.Key{Code: 'r'})
	if got := km.table[review]; got != "review_mode" {
		t.Fatalf("ctrl+s c r = %q, want review_mode", got)
	}
	commit := leader + " " + keySig(ranch.Key{Code: 'c'}) + " " + keySig(ranch.Key{Code: 'c'})
	if got := km.table[commit]; got != "commit" {
		t.Fatalf("ctrl+s c c = %q, want commit", got)
	}
	stage := leader + " " + keySig(ranch.Key{Code: 'a'})
	if got := km.table[stage]; got != "stage" {
		t.Fatalf("ctrl+s a = %q, want stage", got)
	}
}

func TestLeaderOverrideShouldRemapChords(t *testing.T) {
	km := buildKeymapWithLeader(nil, "ctrl+space")
	leader := keySig(ranch.Key{Code: ranch.KeySpace, Mods: ranch.ModCtrl})
	commit := leader + " " + keySig(ranch.Key{Code: 'c'}) + " " + keySig(ranch.Key{Code: 'c'})
	if got := km.table[commit]; got != "commit" {
		t.Fatalf("ctrl+space c c = %q, want commit", got)
	}
	if km.prefixes[keySig(ranch.Key{Code: 's', Mods: ranch.ModCtrl})] {
		t.Fatal("old ctrl+s prefix should be gone after leader override")
	}
}

func TestOnKeyShouldRunLeaderChordAndCancelOnUnknownKey(t *testing.T) {
	app := mustNewApp(t, newFakeRepo())
	ctrlS := ranch.Key{Code: 's', Mods: ranch.ModCtrl}

	if !app.OnKey(ctrlS) {
		t.Fatal("ctrl+s should be consumed")
	}
	if app.pending == "" {
		t.Fatal("ctrl+s should arm pending state")
	}
	if !app.OnKey(ranch.Key{Code: 'x'}) {
		t.Fatal("unknown continuation should be swallowed")
	}
	if app.pending != "" {
		t.Fatal("unknown key should clear pending state")
	}

	empty := newFakeRepo()
	empty.status.Changes = []git.Change{{Path: "b.go", Code: 'M'}}
	app = mustNewApp(t, empty)
	app.OnKey(ctrlS)
	app.OnKey(ranch.Key{Code: 'c'})
	app.OnKey(ranch.Key{Code: 'c'})
	if notice := app.footer.Notice(); !notice.Error || notice.Text != "nothing staged to commit" {
		t.Fatalf("notice = %+v, want nothing staged from ctrl+s c c", notice)
	}
}

func TestLeaderShouldStandDownWhileEditing(t *testing.T) {
	app := mustNewApp(t, newFakeRepo())
	app.footer.SetEditing(true)
	if app.OnKey(ranch.Key{Code: 's', Mods: ranch.ModCtrl}) {
		t.Fatal("ctrl+s should not arm while the commit input owns keys")
	}
}

func TestExpandShouldToggleFocusedPanelLayout(t *testing.T) {
	app := mustNewApp(t, newFakeRepo())
	if app.layout.Expanded.Get() {
		t.Fatal("expanded should start false")
	}
	app.toggleExpand()
	if !app.layout.Expanded.Get() {
		t.Fatal("toggleExpand should expand the focused panel")
	}
	app.toggleExpand()
	if app.layout.Expanded.Get() {
		t.Fatal("toggleExpand should restore the layout")
	}
}

func TestHintsShouldComeFromKeymapPerPanel(t *testing.T) {
	app := mustNewApp(t, newFakeRepo())
	has := func(hints []string, want string) bool {
		for _, hint := range hints {
			if hint == want {
				return true
			}
		}
		return false
	}
	if !has(app.footer.HintsList(), "space stage") {
		t.Fatalf("files hints = %q, want space stage", app.footer.HintsList())
	}
	app.setFocus(state.FocusBranches)
	if !has(app.footer.HintsList(), "enter open") {
		t.Fatalf("branches hints = %q, want enter open", app.footer.HintsList())
	}
}
