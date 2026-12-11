package main

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"

	"github.com/BurntSushi/toml"

	"herdr-memo/internal/herdr"
	"herdr-memo/internal/memo"
)

const (
	applied    = `{"id":"cli:server:reload-config","result":{"diagnostics":[],"status":"applied","type":"config_reload"}}`
	notRunning = `{"id":"cli:server:reload-config","error":{"code":"server_not_running","message":"no herdr server is running"}}`
)

type initHarness struct {
	harness
	config, calls string
}

// newInitHarness points XDG_CONFIG_HOME at a temporary folder and herdr at a script that records its
// arguments and answers reload-config with answer and the exit code. As Herdr does, the answer goes to
// stdout on success and to stderr on failure.
func newInitHarness(t *testing.T, answer string, exitCode int) initHarness {
	t.Helper()
	dir := t.TempDir()
	configHome := filepath.Join(dir, "config")
	for _, name := range []string{"HERDR_CONFIG_PATH", "HERDR_SOCKET_PATH", "HERDR_SESSION"} {
		t.Setenv(name, "")
	}
	t.Setenv("XDG_CONFIG_HOME", configHome)
	t.Setenv("HOME", dir)
	bin := filepath.Join(dir, "herdr")
	env := herdr.ReadEnv(func(name string) string {
		switch name {
		case "XDG_CONFIG_HOME":
			return configHome
		case "HERDR_BIN_PATH":
			return bin
		case "HERDR_PLUGIN_STATE_DIR":
			return filepath.Join(dir, "state")
		}
		return ""
	})
	h := harness{stdout: &bytes.Buffer{}, stderr: &bytes.Buffer{}}
	h.app = &app{env: env, store: memo.Store{Root: env.StateDir}, client: herdr.Client{SocketPath: env.SocketPath},
		stdin: strings.NewReader(""), stdout: h.stdout, stderr: h.stderr}
	ih := initHarness{harness: h, config: filepath.Join(configHome, "herdr", "config.toml"), calls: filepath.Join(dir, "herdr-calls")}
	ih.answer(t, answer, exitCode)
	return ih
}

