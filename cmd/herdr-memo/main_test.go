package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"herdr-memo/internal/dock"
	"herdr-memo/internal/herdr"
	"herdr-memo/internal/herdr/herdrtest"
	"herdr-memo/internal/memo"
)

type harness struct {
	app            *app
	stdout, stderr *bytes.Buffer
}

// newHarness builds the CLI for one Herdr session whose socket does not answer.
func newHarness(t *testing.T, stateDir, session string, stdin string, interactive bool) harness {
	t.Helper()
	socket, settings := filepath.Join(t.TempDir(), "herdr.sock"), t.TempDir()
	if session != "" {
		socket = filepath.Join(t.TempDir(), "sessions", session, "herdr.sock")
	}
	env := herdr.ReadEnv(func(name string) string {
		switch name {
		case "HERDR_SOCKET_PATH":
			return socket
		case "HERDR_PLUGIN_STATE_DIR":
			return stateDir
		case "HERDR_PLUGIN_CONFIG_DIR":
			return settings
		}
		return ""
	})
	h := harness{stdout: &bytes.Buffer{}, stderr: &bytes.Buffer{}}
	h.app = &app{env: env, store: memo.Store{Root: stateDir}, client: herdr.Client{SocketPath: socket},
		stdin: strings.NewReader(stdin), stdout: h.stdout, stderr: h.stderr, interactive: interactive}
	return h
}

func (h harness) run(t *testing.T, args ...string) int {
	t.Helper()
	h.stdout.Reset()
	h.stderr.Reset()
	return h.app.run(args)
}

func TestAppendedTextAppearsInTheTabsMemoFileAndList(t *testing.T) {
	h := newHarness(t, t.TempDir(), "", "", false)
	if code := h.run(t, "append", "--tab", "w1:t2", "レビュー待ち", "#123"); code != 0 {
		t.Fatalf("append exit %d: %s", code, h.stderr)
	}
	h.run(t, "path", "--tab", "w1:t2")
	raw, err := os.ReadFile(strings.TrimSpace(h.stdout.String()))
	if err != nil || string(raw) != "レビュー待ち #123\n" {
		t.Fatalf("memo file = %q, %v", raw, err)
	}
	h.run(t, "list")
	if out := h.stdout.String(); !strings.HasPrefix(out, "w1:t2") || !strings.Contains(out, "レビュー待ち #123") {
		t.Fatalf("list = %q", out)
	}
}

// A copy left by a memo that could not be saved shows in list on a line of its own, under the tab it
// belongs to, with the path to open it; also for a tab that has no memo left.
func TestListShowsEachUnsavedCopyWithItsTabAndPath(t *testing.T) {
	h := newHarness(t, t.TempDir(), "", "", false)
	h.run(t, "append", "--tab", "w1:t1", "saved text")
	copies := map[string]string{}
	for _, tab := range []string{"w1:t1", "w1:t2"} {
		k, err := memo.KeyFor("default", tab)
		if err != nil {
			t.Fatal(err)
		}
		if copies[tab], err = h.app.store.Rescue(k, "unsaved text of "+tab); err != nil {
			t.Fatal(err)
		}
	}
	h.run(t, "list")
	lines := strings.Split(strings.TrimSpace(h.stdout.String()), "\n")
	want := map[string]bool{}
	for tab, path := range copies {
		want[tab+" unsaved copy "+path] = true
	}
	found := 0
	for _, line := range lines {
		if want[strings.Join(strings.Fields(line), " ")] {
			found++
		}
	}
	if found != len(copies) || len(lines) != 3 {
		t.Fatalf("list = %q, want the memo of w1:t1 and a line per copy: %v", lines, copies)
	}
}

func TestClearEmptiesTheMemo(t *testing.T) {
	h := newHarness(t, t.TempDir(), "", "", false)
	h.run(t, "append", "--tab", "w1:t1", "text")
	if code := h.run(t, "clear", "--tab", "w1:t1"); code != 0 {
		t.Fatalf("clear exit %d: %s", code, h.stderr)
	}
	h.run(t, "list")
	if out := h.stdout.String(); !strings.Contains(out, "w1:t1") || !strings.Contains(out, "(empty)") {
		t.Fatalf("list after clear = %q", out)
	}
}

func TestListShowsOnlyTheMemosOfItsOwnSession(t *testing.T) {
	state := t.TempDir()
	def := newHarness(t, state, "", "", false)
	work := newHarness(t, state, "work", "", false)
	def.run(t, "append", "--tab", "w1:t1", "default session")
	work.run(t, "append", "--tab", "w1:t1", "work session")

	work.run(t, "list")
	if out := work.stdout.String(); !strings.Contains(out, "work session") || strings.Contains(out, "default session") {
		t.Fatalf("work list = %q", out)
	}
}

func TestCommandsOutsideATabAskForTheTab(t *testing.T) {
	h := newHarness(t, t.TempDir(), "", "", false)
	if code := h.run(t, "append", "text"); code != 1 || !strings.Contains(h.stderr.String(), "--tab") {
		t.Fatalf("exit %d, stderr %q", code, h.stderr)
	}
}

