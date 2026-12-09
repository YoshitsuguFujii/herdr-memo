// Package herdr talks to the running Herdr server and reads what Herdr passes to plugin commands.
package herdr

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// MemoTabVar names the tab whose memo a memo pane or popup shows. Herdr starts a popup with the
// context of the tab the user is in, which is not the tab of a command run with --tab.
const MemoTabVar = "HERDR_MEMO_TAB_ID"

type Env struct {
	SocketPath string
	BinPath    string
	PaneID     string
	TabID      string
	MemoTab    string
	StateDir   string
	// PluginConfigDir holds herdr-memo's own config.toml; ConfigPath is Herdr's.
	PluginConfigDir string
	ConfigPath      string
	Context         Context
	EventJSON       string
}

type Context struct {
	TabID         string `json:"tab_id"`
	FocusedPaneID string `json:"focused_pane_id"`
}

func ReadEnv(getenv func(string) string) Env {
	e := Env{
		SocketPath:      getenv("HERDR_SOCKET_PATH"),
		BinPath:         getenv("HERDR_BIN_PATH"),
		PaneID:          getenv("HERDR_PANE_ID"),
		TabID:           getenv("HERDR_TAB_ID"),
		MemoTab:         getenv(MemoTabVar),
		StateDir:        getenv("HERDR_PLUGIN_STATE_DIR"),
		PluginConfigDir: getenv("HERDR_PLUGIN_CONFIG_DIR"),
		ConfigPath:      getenv("HERDR_CONFIG_PATH"),
		EventJSON:       getenv("HERDR_PLUGIN_EVENT_JSON"),
	}
	if raw := getenv("HERDR_PLUGIN_CONTEXT_JSON"); raw != "" {
		_ = json.Unmarshal([]byte(raw), &e.Context)
	}
	configDir := herdrConfigDir(getenv)
	if e.SocketPath == "" {
		e.SocketPath = filepath.Join(configDir, "herdr.sock")
		if name := getenv("HERDR_SESSION"); name != "" && name != "default" {
			e.SocketPath = filepath.Join(configDir, "sessions", name, "herdr.sock")
		}
	}
	if e.StateDir == "" {
		e.StateDir = filepath.Join(herdrStateDir(getenv), "plugins", "herdr-memo")
	}
	if e.PluginConfigDir == "" {
		e.PluginConfigDir = filepath.Join(configDir, "plugins", "config", "herdr-memo")
	}
	if e.ConfigPath == "" {
		e.ConfigPath = filepath.Join(socketConfigDir(e.SocketPath), "config.toml")
	}
	if e.BinPath == "" {
		e.BinPath = "herdr"
	}
	return e
}

func (e Env) Instance() string {
	if name, ok := namedSession(e.SocketPath); ok {
		return name
	}
	return "default"
}

// The directory that holds the socket also holds config.toml.
func socketConfigDir(socketPath string) string {
	dir := filepath.Dir(socketPath)
	if _, ok := namedSession(socketPath); ok {
		return filepath.Dir(filepath.Dir(dir))
	}
	return dir
}

// Named sessions keep their socket at <config>/sessions/<name>/herdr.sock.
func namedSession(socketPath string) (name string, ok bool) {
	dir := filepath.Dir(socketPath)
	if filepath.Base(filepath.Dir(dir)) != "sessions" {
		return "", false
	}
	return filepath.Base(dir), true
}

func herdrConfigDir(getenv func(string) string) string {
	if dir := getenv("XDG_CONFIG_HOME"); dir != "" {
		return filepath.Join(dir, "herdr")
	}
	return filepath.Join(home(getenv), ".config", "herdr")
}

func herdrStateDir(getenv func(string) string) string {
	if dir := getenv("XDG_STATE_HOME"); dir != "" {
		return filepath.Join(dir, "herdr")
	}
	return filepath.Join(home(getenv), ".local", "state", "herdr")
}

func home(getenv func(string) string) string {
	if h := getenv("HOME"); h != "" {
		return h
	}
	h, _ := os.UserHomeDir()
	return h
}
