package dock

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"herdr-memo/internal/herdr"
	"herdr-memo/internal/herdr/herdrtest"
	"herdr-memo/internal/memo"
)

const (
	tab      = "w1:t1"
	userPane = "w1:p1"
	oldMemo  = "w1:p2"
)

// before is what the tab holds when the command runs.
type before int

const (
	noMemo before = iota
	memoOpen
	leftoverShell
)

func tabWith(t *testing.T, width int, b before) (*herdrtest.Server, Controller, memo.Key) {
	t.Helper()
	srv := herdrtest.Start(t)
	srv.SetLayout(herdr.Rect{Width: width, Height: 40})
	srv.AddPane(herdrtest.Pane{ID: userPane, Tab: tab, Rect: herdr.Rect{Width: width, Height: 40}})
	srv.Focus(userPane)
	c := Controller{Client: srv.Client(), Store: memo.Store{Root: t.TempDir()}, Log: io.Discard}
	k, err := memo.KeyFor("default", tab)
	if err != nil {
		t.Fatal(err)
	}
	if b == noMemo {
		return srv, c, k
	}
	argv := herdrtest.MemoArgv
	if b == leftoverShell {
		argv = [][]string{{"/bin/bash"}}
	}
	srv.AddPane(herdrtest.Pane{ID: oldMemo, Tab: tab, Label: PaneTitle, Argv: argv, Rect: herdr.Rect{X: width - 38, Width: 38, Height: 40}})
	// As after an edit: Esc in the memo pane would go back to the user's pane.
	if err := c.Store.UpdateState(k, func(st *memo.TabState) { st.PaneID, st.ReturnPane = oldMemo, userPane }); err != nil {
		t.Fatal(err)
	}
	return srv, c, k
}

// after is what the user sees once the command has run.
type after struct {
	memoPanes      int
	leftoverShells int
	popups         int
	inMemo         bool
	// returnsToUser: Esc in the memo pane takes the keyboard back to the user's pane.
	returnsToUser bool
}

func observe(t *testing.T, srv *herdrtest.Server, c Controller, k memo.Key) after {
	t.Helper()
	var a after
	running, leftover := "", ""
	for _, p := range srv.Panes() {
		switch {
		case p.Tab != tab:
		case len(p.Argv) > 0 && len(p.Argv[0]) > 0 && p.Argv[0][0] == "/bin/bash":
			a.leftoverShells++
			leftover = p.ID
		case p.Label == PaneTitle:
			a.memoPanes++
			running = p.ID
		}
	}
	a.popups = len(srv.Popups())
	a.inMemo = running != "" && srv.Focused() == running
	st := c.Store.LoadState(k)
	// The next command finds the memo through the state: the running pane, or else a leftover to replace.
	if st.PaneID != running && (running != "" || st.PaneID != "" && st.PaneID != leftover) {
		t.Errorf("state points at pane %q, the running memo pane is %q", st.PaneID, running)
	}
	a.returnsToUser = st.ReturnPane == userPane
	return a
}

func TestEachCommandLeavesTheTabWithTheMemoShownAsAsked(t *testing.T) {
	cases := []struct {
		cmd    Command
		before before
		want   after
	}{
		{Toggle, noMemo, after{memoPanes: 1}},
		{Toggle, memoOpen, after{}},
		{Toggle, leftoverShell, after{memoPanes: 1}},
		{Show, noMemo, after{memoPanes: 1}},
		{Show, memoOpen, after{memoPanes: 1, returnsToUser: true}},
		{Show, leftoverShell, after{memoPanes: 1}},
		{Hide, noMemo, after{}},
		{Hide, memoOpen, after{}},
		{Hide, leftoverShell, after{}},
		{Edit, noMemo, after{memoPanes: 1, inMemo: true, returnsToUser: true}},
		{Edit, memoOpen, after{memoPanes: 1, inMemo: true, returnsToUser: true}},
		{Edit, leftoverShell, after{memoPanes: 1, inMemo: true, returnsToUser: true}},
		{Popup, noMemo, after{popups: 1}},
		{Popup, memoOpen, after{memoPanes: 1, popups: 1, returnsToUser: true}},
		{Popup, leftoverShell, after{leftoverShells: 1, popups: 1, returnsToUser: true}},
	}
	names := []string{"no memo", "memo open", "leftover shell"}
	for _, c := range cases {
		t.Run(string(c.cmd)+" with "+names[c.before], func(t *testing.T) {
			srv, ctl, k := tabWith(t, 120, c.before)
			if err := ctl.Run(c.cmd, k, userPane); err != nil {
				t.Fatal(err)
			}
			if got := observe(t, srv, ctl, k); got != c.want {
				t.Errorf("got %+v, want %+v", got, c.want)
			}
		})
	}
}

func TestATabTooNarrowForThePaneShowsThePopupInstead(t *testing.T) {
	for width, want := range map[int]after{77: {popups: 1}, 78: {memoPanes: 1}} {
		srv, ctl, k := tabWith(t, width, noMemo)
		if err := ctl.Run(Toggle, k, userPane); err != nil {
			t.Fatal(err)
		}
		if got := observe(t, srv, ctl, k); got != want {
			t.Errorf("width %d: got %+v, want %+v", width, got, want)
		}
	}
}