func TestPurgeDeletesEverySessionsMemosOnlyAfterConfirmation(t *testing.T) {
	cases := []struct {
		name        string
		args        []string
		stdin       string
		interactive bool
		wantDeleted bool
		wantCode    int
	}{
		{"answer yes", []string{"purge"}, "y\n", true, true, 0},
		{"answer no", []string{"purge"}, "n\n", true, false, 0},
		{"empty answer", []string{"purge"}, "\n", true, false, 0},
		{"--yes without a prompt", []string{"purge", "--yes"}, "", false, true, 0},
		{"no terminal and no --yes", []string{"purge"}, "y\n", false, false, 1},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			state := t.TempDir()
			def := newHarness(t, state, "", c.stdin, c.interactive)
			work := newHarness(t, state, "work", "", false)
			def.run(t, "append", "--tab", "w1:t1", "a")
			work.run(t, "append", "--tab", "w2:t1", "b")
			unsaved, _ := memo.KeyFor("work", "w2:t2")
			if _, err := work.app.store.Rescue(unsaved, "unsaved"); err != nil {
				t.Fatal(err)
			}

			if code := def.run(t, c.args...); code != c.wantCode {
				t.Fatalf("exit %d, stderr %q", code, def.stderr)
			}
			remaining := 0
			for _, h := range []harness{def, work} {
				h.run(t, "list")
				remaining += strings.Count(h.stdout.String(), "\n")
			}
			// Kept: the two memos and the unsaved copy, a line each.
			if c.wantDeleted && remaining != 0 || !c.wantDeleted && remaining != 3 {
				t.Fatalf("list lines left = %d", remaining)
			}
			if copies, _ := filepath.Glob(filepath.Join(state, "memos", "*", ".*unsaved*")); c.wantDeleted && len(copies) != 0 || !c.wantDeleted && len(copies) != 1 {
				t.Fatalf("unsaved copies left: %v", copies)
			}
		})
	}
}

func TestListShowsControlCharactersAsVisibleSymbols(t *testing.T) {
	h := newHarness(t, t.TempDir(), "", "", false)
	h.run(t, "append", "--tab", "w1:t1", "\x1b]0;title\a done")
	h.run(t, "list")
	if out := h.stdout.String(); strings.ContainsAny(out, "\x1b\a") || !strings.Contains(out, "␛]0;title␇ done") {
		t.Fatalf("list = %q", out)
	}
}

func TestTextAfterADoubleDashIsAppendedAsWritten(t *testing.T) {
	h := newHarness(t, t.TempDir(), "", "", false)
	if code := h.run(t, "append", "--tab", "w1:t1", "--", "--yes", "-y", "--tab", "x", "--tab=w1:t2"); code != 0 {
		t.Fatalf("exit %d: %s", code, h.stderr)
	}
	h.run(t, "path", "--tab", "w1:t1")
	raw, _ := os.ReadFile(strings.TrimSpace(h.stdout.String()))
	if string(raw) != "--yes -y --tab x --tab=w1:t2\n" {
		t.Fatalf("memo = %q", raw)
	}
}

// Taken as text, --tab=w1:t2 would go into the memo of the tab the command runs in, not of w1:t2.
func TestATabGivenWithAnEqualsSignIsRefusedAndNoMemoChanges(t *testing.T) {
	for _, args := range [][]string{
		{"append", "--tab=w1:t2", "note"},
		{"append", "note", "--tab=w1:t2"},
	} {
		h := inTab(t, "", map[string]string{"HERDR_PLUGIN_CONTEXT_JSON": `{"tab_id":"w1:t1"}`})
		h.run(t, "append", "kept")
		if code := h.run(t, args...); code != 2 {
			t.Errorf("%v: exit %d, stderr %q", args, code, h.stderr)
		}
		k, _ := memo.KeyFor("default", "w1:t1")
		body, _ := h.app.store.Load(k)
		if out := memosIn(t, h); body != "kept\n" || strings.Count(out, "\n") != 1 {
			t.Errorf("%v changed the memos: w1:t1 = %q, list = %q", args, body, out)
		}
	}
}

func TestArgumentsACommandDoesNotTakeAreRefused(t *testing.T) {
	for _, args := range [][]string{
		{"toggle", "--tab", "w1:t1", "extra"},
		{"clear", "--tab", "w1:t1", "everything"},
		{"path", "--tab", "w1:t1", "--yes"},
		{"list", "extra"},
		{"purge", "--yes", "extra"},
	} {
		h := newHarness(t, t.TempDir(), "", "", false)
		h.run(t, "append", "--tab", "w1:t1", "kept")
		if code := h.run(t, args...); code != 2 {
			t.Errorf("%v: exit %d, stderr %q", args, code, h.stderr)
		}
		h.run(t, "list")
		if !strings.Contains(h.stdout.String(), "kept") {
			t.Errorf("%v changed the memo: %q", args, h.stdout)
		}
	}
}