// answer makes herdr answer reload-config with answer and the exit code from now on.
func (h initHarness) answer(t *testing.T, answer string, exitCode int) {
	t.Helper()
	to := ""
	if exitCode != 0 {
		to = " >&2"
	}
	script := fmt.Sprintf("#!/bin/sh\necho \"$@\" >> '%s'\nprintf '%%s\\n' '%s'%s\nexit %d\n", h.calls, answer, to, exitCode)
	if err := os.WriteFile(h.app.env.BinPath, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
}

func (h initHarness) writeConfig(t *testing.T, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(h.config), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(h.config, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

func (h initHarness) readConfig(t *testing.T) string {
	t.Helper()
	raw, err := os.ReadFile(h.config)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func (h initHarness) herdrCalls() string {
	raw, _ := os.ReadFile(h.calls)
	return string(raw)
}

func (h initHarness) backups(t *testing.T) []string {
	t.Helper()
	found, err := filepath.Glob(h.config + ".herdr-memo-backup-*")
	if err != nil {
		t.Fatal(err)
	}
	return found
}

// commandsIn lists the [[keys.command]] entries of a config.toml as "key type command".
func commandsIn(t *testing.T, text string) []string {
	t.Helper()
	var cfg struct {
		Keys struct {
			Command []struct{ Key, Type, Command string } `toml:"command"`
		} `toml:"keys"`
	}
	if _, err := toml.Decode(text, &cfg); err != nil {
		t.Fatalf("config.toml is not valid TOML: %v\n%s", err, text)
	}
	var out []string
	for _, c := range cfg.Keys.Command {
		out = append(out, c.Key+" "+c.Type+" "+c.Command)
	}
	return out
}

func TestInitAppendsTheThreeBindingsAfterTheUntouchedConfigBacksItUpAndReloadsHerdr(t *testing.T) {
	h := newInitHarness(t, applied, 0)
	before := "# my settings\nonboarding = false\n\n[keys]\nprefix = \"ctrl+t\" # comment kept"
	h.writeConfig(t, before)

	if code := h.run(t, "init"); code != 0 {
		t.Fatalf("init exit %d: %s", code, h.stderr)
	}
	after := h.readConfig(t)
	if !strings.HasPrefix(after, before+"\n") {
		t.Fatalf("the config before init should stay as it was at the start:\n%s", after)
	}
	want := []string{
		"prefix+m plugin_action herdr-memo.toggle",
		"prefix+i plugin_action herdr-memo.edit",
		"prefix+f plugin_action herdr-memo.popup",
	}
	if got := commandsIn(t, after); !slices.Equal(got, want) {
		t.Fatalf("commands = %q, want %q", got, want)
	}
	backups := h.backups(t)
	if len(backups) != 1 {
		t.Fatalf("backups = %q", backups)
	}
	if saved, _ := os.ReadFile(backups[0]); string(saved) != before {
		t.Fatalf("backup = %q, want the config before init", saved)
	}
	out := h.stdout.String()
	for _, part := range []string{h.config, backups[0], "prefix+m", "prefix+i", "prefix+f"} {
		if !strings.Contains(out, part) {
			t.Fatalf("output does not show %q:\n%s", part, out)
		}
	}
	if calls := h.herdrCalls(); calls != "server reload-config\n" {
		t.Fatalf("herdr calls = %q", calls)
	}
	if reloaded, tip := strings.Index(out, "reloaded"), strings.Index(out, "To change a key"); reloaded < 0 || tip < reloaded {
		t.Fatalf("output should say Herdr reloaded before how to change a key:\n%s", out)
	}
}

func TestInitRunTwiceAddsNothingButReloadsAgainTheSecondTime(t *testing.T) {
	h := newInitHarness(t, applied, 0)
	h.writeConfig(t, "onboarding = false\n")
	h.run(t, "init")
	first := h.readConfig(t)

	if code := h.run(t, "init"); code != 0 {
		t.Fatalf("second init exit %d: %s", code, h.stderr)
	}
	if second := h.readConfig(t); second != first {
		t.Fatalf("second init changed the config:\n%s", second)
	}
	if backups := h.backups(t); len(backups) != 1 {
		t.Fatalf("backups = %q, want only the first run's", backups)
	}
	if calls := h.herdrCalls(); calls != "server reload-config\nserver reload-config\n" {
		t.Fatalf("herdr calls = %q, want a reload on each run", calls)
	}
	if out := h.stdout.String(); !strings.Contains(out, "Nothing added") || !strings.Contains(out, "reloaded") {
		t.Fatalf("second init output = %q", out)
	}
}

// The keys init added are in config.toml, so running init again after a failed reload puts them to use.
func TestInitRunAgainAfterAFailedReloadReloadsTheKeysItAddedBefore(t *testing.T) {
	h := newInitHarness(t, `{"id":"x","error":{"code":"internal","message":"boom"}}`, 1)
	if code := h.run(t, "init"); code != 1 {
		t.Fatalf("first init exit %d", code)
	}
	h.answer(t, applied, 0)
	if code := h.run(t, "init"); code != 0 {
		t.Fatalf("second init exit %d: %s", code, h.stderr)
	}
	if out := h.stdout.String(); !strings.Contains(out, "reloaded") {
		t.Fatalf("second init output = %q", out)
	}
}

func TestInitDoesNotReloadWhenConfigHasNoneOfItsKeys(t *testing.T) {
	h := newInitHarness(t, applied, 0)
	config := ""
	for _, key := range []string{"prefix+m", "prefix+i", "prefix+f"} {
		config += fmt.Sprintf("[[keys.command]]\nkey = %q\ntype = \"shell\"\ncommand = \"true\"\n\n", key)
	}
	h.writeConfig(t, config)
	if code := h.run(t, "init"); code != 0 {
		t.Fatalf("init exit %d: %s", code, h.stderr)
	}
	if calls := h.herdrCalls(); calls != "" {
		t.Fatalf("herdr calls = %q", calls)
	}
}

// Without a status saying the config was applied, init cannot tell whether Herdr took the keys.
func TestInitSaysItCouldNotConfirmTheReloadWhenHerdrAnswersWithoutAStatus(t *testing.T) {
	for name, answer := range map[string]string{
		"no status": `{"id":"x","result":{}}`,
		"not JSON":  "reloaded?",
		"no output": "",
	} {
		t.Run(name, func(t *testing.T) {
			h := newInitHarness(t, answer, 0)
			if code := h.run(t, "init"); code != 1 {
				t.Fatalf("init exit %d, stdout %q", code, h.stdout)
			}
			for _, part := range []string{"could not confirm", "run herdr server reload-config"} {
				if !strings.Contains(h.stderr.String(), part) {
					t.Fatalf("stderr %q does not say %q", h.stderr, part)
				}
			}
			if strings.Contains(h.stdout.String(), "reloaded") {
				t.Fatalf("stdout %q says Herdr reloaded", h.stdout)
			}
		})
	}
}

func TestInitSkipsAKeyInUseAndAnActionBoundToAnotherKeyAndSaysWhich(t *testing.T) {
	h := newInitHarness(t, applied, 0)
	h.writeConfig(t, `
[[keys.command]]
key = "prefix+i"
type = "shell"
command = "lazygit"

[[keys.command]]
key = "prefix+t"
type = "plugin_action"
command = "herdr-memo.toggle"
`)
	if code := h.run(t, "init"); code != 0 {
		t.Fatalf("init exit %d: %s", code, h.stderr)
	}
	want := []string{
		"prefix+i shell lazygit",
		"prefix+t plugin_action herdr-memo.toggle",
		"prefix+f plugin_action herdr-memo.popup",
	}
	if got := commandsIn(t, h.readConfig(t)); !slices.Equal(got, want) {
		t.Fatalf("commands = %q, want %q", got, want)
	}
	out := h.stdout.String()
	for _, part := range []string{"prefix+i is used by", "lazygit", "herdr-memo.toggle: already on prefix+t"} {
		if !strings.Contains(out, part) {
			t.Fatalf("output does not show %q:\n%s", part, out)
		}
	}
}

func TestInitCreatesAMissingConfigWithoutABackup(t *testing.T) {
	h := newInitHarness(t, applied, 0)
	if code := h.run(t, "init"); code != 0 {
		t.Fatalf("init exit %d: %s", code, h.stderr)
	}
	if got := commandsIn(t, h.readConfig(t)); len(got) != 3 {
		t.Fatalf("commands = %q", got)
	}
	if backups := h.backups(t); len(backups) != 0 {
		t.Fatalf("backups = %q", backups)
	}
	if strings.Contains(h.stdout.String(), "Backup:") {
		t.Fatalf("output = %q", h.stdout)
	}
}

func TestInitWithHerdrNotRunningWritesTheConfigAndSaysSo(t *testing.T) {
	h := newInitHarness(t, notRunning, 1)
	if code := h.run(t, "init"); code != 0 {
		t.Fatalf("init exit %d: %s", code, h.stderr)
	}
	if got := commandsIn(t, h.readConfig(t)); len(got) != 3 {
		t.Fatalf("commands = %q", got)
	}
	if out := h.stdout.String(); !strings.Contains(out, "not running") {
		t.Fatalf("output = %q", out)
	}
}

func TestInitWithHerdrNotRunningSaysSoEvenWithOtherLinesOnStderr(t *testing.T) {
	h := newInitHarness(t, "herdr: warning: something unrelated\n"+notRunning, 1)
	if code := h.run(t, "init"); code != 0 {
		t.Fatalf("init exit %d: %s", code, h.stderr)
	}
	if out := h.stdout.String(); !strings.Contains(out, "not running") {
		t.Fatalf("output = %q", out)
	}
}

func TestInitFailsWhenReloadConfigFailsForAnotherReasonAndSaysTheConfigIsWritten(t *testing.T) {
	answers := map[string]struct {
		answer   string
		exitCode int
		reason   string
	}{
		"an error":           {`{"id":"x","error":{"code":"internal","message":"boom"}}`, 1, "boom"},
		"no answer at all":   {"", 1, "exit status 1"},
		"applied but failed": {applied, 1, "exit status 1"},
	}
	for name, c := range answers {
		t.Run(name, func(t *testing.T) {
			h := newInitHarness(t, c.answer, c.exitCode)
			code := h.run(t, "init")
			if code != 1 {
				t.Fatalf("exit %d, stderr %q", code, h.stderr)
			}
			for _, part := range []string{c.reason, h.config, "run herdr server reload-config"} {
				if !strings.Contains(h.stderr.String(), part) {
					t.Fatalf("stderr %q does not say %q", h.stderr, part)
				}
			}
			if got := commandsIn(t, h.readConfig(t)); len(got) != 3 {
				t.Fatalf("commands = %q", got)
			}
		})
	}
}

// Reloading again cannot help a config Herdr would not take in full: the user has to fix it, and may want
// it as it was before init added the keys.
func TestInitShowsWhatHerdrReportedAndWhereTheOldConfigIsWhenHerdrDoesNotTakeTheWholeConfig(t *testing.T) {
	answers := map[string]struct {
		answer string
		shown  []string
	}{
		"a failed reload": {
			`{"id":"cli:server:reload-config","result":{"diagnostics":["config parse error: TOML parse error at line 5, column 6\n  |\n5 | [keys\n  |      ^\ninvalid table header\n; keeping current config"],"status":"failed","type":"config_reload"}}`,
			[]string{"failed", "config parse error: TOML parse error at line 5, column 6\n", "invalid table header\n"},
		},
		"a partial reload": {
			`{"id":"cli:server:reload-config","result":{"diagnostics":["unknown config key ui.bogus_key; ignoring key","invalid keybinding: keys.prefix; using fallback ctrl+b; kept current keybinds"],"status":"partial","type":"config_reload"}}`,
			[]string{"partial", "unknown config key ui.bogus_key; ignoring key\n", "invalid keybinding: keys.prefix; using fallback ctrl+b; kept current keybinds\n"},
		},
		"a diagnostic that is not text": {
			`{"id":"x","result":{"diagnostics":[{"key":"ui.bogus_key"}],"status":"partial"}}`,
			[]string{"partial", `{"key":"ui.bogus_key"}`},
		},
	}
	for name, c := range answers {
		t.Run(name, func(t *testing.T) {
			h := newInitHarness(t, c.answer, 0)
			h.writeConfig(t, "onboarding = false\n")
			if code := h.run(t, "init"); code != 1 {
				t.Fatalf("exit %d, stderr %q", code, h.stderr)
			}
			backups := h.backups(t)
			if len(backups) != 1 {
				t.Fatalf("backups = %q", backups)
			}
			stderr := h.stderr.String()
			for _, part := range append(c.shown, "Fix "+h.config, backups[0]) {
				if !strings.Contains(stderr, part) {
					t.Errorf("stderr does not say %q:\n%s", part, stderr)
				}
			}
			for _, part := range []string{`"status"`, "to use them"} {
				if strings.Contains(stderr, part) {
					t.Errorf("stderr says %q:\n%s", part, stderr)
				}
			}
		})
	}
}

// What herdr printed on each stream stays on its own line in the message, ended by a newline or not.
func TestInitKeepsWhatHerdrPrintedOnEachStreamApartWhenTheReloadFails(t *testing.T) {
	h := newInitHarness(t, "", 0)
	script := "#!/bin/sh\nprintf 'on stdout'\nprintf 'on stderr' >&2\nexit 1\n"
	if err := os.WriteFile(h.app.env.BinPath, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	if code := h.run(t, "init"); code != 1 {
		t.Fatalf("exit %d", code)
	}
	if stderr := h.stderr.String(); !strings.Contains(stderr, "on stderr\non stdout") {
		t.Fatalf("stderr %q does not keep the two streams on separate lines", stderr)
	}
}

func TestInitLeavesAConfigItCannotReadOrWouldBreakUnchanged(t *testing.T) {
	for name, config := range map[string]string{
		"not TOML":                        "[keys\n",
		"keys.command as an inline array": "[keys]\ncommand = []\n",
	} {
		t.Run(name, func(t *testing.T) {
			h := newInitHarness(t, applied, 0)
			h.writeConfig(t, config)
			if code := h.run(t, "init"); code != 1 {
				t.Fatalf("init exit %d", code)
			}
			if after := h.readConfig(t); after != config {
				t.Fatalf("config changed to %q", after)
			}
			if backups := h.backups(t); len(backups) != 0 {
				t.Fatalf("backups = %q", backups)
			}
			if calls := h.herdrCalls(); calls != "" {
				t.Fatalf("herdr calls = %q", calls)
			}
		})
	}
}

func TestInitMakesNoBackupWhenItCannotOpenTheConfigToAddToIt(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root opens a read-only file for writing")
	}
	h := newInitHarness(t, applied, 0)
	const config = "[keys]\nprefix = \"ctrl+b\"\n"
	h.writeConfig(t, config)
	if err := os.Chmod(h.config, 0o400); err != nil {
		t.Fatal(err)
	}
	if code := h.run(t, "init"); code != 1 {
		t.Fatalf("init exit %d", code)
	}
	if backups := h.backups(t); len(backups) != 0 {
		t.Fatalf("backups = %q", backups)
	}
	if strings.Contains(h.stderr.String(), ".herdr-memo-backup-") {
		t.Errorf("stderr %q tells of a backup", h.stderr.String())
	}
	if after := h.readConfig(t); after != config {
		t.Errorf("config changed to %q", after)
	}
	if calls := h.herdrCalls(); calls != "" {
		t.Errorf("herdr calls = %q", calls)
	}
}

// The limit on the size of files holds for the whole process, the files go test writes for itself included,
// so the test runs again in a process of its own to set it.
func TestInitTellsWhereTheBackupIsWhenAddingToTheConfigFailsPartWay(t *testing.T) {
	const inOwnProcess = "HERDR_MEMO_TEST_IN_OWN_PROCESS"
	if os.Getenv(inOwnProcess) == "" {
		cmd := exec.Command(os.Args[0], "-test.run=^"+t.Name()+"$", "-test.v")
		cmd.Env = append(os.Environ(), inOwnProcess+"=1")
		out, err := cmd.CombinedOutput()
		if err != nil || !strings.Contains(string(out), "--- PASS: "+t.Name()) {
			t.Fatalf("in its own process: %v\n%s", err, out)
		}
		return
	}
	h := newInitHarness(t, applied, 0)
	const config = "[keys]\nprefix = \"ctrl+b\"\n"
	h.writeConfig(t, config)
	limitFileSize(t, len(config)+5)
	if code := h.run(t, "init"); code != 1 {
		t.Fatalf("init exit %d", code)
	}
	if got := h.readConfig(t); len(got) <= len(config) || !strings.HasPrefix(got, config) {
		t.Fatalf("config = %q, want the config with the start of the keys added", got)
	}
	backups := h.backups(t)
	if len(backups) != 1 {
		t.Fatalf("backups = %q", backups)
	}
	if saved, _ := os.ReadFile(backups[0]); string(saved) != config {
		t.Fatalf("backup = %q, want the config before init", saved)
	}
	if !strings.Contains(h.stderr.String(), backups[0]) {
		t.Errorf("stderr %q does not tell where the backup is", h.stderr.String())
	}
	if calls := h.herdrCalls(); calls != "" {
		t.Errorf("herdr calls = %q", calls)
	}
}

// limitFileSize makes every write of the process that would grow a file past size fail with EFBIG, rather
// than end the process with SIGXFSZ, until the test ends.
func limitFileSize(t *testing.T, size int) {
	t.Helper()
	var was syscall.Rlimit
	if err := syscall.Getrlimit(syscall.RLIMIT_FSIZE, &was); err != nil {
		t.Fatal(err)
	}
	signal.Ignore(syscall.SIGXFSZ)
	t.Cleanup(func() { signal.Reset(syscall.SIGXFSZ) })
	limited := was
	limited.Cur = uint64(size)
	if err := syscall.Setrlimit(syscall.RLIMIT_FSIZE, &limited); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := syscall.Setrlimit(syscall.RLIMIT_FSIZE, &was); err != nil {
			t.Error(err)
		}
	})
}
