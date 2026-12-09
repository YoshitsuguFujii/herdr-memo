package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"herdr-memo/internal/herdr"
	"herdr-memo/internal/memo"
)

type harness struct {
	app            *app
	stdout, stderr *bytes.Buffer
}

// newHarness builds the CLI for one Herdr session whose socket does not answer.
func newHarness(t *testing.T, stateDir, session string, stdin string, interactive bool) harness {
	t.Helper()
	socket := filepath.Join(t.TempDir(), "herdr.sock")
	if session != "" {
		socket = filepath.Join(t.TempDir(), "sessions", session, "herdr.sock")
	}
	env := herdr.ReadEnv(func(name string) string {
		switch name {
		case "HERDR_SOCKET_PATH":
			return socket
		case "HERDR_PLUGIN_STATE_DIR":
			return stateDir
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

			if code := def.run(t, c.args...); code != c.wantCode {
				t.Fatalf("exit %d, stderr %q", code, def.stderr)
			}
			remaining := 0
			for _, h := range []harness{def, work} {
				h.run(t, "list")
				remaining += strings.Count(h.stdout.String(), "\n")
			}
			if c.wantDeleted && remaining != 0 || !c.wantDeleted && remaining != 2 {
				t.Fatalf("memos left = %d", remaining)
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
	if code := h.run(t, "append", "--tab", "w1:t1", "--", "--yes", "-y", "--tab", "x"); code != 0 {
		t.Fatalf("exit %d: %s", code, h.stderr)
	}
	h.run(t, "path", "--tab", "w1:t1")
	raw, _ := os.ReadFile(strings.TrimSpace(h.stdout.String()))
	if string(raw) != "--yes -y --tab x\n" {
		t.Fatalf("memo = %q", raw)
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

func TestPurgeAsksWithTheNumberOfMemosAndTabStatesItDeletes(t *testing.T) {
	state := t.TempDir()
	def := newHarness(t, state, "", "n\n", true)
	work := newHarness(t, state, "work", "", false)
	def.run(t, "append", "--tab", "w1:t1", "a")
	work.run(t, "append", "--tab", "w2:t1", "b")
	k, _ := memo.KeyFor("default", "w1:t2")
	if err := def.app.store.UpdateState(k, func(st *memo.TabState) { st.Cols = 50 }); err != nil {
		t.Fatal(err)
	}
	def.run(t, "purge")
	if out := def.stdout.String(); !strings.Contains(out, "Delete 2 memos and 1 tab state(s) in 2 Herdr session(s)?") {
		t.Fatalf("prompt = %q", out)
	}
}