func TestPurgeAsksWithTheNumberOfMemosCopiesTabStatesAndSessionsItDeletes(t *testing.T) {
	state := t.TempDir()
	def := newHarness(t, state, "", "n\n", true)
	work := newHarness(t, state, "work", "", false)
	def.run(t, "append", "--tab", "w1:t1", "a")
	work.run(t, "append", "--tab", "w2:t1", "b")
	k, _ := memo.KeyFor("default", "w1:t2")
	if err := def.app.store.UpdateState(k, func(st *memo.TabState) { st.Cols = 50 }); err != nil {
		t.Fatal(err)
	}
	if _, err := def.app.store.Rescue(k, "unsaved"); err != nil {
		t.Fatal(err)
	}
	def.run(t, "purge")
	if out := def.stdout.String(); !strings.Contains(out, "Delete 2 memos, 1 unsaved copies and 1 tab state(s) in 2 Herdr session(s)?") {
		t.Fatalf("prompt = %q", out)
	}
}

// The record of a memo pane that may be open outlives a purge, and is not something purge deletes.
func TestPurgeWithOnlyTheRecordOfAnOpenMemoPaneLeftSaysThereIsNothingToDelete(t *testing.T) {
	for _, args := range [][]string{{"purge"}, {"purge", "--yes"}} {
		h := newHarness(t, t.TempDir(), "", "y\n", true)
		k, _ := memo.KeyFor("default", "w1:t1")
		if err := h.app.store.UpdateState(k, func(st *memo.TabState) { st.PaneID = "w1:p2" }); err != nil {
			t.Fatal(err)
		}
		if code := h.run(t, args...); code != 0 || h.stdout.String() != "No memos to delete.\n" {
			t.Errorf("%v: exit %d, stdout %q", args, code, h.stdout)
		}
	}
}

// inPane builds the CLI as Herdr runs it in a pane: HERDR_TAB_ID names the tab the pane was started in.
func inPane(t *testing.T, socket, startedIn string) harness {
	t.Helper()
	return inTab(t, socket, map[string]string{"HERDR_PANE_ID": "w1:p1", "HERDR_TAB_ID": startedIn})
}

func memosIn(t *testing.T, h harness) string {
	t.Helper()
	h.run(t, "list")
	return h.stdout.String()
}

// The pane may have moved to another tab since it started, so HERDR_TAB_ID is only a fallback.
func TestAppendWritesToThePanesTabOnlyWhenHerdrSaysWhichOrThatThePaneIsGone(t *testing.T) {
	t.Run("pane moved", func(t *testing.T) {
		srv := herdrtest.Start(t)
		srv.AddPane(herdrtest.Pane{ID: "w1:p1", Tab: "w1:t2"})
		h := inPane(t, srv.Socket, "w1:t1")
		if code := h.run(t, "append", "note"); code != 0 {
			t.Fatalf("exit %d: %s", code, h.stderr)
		}
		if out := memosIn(t, h); !strings.HasPrefix(out, "w1:t2") {
			t.Fatalf("list = %q", out)
		}
	})
	t.Run("pane unknown to Herdr", func(t *testing.T) {
		srv := herdrtest.Start(t)
		h := inPane(t, srv.Socket, "w1:t1")
		if code := h.run(t, "append", "note"); code != 0 {
			t.Fatalf("exit %d: %s", code, h.stderr)
		}
		if out := memosIn(t, h); !strings.HasPrefix(out, "w1:t1") {
			t.Fatalf("list = %q", out)
		}
	})
	t.Run("Herdr not answering", func(t *testing.T) {
		h := inPane(t, filepath.Join(t.TempDir(), "absent.sock"), "w1:t1")
		if code := h.run(t, "append", "note"); code != 1 {
			t.Fatalf("exit %d", code)
		}
		if out := memosIn(t, h); out != "" {
			t.Fatalf("appended to a tab Herdr did not confirm: %q", out)
		}
	})
}

// An answer that does not name the pane's tab leaves the tab unknown: falling back to HERDR_TAB_ID would
// write to the tab the pane started in, which may be another task's.
func TestAppendAndClearRefuseWhenHerdrAnswersWithoutThePanesTab(t *testing.T) {
	answers := map[string]string{
		"no pane":             `{"type":"pane_info"}`,
		"null pane":           `{"type":"pane_info","pane":null}`,
		"pane without its id": `{"type":"pane_info","pane":{"tab_id":"w1:t2","workspace_id":"w1"}}`,
		"pane without a tab":  `{"type":"pane_info","pane":{"pane_id":"w1:p1","workspace_id":"w1"}}`,
		"pane with empty tab": `{"type":"pane_info","pane":{"pane_id":"w1:p1","tab_id":"","workspace_id":"w1"}}`,
	}
	commands := [][]string{{"append", "note"}, {"clear"}}
	for answer, result := range answers {
		for _, command := range commands {
			t.Run(command[0]+" with "+answer, func(t *testing.T) {
				srv := herdrtest.Start(t)
				srv.Answer("pane.get", result)
				h := inPane(t, srv.Socket, "w1:t1")
				h.run(t, "append", "--tab", "w1:t1", "kept")
				if code := h.run(t, command...); code != 1 {
					t.Errorf("exit %d without knowing the pane's tab", code)
				}
				k, _ := memo.KeyFor("default", "w1:t1")
				if body, _ := h.app.store.Load(k); body != "kept\n" {
					t.Errorf("memo of the tab the pane started in = %q", body)
				}
			})
		}
	}
}

