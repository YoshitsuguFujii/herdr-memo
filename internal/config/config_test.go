package config

import (
	"os"
	"path/filepath"
	"testing"
)

func load(t *testing.T, content string) Config {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "config.toml"), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return Load(dir)
}

func TestVimKeysAreOnOnlyWhenTheSettingSaysTrue(t *testing.T) {
	cases := map[string]struct {
		content string
		vim     bool
	}{
		"vim = true":              {"vim = true\n", true},
		"vim = false":             {"vim = false\n", false},
		"no vim setting":          {"other = 1\n", false},
		"vim as a string":         {"vim = \"true\"\n", false},
		"a file that is not TOML": {"vim = true\n[[\n", false},
	}
	for name, c := range cases {
		if got := load(t, c.content).Vim; got != c.vim {
			t.Errorf("%s: vim %v, want %v", name, got, c.vim)
		}
	}
	if Load(t.TempDir()).Vim {
		t.Error("vim is on without a config.toml")
	}
}

func TestCloseTabWhenOnlyMemoLeftIsOnOnlyWhenTheSettingSaysTrue(t *testing.T) {
	cases := map[string]struct {
		content string
		want    bool
	}{
		"close_tab_when_only_memo_left = true":  {"close_tab_when_only_memo_left = true\n", true},
		"close_tab_when_only_memo_left = false": {"close_tab_when_only_memo_left = false\n", false},
		"no such setting":                       {"vim = true\n", false},
	}
	for name, c := range cases {
		if got := load(t, c.content).CloseTabWhenOnlyMemoLeft; got != c.want {
			t.Errorf("%s: %v, want %v", name, got, c.want)
		}
	}
}
