// Package config reads herdr-memo's own settings: config.toml in the folder Herdr gives the plugin.
package config

import (
	"path/filepath"

	"github.com/BurntSushi/toml"
)

type Config struct {
	// Vim edits the memo with vim keys, starting in normal mode.
	Vim bool `toml:"vim"`
	// CloseTabWhenOnlyMemoLeft closes the tab, and deletes its memo, once the user's last pane in it closes.
	CloseTabWhenOnlyMemoLeft bool `toml:"close_tab_when_only_memo_left"`
}

// A file that is missing, unreadable or not TOML of this shape leaves every setting at its default: a
// broken setting must not keep the memo from opening.
func Load(dir string) Config {
	var c Config
	if _, err := toml.DecodeFile(filepath.Join(dir, "config.toml"), &c); err != nil {
		return Config{}
	}
	return c
}
