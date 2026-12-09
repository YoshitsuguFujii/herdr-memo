// Package herdr talks to the running Herdr server and reads what Herdr passes to plugin commands.
package herdr

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// Env is the part of the process environment that Herdr sets for panes and plugin commands.
type Env struct {
	SocketPath string
	BinPath    string
	PaneID     string
	TabID      string
	StateDir   string
	ConfigPath string
	Context    Context
	// EventJSON is set for event hooks.
	EventJSON string
}

// Context is the invocation context Herdr gives to actions, hooks and plugin panes.
type Context struct {
	WorkspaceID    string `json:"workspace_id"`
	TabID          string `json:"tab_id"`
	FocusedPaneID  string `json:"focused_pane_id"`
	InvocationFrom string `json:"invocation_source"`
}

// ReadEnv reads the environment; getenv is os.Getenv outside tests.
func ReadEnv(getenv func(string) string) Env {
	e := Env{
		SocketPath: getenv("HERDR_SOCKET_PATH"),
		BinPath:    getenv("HERDR_BIN_PATH"),
		PaneID:     getenv("HERDR_PANE_ID"),
		TabID:      getenv("HERDR_TAB_ID"),
		StateDir:   getenv("HERDR_PLUGIN_STATE_DIR"),
		ConfigPath: getenv("HERDR_CONFIG_PATH"),
		EventJSON:  getenv("HERDR_PLUGIN_EVENT_JSON"),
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
	if e.ConfigPath == "" {
		e.ConfigPath = filepath.Join(socketConfigDir(e.SocketPath), "config.toml")
	}
	if e.BinPath == "" {
		e.BinPath = "herdr"
	}
	return e
}

// Instance names the Herdr server this process belongs to: "default" or the named session.
// Named sessions keep their socket at <config>/sessions/<name>/herdr.sock.
func (e Env) Instance() string {
	dir := filepath.Dir(e.SocketPath)
	if filepath.Base(filepath.Dir(dir)) == "sessions" {
		return filepath.Base(dir)
	}
	return "default"
}

// socketConfigDir is the Herdr config directory that owns the socket, which also holds config.toml.
func socketConfigDir(socketPath string) string {
	dir := filepath.Dir(socketPath)
	if filepath.Base(filepath.Dir(dir)) == "sessions" {
		return filepath.Dir(filepath.Dir(dir))
	}
	return dir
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