func unreadable(t *testing.T, h harness, tab string) {
	t.Helper()
	if os.Geteuid() == 0 {
		t.Skip("root reads a file without read permission")
	}
	h.run(t, "path", "--tab", tab)
	if err := os.Chmod(strings.TrimSpace(h.stdout.String()), 0); err != nil {
		t.Fatal(err)
	}
}

func TestAMemoThatCannotBeReadDoesNotHideTheOthersFromList(t *testing.T) {
	h := newHarness(t, t.TempDir(), "", "", false)
	h.run(t, "append", "--tab", "w1:t1", "unreadable")
	h.run(t, "append", "--tab", "w1:t2", "readable")
	unreadable(t, h, "w1:t1")
	code := h.run(t, "list")
	if out := h.stdout.String(); !strings.Contains(out, "readable") || strings.Contains(out, "unreadable") {
		t.Errorf("list = %q", out)
	}
	if code != 1 || !strings.Contains(h.stderr.String(), "w1:t1") {
		t.Errorf("exit %d, stderr %q", code, h.stderr)
	}
}

func TestListShowsTheUnsavedCopiesOfATabWhoseMemoCannotBeRead(t *testing.T) {
	h := newHarness(t, t.TempDir(), "", "", false)
	h.run(t, "append", "--tab", "w1:t1", "unreadable")
	k, _ := memo.KeyFor("default", "w1:t1")
	path, err := h.app.store.Rescue(k, "unsaved text")
	if err != nil {
		t.Fatal(err)
	}
	unreadable(t, h, "w1:t1")
	if code := h.run(t, "list"); code != 1 {
		t.Errorf("exit %d", code)
	}
	if out := strings.Join(strings.Fields(h.stdout.String()), " "); out != "w1:t1 unsaved copy "+path {
		t.Errorf("list = %q", h.stdout)
	}
}

func TestPurgeDeletesWhatItCanWhenOneTabCannotBeDeleted(t *testing.T) {
	state := t.TempDir()
	def := newHarness(t, state, "", "", false)
	work := newHarness(t, state, "work", "", false)
	def.run(t, "append", "--tab", "w1:t1", "a")
	work.run(t, "append", "--tab", "w2:t1", "b")
	// A folder with a file in it where the tab's state belongs cannot be removed.
	if err := os.MkdirAll(filepath.Join(state, "tabs", "default", "w1_t1.json", "x"), 0o700); err != nil {
		t.Fatal(err)
	}
	if code := def.run(t, "purge", "--yes"); code != 1 {
		t.Fatalf("exit %d, stderr %q", code, def.stderr)
	}
	work.run(t, "list")
	if out := work.stdout.String(); out != "" {
		t.Fatalf("work session's memos left: %q", out)
	}
}

// Herdr runs the pane.exited hook with the context of the exited pane's tab.
func TestTheHookTellsTheUserWhenAShellExitingInTheirTabLeavesOnlyTheMemoPane(t *testing.T) {
	srv := herdrtest.Start(t)
	srv.AddPane(herdrtest.Pane{ID: "w1:p2", Tab: "w1:t1", Label: dock.PaneTitle, Argv: herdrtest.MemoArgv})
	srv.Focus("w1:p2")
	h := inTab(t, srv.Socket, map[string]string{
		"HERDR_PLUGIN_CONTEXT_JSON": `{"tab_id":"w1:t1"}`,
		"HERDR_PLUGIN_EVENT_JSON":   `{"event":"pane_exited","data":{"type":"pane_exited","pane_id":"w1:p1","workspace_id":"w1"}}`,
	})
	if code := h.run(t, "hook", "pane.exited"); code != 0 {
		t.Fatalf("exit %d: %s", code, h.stderr)
	}
	if got := srv.Notifications(); len(got) != 1 {
		t.Errorf("notifications %+v, want one", got)
	}
}

// Herdr starts a popup with the context of the tab the user is in. Opened with --tab for another tab,
// the popup still shows the memo of that other tab.
func TestAPopupOpenedForAnotherTabShowsThatTabsMemo(t *testing.T) {
	srv := herdrtest.Start(t)
	srv.SetLayout(herdr.Rect{Width: 60, Height: 40}) // too narrow for the memo pane
	srv.AddPane(herdrtest.Pane{ID: "w1:p1", Tab: "w1:t1", Rect: herdr.Rect{Width: 60, Height: 40}})
	srv.AddPane(herdrtest.Pane{ID: "w1:p2", Tab: "w1:t2", Rect: herdr.Rect{Width: 60, Height: 40}})
	srv.Focus("w1:p1")
	context := `{"tab_id":"w1:t1","focused_pane_id":"w1:p1"}`
	user := inTab(t, srv.Socket, map[string]string{"HERDR_PLUGIN_CONTEXT_JSON": context})
	if code := user.run(t, "popup", "--tab", "w1:t2"); code != 0 {
		t.Fatalf("exit %d: %s", code, user.stderr)
	}
	popups := srv.Popups()
	if len(popups) != 1 {
		t.Fatalf("popups %+v", popups)
	}
	vars := map[string]string{"HERDR_PLUGIN_CONTEXT_JSON": context}
	for name, value := range popups[0].Env {
		vars[name] = value
	}
	s, err := inTab(t, srv.Socket, vars).app.screen("popup")
	if err != nil {
		t.Fatal(err)
	}
	if s.Key.TabID != "w1:t2" {
		t.Fatalf("the popup shows the memo of %s", s.Key.TabID)
	}
}