// A key pressed while the memo pane's leftover after a restart has the keyboard runs the command with
// the leftover as the caller.
func TestACommandRunFromTheLeftoverOfTheMemoPaneTreatsTheUsersPaneAsTheCaller(t *testing.T) {
	cases := []struct {
		cmd    Command
		before before
		want   after
	}{
		{Toggle, leftoverShell, after{memoPanes: 1}},
		{Edit, leftoverShell, after{memoPanes: 1, inMemo: true, returnsToUser: true}},
		{Show, leftoverShell, after{memoPanes: 1}},
	}
	for _, c := range cases {
		srv, ctl, k := tabWith(t, 120, c.before)
		srv.Focus(oldMemo)
		if err := ctl.Run(c.cmd, k, oldMemo); err != nil {
			t.Errorf("%s: %v", c.cmd, err)
			continue
		}
		if got := observe(t, srv, ctl, k); got != c.want {
			t.Errorf("%s: got %+v, want %+v", c.cmd, got, c.want)
		}
	}
}

func TestAfterARestartOnlyAMemoPaneThatWasOpenComesBack(t *testing.T) {
	cases := map[string]struct {
		before before
		want   after
	}{
		"left open when Herdr quit":        {leftoverShell, after{memoPanes: 1}},
		"closed by hand before Herdr quit": {noMemo, after{}},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			srv, ctl, k := tabWith(t, 120, c.before)
			if c.before == noMemo {
				if err := os.MkdirAll(filepath.Join(ctl.Store.Root, "tabs", "default"), 0o700); err != nil {
					t.Fatal(err)
				}
				// The state still names the pane the user closed with Herdr's own keys.
				state := filepath.Join(ctl.Store.Root, "tabs", "default", "w1_t1.json")
				if err := os.WriteFile(state, []byte(`{"pane_id":"w1:p2"}`), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			if err := ctl.Startup("default"); err != nil {
				t.Fatal(err)
			}
			if got := observe(t, srv, ctl, k); got != c.want {
				t.Errorf("got %+v, want %+v", got, c.want)
			}
		})
	}
}

