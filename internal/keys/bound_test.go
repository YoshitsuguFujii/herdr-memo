package keys

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestHerdrsDefaultKeyStaysUsedUntilTheConfigMovesItsAction(t *testing.T) {
	defaults, err := ReadBound(writeConfig(t, ""))
	if err != nil {
		t.Fatal(err)
	}
	if what, used := defaults.UsedBy("prefix+z"); !used || !strings.Contains(what, "zoom") {
		t.Fatalf("prefix+z with no config: %q, %v", what, used)
	}
	if _, used := defaults.UsedBy("prefix+m"); used {
		t.Fatal("prefix+m is free in Herdr's defaults")
	}

	moved, err := ReadBound(writeConfig(t, "[keys]\nzoom = [\"prefix+m\"]\n"))
	if err != nil {
		t.Fatal(err)
	}
	if what, used := moved.UsedBy("prefix+m"); !used || !strings.Contains(what, "zoom") {
		t.Fatalf("prefix+m after moving zoom there: %q, %v", what, used)
	}
	if _, used := moved.UsedBy("prefix+z"); used {
		t.Fatal("prefix+z is free once zoom moved off it")
	}
}

func TestACommandsKeyIsFoundUnderTheConfiguredPrefixInAnySpelling(t *testing.T) {
	b, err := ReadBound(writeConfig(t, `
[keys]
prefix = "ctrl+a"

[[keys.command]]
key = "prefix+M"
type = "shell"
command = "lazygit"

[[keys.command]]
key = "prefix+t"
type = "plugin_action"
command = "herdr-memo.toggle"
`))
	if err != nil {
		t.Fatal(err)
	}
	if what, used := b.UsedBy("prefix+shift+m"); !used || !strings.Contains(what, "lazygit") {
		t.Fatalf("prefix+shift+m: %q, %v", what, used)
	}
	if _, used := b.UsedBy("prefix+m"); used {
		t.Fatal("prefix+m is not prefix+M")
	}
	if key, bound := b.KeyOf("herdr-memo.toggle"); !bound || key != "prefix+t" {
		t.Fatalf("KeyOf(toggle) = %q, %v", key, bound)
	}
	if _, bound := b.KeyOf("herdr-memo.edit"); bound {
		t.Fatal("edit has no key")
	}
}

func TestAMissingConfigReadsAsHerdrsDefaultsAndABrokenOneIsAnError(t *testing.T) {
	b, err := ReadBound(filepath.Join(t.TempDir(), "config.toml"))
	if err != nil {
		t.Fatalf("missing config: %v", err)
	}
	if _, used := b.UsedBy("prefix+c"); !used {
		t.Fatal("prefix+c is Herdr's new_tab by default")
	}
	if _, err := ReadBound(writeConfig(t, "[keys\n")); err == nil {
		t.Fatal("a config that is not TOML should be an error")
	}
}
