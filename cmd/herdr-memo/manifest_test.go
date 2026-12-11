package main

import (
	"slices"
	"strings"
	"testing"

	"github.com/BurntSushi/toml"

	"herdr-memo/internal/dock"
)

// Herdr finds the action a key names by the plugin id and the action id, so a key does nothing when
// either is missing from the manifest.
func TestTheManifestRunsInitAndTheActionsTheKeysNameThroughTheBinary(t *testing.T) {
	type action struct {
		ID      string
		Command []string
	}
	var manifest struct {
		ID      string
		Actions []action
	}
	if _, err := toml.DecodeFile("../../herdr-plugin.toml", &manifest); err != nil {
		t.Fatal(err)
	}
	if manifest.ID != dock.PluginID {
		t.Fatalf("the manifest's plugin id is %q, the keys name %q", manifest.ID, dock.PluginID)
	}
	want := []string{"init"}
	for _, b := range keyBindings {
		id, ok := strings.CutPrefix(b.action, dock.PluginID+".")
		if !ok {
			t.Fatalf("key %s names %q, not an action of %s", b.key, b.action, dock.PluginID)
		}
		want = append(want, id)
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