// The memo pane and the popup are always opened naming their tab; one started without it, from a tab
// the user is in or was started in, must not show that tab's memo as if it were its own.
func TestTheMemoScreenStartedWithoutItsTabRefusesToOpenAnyMemo(t *testing.T) {
	for _, placement := range []string{"dock", "popup"} {
		h := inTab(t, "", map[string]string{"HERDR_TAB_ID": "w1:t1", "HERDR_PLUGIN_CONTEXT_JSON": `{"tab_id":"w1:t1"}`})
		if s, err := h.app.screen(placement); err == nil {
			t.Errorf("%s opened the memo of %s", placement, s.Key.TabID)
		}
	}
}

func TestTheMemoScreenUsesVimKeysOnlyWhenThePluginConfigTurnsThemOn(t *testing.T) {
	for content, want := range map[string]bool{"vim = true\n": true, "": false} {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "config.toml"), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		h := inTab(t, "", map[string]string{herdr.MemoTabVar: "w1:t1", "HERDR_PLUGIN_CONFIG_DIR": dir})
		s, err := h.app.screen("dock")
		if err != nil {
			t.Fatal(err)
		}
		if got := s.Vim != nil; got != want {
			t.Errorf("config %q: vim keys %v, want %v", content, got, want)
		}
	}
}

// The memo pane runs as long as its tab, so a setting read once at the start would miss a change.
func TestTheMemoPaneReadsTheSettingThatClosesTheTabAsItChanges(t *testing.T) {
	dir := t.TempDir()
	h := inTab(t, "", map[string]string{herdr.MemoTabVar: "w1:t1", "HERDR_PLUGIN_CONFIG_DIR": dir})
	s, err := h.app.screen("dock")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []bool{true, false} {
		content := fmt.Sprintf("close_tab_when_only_memo_left = %v\n", want)
		if err := os.WriteFile(filepath.Join(dir, "config.toml"), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		if got := s.CloseTabWhenOnlyMemoLeft(); got != want {
			t.Errorf("config %q: the memo pane closes the tab %v, want %v", content, got, want)
		}
	}
}

func TestWithTheSettingOnTheHookDoesNotTellOfATabLeftWithOnlyTheMemoPane(t *testing.T) {
	srv := herdrtest.Start(t)
	srv.AddPane(herdrtest.Pane{ID: "w1:p2", Tab: "w1:t1", Label: dock.PaneTitle, Argv: herdrtest.MemoArgv})
	srv.Focus("w1:p2")
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "config.toml"), []byte("close_tab_when_only_memo_left = true\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	h := inTab(t, srv.Socket, map[string]string{
		"HERDR_PLUGIN_CONFIG_DIR":   dir,
		"HERDR_PLUGIN_CONTEXT_JSON": `{"tab_id":"w1:t1"}`,
		"HERDR_PLUGIN_EVENT_JSON":   `{"event":"pane_exited","data":{"type":"pane_exited","pane_id":"w1:p1","workspace_id":"w1"}}`,
	})
	if code := h.run(t, "hook", "pane.exited"); code != 0 {
		t.Fatalf("exit %d: %s", code, h.stderr)
	}
	if got := srv.Notifications(); len(got) != 0 {
		t.Errorf("notifications %+v, want none", got)
	}
}

// inTab builds the CLI as Herdr runs it, with the given variables besides the socket and state folder.
func inTab(t *testing.T, socket string, vars map[string]string) harness {
	t.Helper()
	state, settings := t.TempDir(), t.TempDir()
	env := herdr.ReadEnv(func(name string) string {
		switch name {
		case "HERDR_SOCKET_PATH":
			return socket
		case "HERDR_PLUGIN_STATE_DIR":
			return state
		case "HERDR_PLUGIN_CONFIG_DIR":
			if dir, ok := vars[name]; ok {
				return dir
			}
			return settings
		}
		return vars[name]
	})
	h := harness{stdout: &bytes.Buffer{}, stderr: &bytes.Buffer{}}
	h.app = &app{env: env, store: memo.Store{Root: state}, client: herdr.Client{SocketPath: socket},
		stdin: strings.NewReader(""), stdout: h.stdout, stderr: h.stderr}
	return h
}

