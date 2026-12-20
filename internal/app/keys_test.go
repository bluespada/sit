package app

import (
	"testing"

	"github.com/bluespada/ranch"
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