func TestStartupStillReopensTheMemoPanesWhenTheMemoOfAClosedTabCannotBeDeleted(t *testing.T) {
	srv, ctl, k := tabWith(t, 120, leftoverShell)
	closed, _ := memo.KeyFor("default", "w9:t1")
	if err := ctl.Store.Save(closed, "memo of a closed tab"); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(ctl.Store.Root, "tabs", "default", "w9_t1.json", "x"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := ctl.Startup("default"); err == nil {
		t.Error("startup reported success with a memo it could not delete")
	}
	if got := observe(t, srv, ctl, k); got != (after{memoPanes: 1}) {
		t.Errorf("got %+v, want the memo pane reopened", got)
	}
}

func TestAFailedOpenLeavesTheStateNamingNoClosedPane(t *testing.T) {
	srv, ctl, k := tabWith(t, 120, leftoverShell)
	srv.Fail("plugin.pane.open", "internal")
	if err := ctl.Run(Toggle, k, userPane); err == nil {
		t.Fatal("the failed open was not reported")
	}
	if got := ctl.Store.LoadState(k).PaneID; got != "" {
		t.Fatalf("state names the closed leftover %q", got)
	}
}

func TestTheMemoPaneStaysOpenWhenHerdrDoesNotSayWhatRunsInIt(t *testing.T) {
	answers := map[string]string{
		"no process info":       `{"type":"pane_process_info"}`,
		"no foreground list":    `{"process_info":{"pane_id":"w1:p2"}}`,
		"null foreground list":  `{"process_info":{"pane_id":"w1:p2","foreground_processes":null}}`,
		"empty foreground list": `{"process_info":{"pane_id":"w1:p2","foreground_processes":[]}}`,
		"process without argv": `{"process_info":{"pane_id":"w1:p2","shell_pid":1,"foreground_process_group_id":1,` +
			`"foreground_processes":[{"pid":1,"name":"herdr-memo","argv":null}]}}`,
		"shell and a process without argv": `{"process_info":{"pane_id":"w1:p2","shell_pid":1,"foreground_process_group_id":1,` +
			`"foreground_processes":[{"pid":1,"name":"bash","argv":["/bin/bash"]},{"pid":2,"name":"herdr-memo"}]}}`,
		"no pane's process": `{"process_info":{"pane_id":"w1:p2","foreground_process_group_id":1,` +
			`"foreground_processes":[{"pid":1,"name":"bash","argv":["/bin/bash"]}]}}`,
		"no foreground process group": `{"process_info":{"pane_id":"w1:p2","shell_pid":1,` +
			`"foreground_processes":[{"pid":1,"name":"bash","argv":["/bin/bash"]}]}}`,
	}
	run := map[string]func(Controller, memo.Key) error{
		"toggle":  func(c Controller, k memo.Key) error { return c.Run(Toggle, k, userPane) },
		"show":    func(c Controller, k memo.Key) error { return c.Run(Show, k, userPane) },
		"hide":    func(c Controller, k memo.Key) error { return c.Run(Hide, k, userPane) },
		"edit":    func(c Controller, k memo.Key) error { return c.Run(Edit, k, userPane) },
		"startup": func(c Controller, _ memo.Key) error { return c.Startup("default") },
	}
	for answer, result := range answers {
		for name, do := range run {
			t.Run(name+" with "+answer, func(t *testing.T) {
				srv, ctl, k := tabWith(t, 120, memoOpen)
				srv.Answer("pane.process_info", result)
				if err := do(ctl, k); err == nil {
					t.Error("reported success without knowing what runs in the memo pane")
				}
				if got := observe(t, srv, ctl, k); got.memoPanes != 1 || ctl.Store.LoadState(k).PaneID != oldMemo {
					t.Errorf("memo pane %s closed or forgotten: %+v", oldMemo, got)
				}
			})
		}
	}
}

func TestTheMemoPaneClosesWhenTheMemoRunsBesideAProcessWithoutArgv(t *testing.T) {
	srv, ctl, k := tabWith(t, 120, memoOpen)
	srv.Answer("pane.process_info", `{"process_info":{"pane_id":"w1:p2","shell_pid":2,"foreground_process_group_id":2,"foreground_processes":[`+
		`{"pid":1,"name":"helper"},{"pid":2,"name":"herdr-memo","argv":["/plugins/herdr-memo/bin/herdr-memo","ui","dock"]}]}}`)
	if err := ctl.Run(Toggle, k, userPane); err != nil {
		t.Fatal(err)
	}
	if got := observe(t, srv, ctl, k); got.memoPanes != 0 || got.leftoverShells != 0 {
		t.Errorf("got %+v, want the memo pane closed", got)
	}
}

func TestTheMemoPaneIsKeptWhenHerdrAnswersWithoutTheMemoPanesIDs(t *testing.T) {
	answers := map[string]string{
		"no pane":             `{"type":"pane_info"}`,
		"null pane":           `{"type":"pane_info","pane":null}`,
		"pane without its id": `{"type":"pane_info","pane":{"tab_id":"w1:t1","workspace_id":"w1","label":"herdr-memo"}}`,
		"pane without a tab":  `{"type":"pane_info","pane":{"pane_id":"w1:p2","workspace_id":"w1","label":"herdr-memo"}}`,
		"pane with empty tab": `{"type":"pane_info","pane":{"pane_id":"w1:p2","tab_id":"","workspace_id":"w1","label":"herdr-memo"}}`,
	}
	for answer, result := range answers {
		t.Run("toggle with "+answer, func(t *testing.T) {
			srv, ctl, k := tabWith(t, 120, memoOpen)
			srv.Answer("pane.get", result)
			if err := ctl.Run(Toggle, k, userPane); err == nil {
				t.Error("reported success without knowing where the memo pane is")
			}
			if got := observe(t, srv, ctl, k); got.memoPanes != 1 || ctl.Store.LoadState(k).PaneID != oldMemo {
				t.Errorf("memo pane %s closed, doubled or forgotten: %+v", oldMemo, got)
			}
		})
	}
}

func TestAPopupWritesNoState(t *testing.T) {
	_, ctl, k := tabWith(t, 120, noMemo)
	if err := ctl.Run(Popup, k, userPane); err != nil {
		t.Fatal(err)
	}
	if keys, _ := ctl.Store.Keys("default"); len(keys) != 0 {
		t.Fatalf("state written for %v", keys)
	}
}

// tabWithPanes builds a tab of the given user panes. A returnPane also opens the memo pane, with Esc returning there.
func tabWithPanes(t *testing.T, users []herdrtest.Pane, returnPane string) (*herdrtest.Server, Controller, memo.Key) {
	t.Helper()
	srv := herdrtest.Start(t)
	srv.SetLayout(herdr.Rect{Width: 120, Height: 40})
	for _, p := range users {
		srv.AddPane(p)
	}
	c := Controller{Client: srv.Client(), Store: memo.Store{Root: t.TempDir()}, Log: io.Discard}
	k, err := memo.KeyFor("default", tab)
	if err != nil {
		t.Fatal(err)
	}
	if returnPane == "" {
		return srv, c, k
	}
	srv.AddPane(herdrtest.Pane{ID: oldMemo, Tab: tab, Label: PaneTitle, Argv: herdrtest.MemoArgv, Rect: herdr.Rect{X: 82, Width: 38, Height: 40}})
	if err := c.Store.UpdateState(k, func(st *memo.TabState) { st.PaneID, st.ReturnPane = oldMemo, returnPane }); err != nil {
		t.Fatal(err)
	}
	return srv, c, k
}

var stacked = []herdrtest.Pane{
	{ID: userPane, Tab: tab, Rect: herdr.Rect{Width: 120, Height: 20}},
	{ID: "w1:p3", Tab: tab, Rect: herdr.Rect{Y: 20, Width: 120, Height: 20}},
}

// tabOfOnly builds a tab whose one pane is the memo pane or its leftover, as when the user's shell beside
// it exited. Another tab of the workspace still has a pane.
func tabOfOnly(t *testing.T, b before) (*herdrtest.Server, Controller, memo.Key) {
	t.Helper()
	srv, c, k := tabWithPanes(t, []herdrtest.Pane{{ID: "w1:p3", Tab: "w1:t2", Rect: herdr.Rect{Width: 120, Height: 40}}}, "")
	argv := herdrtest.MemoArgv
	if b == leftoverShell {
		argv = [][]string{{"/bin/bash"}}
	}
	srv.AddPane(herdrtest.Pane{ID: oldMemo, Tab: tab, Label: PaneTitle, Argv: argv, Rect: herdr.Rect{Width: 120, Height: 40}})
	srv.Focus(oldMemo)
	if err := c.Store.UpdateState(k, func(st *memo.TabState) { st.PaneID, st.ReturnPane = oldMemo, userPane }); err != nil {
		t.Fatal(err)
	}
	return srv, c, k
}

var wantOnlyMemoLeft = herdr.Notification{
	Title: "Only the memo is left in this tab",
	Body:  "Split a pane to keep working here, or close the tab. Closing the tab deletes the memo too.",
	Sound: "none",
}

// Herdr closes a tab with its last pane, and the closed tab takes its memo with it.
func TestTheLastPaneOfTheTabIsNotClosedAndTheUserIsToldWhy(t *testing.T) {
	cases := []struct {
		cmd    Command
		before before
	}{
		{Hide, memoOpen},
		{Toggle, memoOpen},
	}
	for _, c := range cases {
		t.Run(string(c.cmd), func(t *testing.T) {
			srv, ctl, k := tabOfOnly(t, c.before)
			err := ctl.Run(c.cmd, k, oldMemo)
			if err == nil || !strings.Contains(err.Error(), "last pane in the tab") {
				t.Errorf("error %v, want one saying the memo pane is the last pane in the tab", err)
			}
			if got := observe(t, srv, ctl, k); got.memoPanes != 1 {
				t.Errorf("got %+v, want %s left open", got, oldMemo)
			}
			if got := ctl.Store.LoadState(k); !reflect.DeepEqual(got, memo.TabState{PaneID: oldMemo, ReturnPane: userPane}) {
				t.Errorf("state %+v changed", got)
			}
			if got := srv.Notifications(); len(got) != 1 || got[0] != wantOnlyMemoLeft {
				t.Errorf("notifications %+v, want only %+v", got, wantOnlyMemoLeft)
			}
		})
	}
}

func TestANotificationHerdrDoesNotShowGoesToTheLogAndTheMemoPaneStillStays(t *testing.T) {
	answers := map[string]func(*herdrtest.Server){
		"rate limited": func(srv *herdrtest.Server) {
			srv.Answer("notification.show", `{"type":"notification_show","shown":false,"reason":"rate_limited"}`)
		},
		"refused": func(srv *herdrtest.Server) { srv.Fail("notification.show", "unknown_method") },
	}
	for name, answer := range answers {
		t.Run(name, func(t *testing.T) {
			srv, ctl, k := tabOfOnly(t, memoOpen)
			answer(srv)
			var log strings.Builder
			ctl.Log = &log
			err := ctl.Run(Hide, k, oldMemo)
			if err == nil || !strings.Contains(err.Error(), "last pane in the tab") || strings.Contains(err.Error(), "notification") {
				t.Errorf("error %v, want only the one saying the memo pane is the last pane in the tab", err)
			}
			if !strings.Contains(log.String(), "only the memo is left") {
				t.Errorf("log %q does not say the notification was not shown", log.String())
			}
			if got := observe(t, srv, ctl, k); got.memoPanes != 1 {
				t.Errorf("got %+v, want %s left open", got, oldMemo)
			}
		})
	}
}

// The shell the memo pane left after a restart cannot close as the last pane of its tab, so it stays and
// the command goes on as if the memo were closed. Run with --tab, the command has no calling pane.
func TestALeftoverShellThatIsTheLastPaneOfTheTabStaysAndTheCommandActsAsIfTheMemoWereClosed(t *testing.T) {
	cases := []struct {
		cmd  Command
		want after
	}{
		{Toggle, after{memoPanes: 1, leftoverShells: 1}},
		{Show, after{memoPanes: 1, leftoverShells: 1}},
		{Edit, after{memoPanes: 1, leftoverShells: 1, inMemo: true}},
		{Hide, after{leftoverShells: 1}},
		{Popup, after{leftoverShells: 1, popups: 1}},
		{Restore, after{memoPanes: 1, leftoverShells: 1}},
	}
	for _, c := range cases {
		for _, caller := range []string{oldMemo, ""} {
			if c.cmd == Restore && caller != "" {
				continue
			}
			t.Run(fmt.Sprintf("%s from %q", c.cmd, caller), func(t *testing.T) {
				srv, ctl, k := tabOfOnly(t, leftoverShell)
				var err error
				if c.cmd == Restore {
					err = ctl.Startup("default")
				} else {
					err = ctl.Run(c.cmd, k, caller)
				}
				if err != nil {
					t.Fatal(err)
				}
				if got := observe(t, srv, ctl, k); got != c.want {
					t.Errorf("got %+v, want %+v", got, c.want)
				}
			})
		}
	}
}

// A user who works on in the kept shell, and splits it, must not lose it to a later command as the memo's
// leftover.
func TestAShellKeptAsTheLastPaneOfTheTabIsNotClosedByALaterCommand(t *testing.T) {
	for _, first := range []Command{Hide, Toggle, Show, Edit, Popup, Restore} {
		for _, next := range []Command{Hide, Toggle} {
			t.Run(string(first)+" then "+string(next), func(t *testing.T) {
				srv, ctl, k := tabOfOnly(t, leftoverShell)
				var err error
				if first == Restore {
					err = ctl.Startup("default")
				} else {
					err = ctl.Run(first, k, oldMemo)
				}
				if err != nil {
					t.Fatal(err)
				}
				srv.AddPane(herdrtest.Pane{ID: "w1:p4", Tab: tab, Rect: herdr.Rect{Y: 20, Width: 120, Height: 20}})
				if err := ctl.Run(next, k, oldMemo); err != nil {
					t.Fatal(err)
				}
				if got := observe(t, srv, ctl, k); got.leftoverShells != 1 {
					t.Errorf("got %+v, want the kept shell still open", got)
				}
			})
		}
	}
}

// A program without argv in the kept shell must not stop the next command: once kept, the shell is one
// of the user's panes, and what runs in it says nothing about the memo.
func TestAShellKeptAsTheLastPaneOfTheTabDoesNotStopLaterCommandsWhenAProgramWithoutArgvRunsInIt(t *testing.T) {
	srv, ctl, k := tabOfOnly(t, leftoverShell)
	if err := ctl.Run(Hide, k, ""); err != nil {
		t.Fatal(err)
	}
	srv.RunInFront(oldMemo, [][]string{{}})
	if err := ctl.Run(Show, k, ""); err != nil {
		t.Fatal(err)
	}
	if got := observe(t, srv, ctl, k); got.memoPanes != 1 {
		t.Errorf("got %+v, want the memo shown", got)
	}
}

func TestALeftoverShellRunningAProgramTheUserStartedStaysAndTheCommandActsAsIfTheMemoWereClosed(t *testing.T) {
	cases := []struct {
		cmd  Command
		want after
	}{
		{Toggle, after{memoPanes: 1}},
		{Show, after{memoPanes: 1}},
		{Hide, after{}},
		{Edit, after{memoPanes: 1, inMemo: true, returnsToUser: true}},
		{Restore, after{memoPanes: 1}},
	}
	for _, c := range cases {
		t.Run(string(c.cmd), func(t *testing.T) {
			srv, ctl, k := tabWith(t, 120, leftoverShell)
			srv.RunInFront(oldMemo, [][]string{{"vim", "notes.md"}})
			var err error
			if c.cmd == Restore {
				err = ctl.Startup("default")
			} else {
				err = ctl.Run(c.cmd, k, userPane)
			}
			if err != nil {
				t.Fatal(err)
			}
			panes := srv.Panes()
			i := slices.IndexFunc(panes, func(p herdrtest.Pane) bool { return p.ID == oldMemo })
			if i < 0 {
				t.Fatalf("the shell running vim was closed")
			}
			if panes[i].Label == PaneTitle || ctl.Store.LoadState(k).PaneID == oldMemo {
				t.Errorf("the shell running vim is still taken for the memo: label %q, state names %q", panes[i].Label, ctl.Store.LoadState(k).PaneID)
			}
			if got := observe(t, srv, ctl, k); got != c.want {
				t.Errorf("got %+v, want %+v", got, c.want)
			}
		})
	}
}

// A labelled shell the state does not name, such as one left after a restart by a memo pane whose open got
// no answer, may run a program whose argv Herdr does not give. The program is not the memo.
func TestALabelledShellRunningAProgramWithoutArgvDoesNotStopTheMemoFromOpening(t *testing.T) {
	srv, ctl, k := tabWith(t, 120, noMemo)
	srv.AddPane(herdrtest.Pane{ID: "w1:p5", Tab: tab, Label: PaneTitle, Argv: [][]string{{}}, ProgramInFront: true,
		Rect: herdr.Rect{Y: 20, Width: 120, Height: 20}})
	if err := ctl.Run(Toggle, k, userPane); err != nil {
		t.Fatal(err)
	}
	if got := ctl.Store.LoadState(k).PaneID; got == "" || got == "w1:p5" {
		t.Errorf("state names %q, want the memo pane opened", got)
	}
}

// After a restart Herdr may give the kept shell the id of a memo pane opened later, and the state then
// names the shell again. It is not that memo pane's leftover, so it is not closed.
func TestAShellKeptAsTheLastPaneOfTheTabIsNotClosedWhenTheStateNamesItAgain(t *testing.T) {
	for _, cmd := range []Command{Toggle, Show, Hide, Edit} {
		t.Run(string(cmd), func(t *testing.T) {
			srv, ctl, k := tabOfOnly(t, leftoverShell)
			if err := ctl.Run(Hide, k, ""); err != nil {
				t.Fatal(err)
			}
			srv.AddPane(herdrtest.Pane{ID: "w1:p4", Tab: tab, Rect: herdr.Rect{Y: 20, Width: 120, Height: 20}})
			if err := ctl.Store.UpdateState(k, func(st *memo.TabState) { st.PaneID = oldMemo }); err != nil {
				t.Fatal(err)
			}
			if err := ctl.Run(cmd, k, "w1:p4"); err != nil {
				t.Fatal(err)
			}
			if got := observe(t, srv, ctl, k); got.leftoverShells != 1 {
				t.Errorf("got %+v, want the kept shell still open", got)
			}
		})
	}
}

// The shell is kept only once it no longer carries the memo's label; until then it stays the memo's
// leftover, and the next command tries again.
func TestAShellWhoseMemoLabelCannotBeRemovedIsNotKept(t *testing.T) {
	srv, ctl, k := tabOfOnly(t, leftoverShell)
	srv.Fail("pane.rename", "internal")
	if err := ctl.Run(Show, k, ""); err == nil {
		t.Error("reported success with the shell still labelled as the memo")
	}
	if got := observe(t, srv, ctl, k); got.memoPanes != 0 || ctl.Store.LoadState(k).PaneID != oldMemo {
		t.Errorf("got %+v and state %q, want nothing opened and the shell still recorded", got, ctl.Store.LoadState(k).PaneID)
	}
}

// The shell left by a memo pane the state never named (its open got no answer) still has the memo's label,
// but it is one of the user's panes: a command run with --tab opens the memo from it.
func TestACommandRunWithTabUsesAShellTheMemoNoLongerOwnsAsTheUsersPane(t *testing.T) {
	cases := map[Command]after{
		Show:   {memoPanes: 1, leftoverShells: 1},
		Toggle: {memoPanes: 1, leftoverShells: 1},
		Edit:   {memoPanes: 1, leftoverShells: 1, inMemo: true},
		Popup:  {leftoverShells: 1, popups: 1},
	}
	for cmd, want := range cases {
		t.Run(string(cmd), func(t *testing.T) {
			srv, ctl, k := tabOfOnly(t, leftoverShell)
			if err := ctl.Store.UpdateState(k, func(st *memo.TabState) { st.PaneID, st.ReturnPane = "", "" }); err != nil {
				t.Fatal(err)
			}
			if err := ctl.Run(cmd, k, ""); err != nil {
				t.Fatal(err)
			}
			if got := observe(t, srv, ctl, k); got != want {
				t.Errorf("got %+v, want %+v", got, want)
			}
		})
	}
}

// The popup sits over the session, not in the tab, so it needs no other pane.
func TestThePopupOpensInATabWithOnlyTheMemoPane(t *testing.T) {
	srv, ctl, k := tabOfOnly(t, memoOpen)
	if err := ctl.Run(Popup, k, oldMemo); err != nil {
		t.Fatal(err)
	}
	if got := observe(t, srv, ctl, k); got != (after{memoPanes: 1, popups: 1, inMemo: true, returnsToUser: true}) {
		t.Errorf("got %+v", got)
	}
}

func TestThePopupOpensAndLogsWhyWhenHerdrRefusesARequestOverTheMemoPaneOrTheTabsPanes(t *testing.T) {
	cases := map[string]struct {
		refused string
		before  before
		program []string
	}{
		"the recorded memo pane":                              {"pane.get", memoOpen, nil},
		"the processes of the recorded memo pane":             {"pane.process_info", memoOpen, nil},
		"the panes of the tab":                                {"pane.list", noMemo, nil},
		"a new label for a shell kept for the user's program": {"pane.rename", leftoverShell, []string{"vim", "notes.md"}},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			srv, ctl, k := tabWith(t, 120, tc.before)
			if tc.program != nil {
				srv.RunInFront(oldMemo, [][]string{tc.program})
			}
			var log strings.Builder
			ctl.Log = &log
			srv.Fail(tc.refused, "internal")
			if err := ctl.Run(Popup, k, userPane); err != nil {
				t.Fatal(err)
			}
			if got := srv.Popups(); len(got) != 1 {
				t.Errorf("popups %+v, want one", got)
			}
			if !strings.Contains(log.String(), "internal") {
				t.Errorf("log %q, want the refusal in it", log.String())
			}
		})
	}
}