// withOpenMemoPane builds a Herdr whose tab w1:t1 shows its memo pane w1:p2 beside the user's pane.
func withOpenMemoPane(t *testing.T) (*herdrtest.Server, harness, memo.Key) {
	t.Helper()
	srv := herdrtest.Start(t)
	srv.SetLayout(herdr.Rect{Width: 120, Height: 40})
	srv.AddPane(herdrtest.Pane{ID: "w1:p1", Tab: "w1:t1", Rect: herdr.Rect{Width: 82, Height: 40}})
	srv.AddPane(herdrtest.Pane{ID: "w1:p2", Tab: "w1:t1", Label: dock.PaneTitle, Argv: herdrtest.MemoArgv, Rect: herdr.Rect{X: 82, Width: 38, Height: 40}})
	h := inTab(t, srv.Socket, nil)
	k, _ := memo.KeyFor("default", "w1:t1")
	h.run(t, "append", "--tab", "w1:t1", "memo")
	if err := h.app.store.UpdateState(k, func(st *memo.TabState) { st.PaneID = "w1:p2" }); err != nil {
		t.Fatal(err)
	}
	return srv, h, k
}

func TestTheToggleAfterAPurgeClosesTheMemoPaneThatWasOpen(t *testing.T) {
	srv, h, k := withOpenMemoPane(t)
	if code := h.run(t, "purge", "--yes"); code != 0 {
		t.Fatalf("purge exit %d: %s", code, h.stderr)
	}
	if body, _ := h.app.store.Load(k); body != "" {
		t.Fatalf("memo after purge = %q", body)
	}
	if code := h.run(t, "toggle", "--tab", "w1:t1"); code != 0 {
		t.Fatalf("toggle exit %d: %s", code, h.stderr)
	}
	for _, p := range srv.Panes() {
		if p.Label == dock.PaneTitle {
			t.Fatalf("memo pane %s is open after the toggle", p.ID)
		}
	}
}

// After a restart the memo pane is a plain shell that only the recorded pane id tells apart from the
// user's panes. Purged before the restart, the record must still close that shell rather than leave it
// beside a new memo pane.
func TestTheToggleAfterAPurgeAndARestartReplacesTheLeftoverShell(t *testing.T) {
	srv := herdrtest.Start(t)
	srv.SetLayout(herdr.Rect{Width: 120, Height: 40})
	// The test Herdr does not lay panes out again after a close, so the user's pane already spans the tab.
	srv.AddPane(herdrtest.Pane{ID: "w1:p1", Tab: "w1:t1", Rect: herdr.Rect{Width: 120, Height: 40}})
	srv.AddPane(herdrtest.Pane{ID: "w1:p2", Tab: "w1:t1", Label: dock.PaneTitle, Argv: [][]string{{"/bin/zsh"}}})
	h := inTab(t, srv.Socket, nil)
	k, _ := memo.KeyFor("default", "w1:t1")
	if err := h.app.store.UpdateState(k, func(st *memo.TabState) { st.PaneID = "w1:p2" }); err != nil {
		t.Fatal(err)
	}
	if code := h.run(t, "purge", "--yes"); code != 0 {
		t.Fatalf("purge exit %d: %s", code, h.stderr)
	}
	if code := h.run(t, "toggle", "--tab", "w1:t1"); code != 0 {
		t.Fatalf("toggle exit %d: %s", code, h.stderr)
	}
	var memoPanes []string
	for _, p := range srv.Panes() {
		if p.Label == dock.PaneTitle {
			memoPanes = append(memoPanes, p.ID)
		}
	}
	if len(memoPanes) != 1 || memoPanes[0] == "w1:p2" {
		t.Fatalf("memo panes after the toggle: %v", memoPanes)
	}
}

// A command holds the session while it runs; its last state write must not bring back what purge deletes.
func TestPurgeWaitsForTheRunningCommand(t *testing.T) {
	h := newHarness(t, t.TempDir(), "", "", false)
	h.run(t, "append", "--tab", "w1:t1", "memo")
	release, holding, purged := make(chan struct{}), make(chan struct{}), make(chan int, 1)
	go func() {
		_ = h.app.store.OneAtATime("default", func() error {
			close(holding)
			<-release
			return nil
		})
	}()
	<-holding
	go func() { purged <- h.app.run([]string{"purge", "--yes"}) }()
	select {
	case <-purged:
		t.Fatal("purge ran while a command held the session")
	case <-time.After(200 * time.Millisecond):
	}
	close(release)
	if code := <-purged; code != 0 {
		t.Fatalf("purge exit %d: %s", code, h.stderr)
	}
}

func TestTaskPutsTheTaskAboveTheMemoAndListShowsTheTask(t *testing.T) {
	h := newHarness(t, t.TempDir(), "", "", false)
	h.run(t, "append", "--tab", "w1:t1", "my note")
	if code := h.run(t, "task", "--tab", "w1:t1", "--", "-", "login", "bug"); code != 0 {
		t.Fatalf("task exit %d: %s", code, h.stderr)
	}
	h.run(t, "path", "--tab", "w1:t1")
	raw, err := os.ReadFile(strings.TrimSpace(h.stdout.String()))
	if err != nil || string(raw) != "## Task\n- login bug\n<!-- end of task -->\nmy note\n" {
		t.Fatalf("memo file = %q, %v", raw, err)
	}
	if out := memosIn(t, h); !strings.Contains(out, "- login bug") {
		t.Fatalf("list = %q", out)
	}
}

func hookPrompt(t *testing.T, h harness, session, prompt string) int {
	t.Helper()
	return hookPromptIn(t, h, session, "", prompt)
}

