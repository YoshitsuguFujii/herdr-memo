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