// Without the tab's full pane list, the memo pane may be the last pane of the tab.
func TestTheMemoPaneIsNotClosedWhenHerdrAnswersWithoutTheTabsPanes(t *testing.T) {
	answers := map[string]string{
		"no pane list":       `{"type":"pane_list"}`,
		"null pane list":     `{"type":"pane_list","panes":null}`,
		"pane without a tab": `{"type":"pane_list","panes":[{"pane_id":"w1:p1","workspace_id":"w1"}]}`,
	}
	for answer, result := range answers {
		t.Run(answer, func(t *testing.T) {
			srv, ctl, k := tabWith(t, 120, memoOpen)
			srv.Answer("pane.list", result)
			if err := ctl.Run(Hide, k, userPane); err == nil {
				t.Error("reported the memo pane closed without knowing the tab's panes")
			}
			if got := observe(t, srv, ctl, k); got.memoPanes != 1 || ctl.Store.LoadState(k).PaneID != oldMemo {
				t.Errorf("memo pane %s closed or forgotten: %+v", oldMemo, got)
			}
		})
	}
}

// Pressed in the memo pane, the edit key acts as Esc does and leaves the memo pane open.
func TestEditFromTheMemoPaneTakesTheKeyboardBackToThePaneItCameFromOrElseToItsLeftNeighbor(t *testing.T) {
	for returnTo, want := range map[string]string{"w1:p3": "w1:p3", "": userPane} {
		srv, ctl, k := tabWith(t, 120, memoOpen)
		srv.Move(userPane, herdr.Rect{Width: 82, Height: 40})
		srv.AddPane(herdrtest.Pane{ID: "w1:p3", Tab: tab, Rect: herdr.Rect{Y: 40, Width: 120, Height: 10}})
		if err := ctl.Store.UpdateState(k, func(st *memo.TabState) { st.ReturnPane = returnTo }); err != nil {
			t.Fatal(err)
		}
		srv.Focus(oldMemo)
		if err := ctl.Run(Edit, k, oldMemo); err != nil {
			t.Fatalf("return to %q: %v", returnTo, err)
		}
		if got := srv.Focused(); got != want {
			t.Errorf("return to %q: focus on %q, want %q", returnTo, got, want)
		}
		if got := observe(t, srv, ctl, k); got.memoPanes != 1 {
			t.Errorf("return to %q: %d memo panes", returnTo, got.memoPanes)
		}
	}
}