func hookPromptIn(t *testing.T, h harness, session, cwd, prompt string) int {
	t.Helper()
	event := fmt.Sprintf(`{"session_id":%q,"hook_event_name":"UserPromptSubmit","cwd":%q,"prompt":%q}`, session, cwd, prompt)
	h.app.stdin = strings.NewReader(event)
	return h.run(t, "task-hook")
}

func taskHookHarness(t *testing.T) (harness, func() string) {
	t.Helper()
	h := inTab(t, filepath.Join(t.TempDir(), "absent.sock"), map[string]string{"HERDR_TAB_ID": "w1:t1"})
	return h, func() string {
		t.Helper()
		k, _ := memo.KeyFor("default", "w1:t1")
		body, err := h.app.store.Load(k)
		if err != nil {
			t.Fatal(err)
		}
		return body
	}
}

func TestTheTaskHookWritesTheFirstPromptOfEachSessionAndAsksForASummary(t *testing.T) {
	h, memoText := taskHookHarness(t)
	if code := hookPrompt(t, h, "s1", "fix the login bug"); code != 0 {
		t.Fatalf("exit %d: %s", code, h.stderr)
	}
	if got := memoText(); got != "## Task\nfix the login bug\n<!-- end of task -->\n" {
		t.Fatalf("after the first prompt: %q", got)
	}
	var out struct {
		HookSpecificOutput struct {
			HookEventName     string `json:"hookEventName"`
			AdditionalContext string `json:"additionalContext"`
		} `json:"hookSpecificOutput"`
	}
	if err := json.Unmarshal(h.stdout.Bytes(), &out); err != nil {
		t.Fatalf("stdout %q: %v", h.stdout, err)
	}
	if out.HookSpecificOutput.HookEventName != "UserPromptSubmit" ||
		!strings.Contains(out.HookSpecificOutput.AdditionalContext, "' task --tab w1:t1 --") {
		t.Fatalf("hook output = %+v", out)
	}

	if code := hookPrompt(t, h, "s1", "also update the docs"); code != 0 || h.stdout.Len() != 0 {
		t.Fatalf("second prompt of the session: exit %d, stdout %q", code, h.stdout)
	}
	if got := memoText(); got != "## Task\nfix the login bug\n<!-- end of task -->\n" {
		t.Fatalf("the second prompt of the session changed the task: %q", got)
	}

	hookPrompt(t, h, "s2", "write the release notes")
	if got := memoText(); got != "## Task\nwrite the release notes\n<!-- end of task -->\n" {
		t.Fatalf("a new session's prompt: %q", got)
	}
}

// Two agents in one tab, or an agent starting another, take turns; each would otherwise put its prompt
// back at every turn.
func TestTheTaskHookLeavesTheTaskToTheLatestNewSessionWhenSessionsTakeTurns(t *testing.T) {
	h, memoText := taskHookHarness(t)
	hookPrompt(t, h, "s1", "fix the login bug")
	hookPrompt(t, h, "s2", "write the release notes")
	if code := hookPrompt(t, h, "s1", "also update the docs"); code != 0 || h.stdout.Len() != 0 {
		t.Fatalf("s1 again: exit %d, stdout %q", code, h.stdout)
	}
	if got := memoText(); got != "## Task\nwrite the release notes\n<!-- end of task -->\n" {
		t.Fatalf("memo = %q", got)
	}
}

// Claude Code runs the hook in every terminal, and one outside Herdr has no memo to write to.
func TestTheTaskHookOutsideHerdrWritesNothingAndSucceeds(t *testing.T) {
	h := newHarness(t, t.TempDir(), "", "", false)
	if code := hookPrompt(t, h, "s1", "fix the login bug"); code != 0 || h.stdout.Len() != 0 || h.stderr.Len() != 0 {
		t.Fatalf("exit %d, stdout %q, stderr %q", code, h.stdout, h.stderr)
	}
	if out := memosIn(t, h); out != "" {
		t.Fatalf("list = %q", out)
	}
}

func TestTheTaskHookShowsTheSessionsDirectoryShortenedUnderHomeAndTaskKeepsIt(t *testing.T) {
	t.Setenv("HOME", "/home/me")
	h, memoText := taskHookHarness(t)
	hookPromptIn(t, h, "s1", "/home/me/source/app", "fix the login bug")
	if got := memoText(); got != "## Task\nfix the login bug\nDir: ~/source/app\n<!-- end of task -->\n" {
		t.Fatalf("under home: %q", got)
	}
	if code := h.run(t, "task", "--tab", "w1:t1", "--", "login bug"); code != 0 {
		t.Fatalf("task exit %d: %s", code, h.stderr)
	}
	if got := memoText(); got != "## Task\nlogin bug\nDir: ~/source/app\n<!-- end of task -->\n" {
		t.Fatalf("after the summary: %q", got)
	}
	hookPromptIn(t, h, "s2", "/srv/api", "add the endpoint")
	if got := memoText(); got != "## Task\nadd the endpoint\nDir: /srv/api\n<!-- end of task -->\n" {
		t.Fatalf("outside home: %q", got)
	}
	hookPromptIn(t, h, "s3", "/home/me", "tidy the dotfiles")
	if got := memoText(); got != "## Task\ntidy the dotfiles\nDir: ~\n<!-- end of task -->\n" {
		t.Fatalf("home itself: %q", got)
	}
	hookPromptIn(t, h, "s4", "/home/me2/app", "another user's app")
	if got := memoText(); got != "## Task\nanother user's app\nDir: /home/me2/app\n<!-- end of task -->\n" {
		t.Fatalf("a directory beside home: %q", got)
	}
	hookPromptIn(t, h, "s5", "", "no directory given")
	if got := memoText(); got != "## Task\nno directory given\n<!-- end of task -->\n" {
		t.Fatalf("a session without a directory after one with: %q", got)
	}
}

