package herdr

import "testing"

func envFrom(vars map[string]string) Env {
	return ReadEnv(func(name string) string { return vars[name] })
}

func TestInstanceIsTheSessionThatOwnsTheSocket(t *testing.T) {
	cases := map[string]string{
		"/Users/u/.config/herdr/herdr.sock":                "default",
		"/Users/u/.config/herdr/sessions/work/herdr.sock":  "work",
		"/tmp/isolated/xdg/config/herdr/herdr.sock":        "default",
		"/Users/u/.config/herdr/sessions/a-b_1/herdr.sock": "a-b_1",
	}
	for socket, want := range cases {
		if got := envFrom(map[string]string{"HERDR_SOCKET_PATH": socket}).Instance(); got != want {
			t.Errorf("%s: instance %q, want %q", socket, got, want)
		}
	}
}

func TestHerdrConfigIsTheConfigOfTheSocketsHerdrFolderUnlessHerdrConfigPathNamesOne(t *testing.T) {
	cases := map[string]string{
		"/Users/u/.config/herdr/herdr.sock":               "/Users/u/.config/herdr/config.toml",
		"/Users/u/.config/herdr/sessions/work/herdr.sock": "/Users/u/.config/herdr/config.toml",
	}
	for socket, want := range cases {
		if got := envFrom(map[string]string{"HERDR_SOCKET_PATH": socket}).ConfigPath; got != want {
			t.Errorf("%s: config %q, want %q", socket, got, want)
		}
	}
	explicit := envFrom(map[string]string{"HERDR_SOCKET_PATH": "/x/herdr.sock", "HERDR_CONFIG_PATH": "/y/c.toml"})
	if explicit.ConfigPath != "/y/c.toml" {
		t.Errorf("HERDR_CONFIG_PATH ignored: %q", explicit.ConfigPath)
	}
}

func TestOutsideHerdrTheSessionVariableSelectsTheSocketInstanceAndFolders(t *testing.T) {
	e := envFrom(map[string]string{"HOME": "/h", "HERDR_SESSION": "work"})
	if e.SocketPath != "/h/.config/herdr/sessions/work/herdr.sock" || e.Instance() != "work" {
		t.Fatalf("socket %q instance %q", e.SocketPath, e.Instance())
	}
	if e.StateDir != "/h/.local/state/herdr/plugins/herdr-memo" {
		t.Fatalf("state dir %q", e.StateDir)
	}
	if e.PluginConfigDir != "/h/.config/herdr/plugins/config/herdr-memo" {
		t.Fatalf("plugin config dir %q", e.PluginConfigDir)
	}
}

func TestThePluginConfigFolderIsTheOneHerdrGives(t *testing.T) {
	e := envFrom(map[string]string{"HOME": "/h", "HERDR_PLUGIN_CONFIG_DIR": "/given"})
	if e.PluginConfigDir != "/given" {
		t.Fatalf("plugin config dir %q", e.PluginConfigDir)
	}
}