// A pane moved to another tab after the memo was opened from it is no longer where the user came
// from; going there would switch tabs.
func TestEditFromTheMemoPaneStaysInTheTabWhenThePaneItCameFromMovedAway(t *testing.T) {
	srv, ctl, k := tabWith(t, 120, memoOpen)
	srv.Move(userPane, herdr.Rect{Width: 82, Height: 40})
	srv.AddPane(herdrtest.Pane{ID: "w1:p3", Tab: "w1:t2", Rect: herdr.Rect{Width: 120, Height: 40}})
	if err := ctl.Store.UpdateState(k, func(st *memo.TabState) { st.ReturnPane = "w1:p3" }); err != nil {
		t.Fatal(err)
	}
	srv.Focus(oldMemo)
	if err := ctl.Run(Edit, k, oldMemo); err != nil {
		t.Fatal(err)
	}
	if got := srv.Focused(); got != userPane {
		t.Errorf("focus on %q, want the memo's left neighbor %q", got, userPane)
	}
}

// Without an answer about the pane, going to the left neighbor instead could leave the keyboard in
// another pane than the user expects; the failure is reported instead.
func TestReturningFocusReportsAPaneLookupWithoutAnAnswer(t *testing.T) {
	srv, ctl, _ := tabWith(t, 120, memoOpen)
	srv.AddPane(herdrtest.Pane{ID: "w1:p3", Tab: tab, Rect: herdr.Rect{Y: 40, Width: 120, Height: 10}})
	srv.Focus(oldMemo)
	srv.Silence("pane.get")
	if err := ReturnFocus(ctl.Client, tab, oldMemo, "w1:p3"); err == nil {
		t.Error("reported the keyboard back without knowing where the pane is")
	}
	if got := srv.Focused(); got != oldMemo {
		t.Errorf("focus moved to %q", got)
	}
}