func hookEdit(t *testing.T, h harness, cwd, path string) int {
	t.Helper()
	event := fmt.Sprintf(`{"session_id":"s1","hook_event_name":"PostToolUse","cwd":%q,"tool_name":"Edit","tool_input":{"file_path":%q}}`, cwd, path)
	h.app.stdin = strings.NewReader(event)
	return h.run(t, "task-hook")
}

func TestTheTaskHookPutsTheChecklistOfAnEditedTasklistBelowTheTaskAndIgnoresOtherFiles(t *testing.T) {
	h, memoText := taskHookHarness(t)
	dir := t.TempDir()
	hookPromptIn(t, h, "s1", "/srv/app", "fix the login bug")
	write := func(name, text string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("tasklist.md", "# Login bug\n- [x] 1-1 reproduce it\n  details\n- [ ] 1-2 fix it\n")
	write("notes.md", "- [ ] not a task of the work\n")
	if code := hookEdit(t, h, "/srv/app", filepath.Join(dir, "notes.md")); code != 0 || h.stdout.Len() != 0 {
		t.Fatalf("another file: exit %d, stdout %q, stderr %q", code, h.stdout, h.stderr)
	}
	if got := memoText(); got != "## Task\nfix the login bug\nDir: /srv/app\n<!-- end of task -->\n" {
		t.Fatalf("after editing another file: %q", got)
	}
	if code := hookEdit(t, h, "/srv/app", filepath.Join(dir, "tasklist.md")); code != 0 || h.stdout.Len() != 0 {
		t.Fatalf("tasklist: exit %d, stdout %q, stderr %q", code, h.stdout, h.stderr)
	}
	if got := memoText(); got != "## Task\nfix the login bug\nDir: /srv/app\n- [x] 1-1 reproduce it\n- [ ] 1-2 fix it\n<!-- end of task -->\n" {
		t.Fatalf("after editing the tasklist: %q", got)
	}
	write("tasklist.md", "- [x] 1-1 reproduce it\n- [x] 1-2 fix it\n")
	if code := hookEdit(t, h, "/srv/app", filepath.Join(dir, "tasklist.md")); code != 0 {
		t.Fatalf("checking an item: exit %d, stderr %q", code, h.stderr)
	}
	if got := memoText(); got != "## Task\nfix the login bug\nDir: /srv/app\n- [x] 1-1 reproduce it\n- [x] 1-2 fix it\n<!-- end of task -->\n" {
		t.Fatalf("after checking an item: %q", got)
	}
}

// The same command goes in two hooks, and a copy put under another event must not take its empty prompt
// for a new task.
func TestTheTaskHookIgnoresEventsOtherThanAPromptAndAToolUse(t *testing.T) {
	h, memoText := taskHookHarness(t)
	hookPrompt(t, h, "s1", "fix the login bug")
	h.app.stdin = strings.NewReader(`{"session_id":"s2","hook_event_name":"Stop","cwd":"/srv/app"}`)
	if code := h.run(t, "task-hook"); code != 0 || h.stdout.Len() != 0 {
		t.Fatalf("exit %d, stdout %q, stderr %q", code, h.stdout, h.stderr)
	}
	if got := memoText(); got != "## Task\nfix the login bug\n<!-- end of task -->\n" {
		t.Fatalf("memo = %q", got)
	}
}

func TestTheTaskHookOutsideHerdrIgnoresATasklistEdit(t *testing.T) {
	h := newHarness(t, t.TempDir(), "", "", false)
	path := filepath.Join(t.TempDir(), "tasklist.md")
	if err := os.WriteFile(path, []byte("- [ ] 1-1 step\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if code := hookEdit(t, h, "/srv/app", path); code != 0 || h.stderr.Len() != 0 {
		t.Fatalf("exit %d, stderr %q", code, h.stderr)
	}
	if out := memosIn(t, h); out != "" {
		t.Fatalf("list = %q", out)
	}
}

func TestTheTaskHookShortensUnderAHomeWrittenWithATrailingSlash(t *testing.T) {
	t.Setenv("HOME", "/home/me/")
	h, memoText := taskHookHarness(t)
	hookPromptIn(t, h, "s1", "/home/me/source/app", "fix the login bug")
	if got := memoText(); got != "## Task\nfix the login bug\nDir: ~/source/app\n<!-- end of task -->\n" {
		t.Fatalf("memo = %q", got)
	}
}
