package main

import (
	"slices"
	"strings"
	"testing"

	"github.com/BurntSushi/toml"

	"herdr-memo/internal/dock"
)

// The keys init writes name actions as herdr-memo.<id>, so the manifest needs an action with each id.
func TestTheManifestRunsInitAndTheActionsTheKeysNameThroughTheBinary(t *testing.T) {
	type action struct {
		ID      string
		Command []string
	}
	var manifest struct{ Actions []action }
	if _, err := toml.DecodeFile("../../herdr-plugin.toml", &manifest); err != nil {
		t.Fatal(err)
	}
	want := []string{"init"}
	for _, b := range keyBindings {
		want = append(want, strings.TrimPrefix(b.action, dock.PluginID+"."))
	}
	for _, id := range want {
		i := slices.IndexFunc(manifest.Actions, func(a action) bool { return a.ID == id })
		if i < 0 {
			t.Errorf("no action %q", id)
			continue
		}
		if got := manifest.Actions[i].Command; !slices.Equal(got, []string{"bin/herdr-memo", id}) {
			t.Errorf("action %q runs %v", id, got)
		}
	}
}