// Run with --tab, the command has no calling pane; the pane the user is in stands for it.
func TestWithoutACallingPaneEditRecordsTheFocusedPaneAsTheReturnPane(t *testing.T) {
	srv, ctl, k := tabWithPanes(t, stacked, "")
	srv.Focus("w1:p3")
	if err := ctl.Run(Edit, k, ""); err != nil {
		t.Fatal(err)
	}
	if got := ctl.Store.LoadState(k).ReturnPane; got != "w1:p3" {
		t.Fatalf("Esc returns to %q", got)
	}
}

// A command run with --tab opens the popup for the tab it names, not for the tab the user is in. The
// named tab is too narrow for the memo pane, so each command shows the memo as a popup.
func TestThePopupOpensTheMemoOfTheTabTheCommandIsForNotOfTheTabTheUserIsIn(t *testing.T) {
	for _, cmd := range []Command{Popup, Toggle, Show, Edit} {
		srv, ctl, k := tabWith(t, 77, noMemo)
		srv.AddPane(herdrtest.Pane{ID: "w1:p3", Tab: "w1:t2", Rect: herdr.Rect{Width: 77, Height: 40}})
		srv.Focus("w1:p3")
		if err := ctl.Run(cmd, k, ""); err != nil {
			t.Errorf("%s: %v", cmd, err)
			continue
		}
		popups := srv.Popups()
		if len(popups) != 1 || popups[0].Env[herdr.MemoTabVar] != tab {
			t.Errorf("%s: popups %+v, want one showing the memo of %s", cmd, popups, tab)
		}
	}
}

// A toggle in a tab too narrow for the memo pane opens a popup of the same size as the popup command.
func TestThePopupTakesAShareOfTheScreenButIsNoNarrowerThanTheMemo(t *testing.T) {
	cases := []struct {
		cmd       Command
		width     int
		wantWidth string
	}{
		{Popup, 200, "60%"},
		{Popup, 65, "60%"},
		{Popup, 64, "39"},
		{Toggle, 65, "60%"},
		{Toggle, 64, "39"},
	}
	for _, c := range cases {
		srv, ctl, k := tabWith(t, c.width, noMemo)
		if err := ctl.Run(c.cmd, k, userPane); err != nil {
			t.Errorf("%s on %d columns: %v", c.cmd, c.width, err)
			continue
		}
		popups := srv.Popups()
		if len(popups) != 1 {
			t.Errorf("%s on %d columns: %d popups", c.cmd, c.width, len(popups))
			continue
		}
		if got := fmt.Sprint(popups[0].Width, " x ", popups[0].Height); got != c.wantWidth+" x 70%" {
			t.Errorf("%s on %d columns: popup %s, want %s x 70%%", c.cmd, c.width, got, c.wantWidth)
		}
	}
}

// Without the new pane's id the state would name no pane, and the next toggle would open a second one.
func TestAnOpenAnsweredWithoutThePanesIDIsReportedAsFailed(t *testing.T) {
	answers := map[string]string{
		"no plugin pane":      `{"type":"plugin_pane_opened"}`,
		"no pane":             `{"type":"plugin_pane_opened","plugin_pane":{}}`,
		"pane without its id": `{"type":"plugin_pane_opened","plugin_pane":{"pane":{}}}`,
	}
	for answer, result := range answers {
		t.Run(answer, func(t *testing.T) {
			srv, ctl, k := tabWith(t, 120, noMemo)
			srv.Answer("plugin.pane.open", result)
			if err := ctl.Run(Toggle, k, userPane); err == nil {
				t.Error("reported the memo pane open without knowing which pane it is")
			}
		})
	}
}

// Without the screen's width, or the pane's place on it, a command cannot tell whether the memo pane
// fits, and would open a popup in a tab with room for the pane.
func TestACommandThatCannotReadTheLayoutOpensNothing(t *testing.T) {
	answers := map[string]string{
		"no layout":           `{"type":"pane_layout"}`,
		"null layout":         `{"type":"pane_layout","layout":null}`,
		"layout without area": `{"type":"pane_layout","layout":{"panes":[],"splits":[]}}`,
		"area without width":  `{"type":"pane_layout","layout":{"area":{"x":0,"y":0,"width":0,"height":40},"panes":[],"splits":[]}}`,
		"no panes":            `{"type":"pane_layout","layout":{"area":{"x":0,"y":0,"width":120,"height":40},"panes":[],"splits":[]}}`,
		"another pane only":   `{"type":"pane_layout","layout":{"area":{"x":0,"y":0,"width":120,"height":40},"panes":[{"pane_id":"w1:p9","rect":{"x":0,"y":0,"width":120,"height":40}}],"splits":[]}}`,
	}
	for answer, result := range answers {
		for _, cmd := range []Command{Toggle, Popup} {
			t.Run(string(cmd)+" with "+answer, func(t *testing.T) {
				srv, ctl, k := tabWith(t, 120, noMemo)
				srv.Answer("pane.layout", result)
				if err := ctl.Run(cmd, k, userPane); err == nil {
					t.Error("reported success without knowing the screen's width")
				}
				if got := observe(t, srv, ctl, k); got != (after{}) {
					t.Errorf("opened %+v", got)
				}
			})
		}
	}
}

// An open whose answer never came, or that ended before the state was written, leaves a running memo
// pane the state does not name. The next command uses that pane instead of opening a second one.
func TestAMemoPaneTheStateDoesNotNameIsUsedInsteadOfOpeningASecond(t *testing.T) {
	for cmd, want := range map[Command]after{Toggle: {}, Show: {memoPanes: 1}} {
		t.Run(string(cmd), func(t *testing.T) {
			srv, ctl, k := tabWith(t, 120, noMemo)
			srv.Silence("plugin.pane.open")
			if err := ctl.Run(Toggle, k, userPane); err == nil {
				t.Fatal("the open without an answer was reported done")
			}
			if err := ctl.Run(cmd, k, userPane); err != nil {
				t.Fatal(err)
			}
			if got := observe(t, srv, ctl, k); got != want {
				t.Errorf("got %+v, want %+v", got, want)
			}
		})
	}
}

func TestTheMemoPaneOfAnotherTabIsNotTakenForThisTabs(t *testing.T) {
	srv, ctl, k := tabWith(t, 120, noMemo)
	other := herdrtest.Pane{ID: "w1:p9", Tab: "w1:t2", Label: PaneTitle, Argv: herdrtest.MemoArgv}
	srv.AddPane(other)
	if err := ctl.Run(Toggle, k, userPane); err != nil {
		t.Fatal(err)
	}
	if got := observe(t, srv, ctl, k); got != (after{memoPanes: 1}) {
		t.Errorf("got %+v, want the memo pane of %s opened", got, tab)
	}
	if got := ctl.Store.LoadState(k).PaneID; got == other.ID {
		t.Errorf("state names the memo pane of %s", other.Tab)
	}
}

// A pane list Herdr did not give in full could leave out the memo pane, and the command would show the
// memo a second time.
func TestTheMemoIsNotShownAgainWhenHerdrAnswersWithoutThePaneList(t *testing.T) {
	answers := map[string]string{
		"no pane list":       `{"type":"pane_list"}`,
		"null pane list":     `{"type":"pane_list","panes":null}`,
		"pane without a tab": `{"type":"pane_list","panes":[{"pane_id":"w1:p100","workspace_id":"w1","label":"herdr-memo"}]}`,
		"pane without an id": `{"type":"pane_list","panes":[{"tab_id":"w1:t1","workspace_id":"w1","label":"herdr-memo"}]}`,
	}
	for answer, result := range answers {
		t.Run(answer, func(t *testing.T) {
			srv, ctl, k := tabWith(t, 120, noMemo)
			srv.Silence("plugin.pane.open")
			_ = ctl.Run(Toggle, k, userPane)
			srv.Answer("pane.list", result)
			if err := ctl.Run(Toggle, k, userPane); err == nil {
				t.Error("reported success without knowing the tab's panes")
			}
			if memoPanes, popups := len(srv.Panes())-1, len(srv.Popups()); memoPanes != 1 || popups != 0 {
				t.Errorf("%d memo panes, %d popups", memoPanes, popups)
			}
		})
	}
}

// Before a client attaches, the layout may have no pane reaching the right edge to open the memo
// beside, and a popup would cover a session nobody sees yet.
func TestAMemoPaneComingBackAfterARestartNeverOpensAsAPopup(t *testing.T) {
	srv, ctl, k := tabWith(t, 120, leftoverShell)
	srv.Answer("pane.layout", `{"type":"pane_layout","layout":{"area":{"x":0,"y":0,"width":120,"height":40},`+
		`"panes":[{"pane_id":"w1:p1","rect":{"x":0,"y":0,"width":60,"height":40}}],"splits":[]}}`)
	if err := ctl.Startup("default"); err == nil {
		t.Error("reported the memo pane back without a pane to open it beside")
	}
	if got := observe(t, srv, ctl, k); got.popups != 0 || got.memoPanes != 0 {
		t.Errorf("got %+v, want nothing opened", got)
	}
}
