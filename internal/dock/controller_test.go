package dock

import (
	"fmt"
	"os"
	"path/filepath"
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

// tabWith builds a tab whose user pane is width columns wide, with the memo pane in the given state.
func tabWith(t *testing.T, width int, b before) (*herdrtest.Server, Controller, memo.Key) {
	t.Helper()
	srv := herdrtest.Start(t)
	srv.SetLayout(herdr.Rect{Width: width, Height: 40})
	srv.SetTabs(tab)
	srv.AddPane(herdrtest.Pane{ID: userPane, Tab: tab, Rect: herdr.Rect{Width: width, Height: 40}})
	srv.Focus(userPane)
	c := Controller{Client: srv.Client(), Store: memo.Store{Root: t.TempDir()}}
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
	memoPanes int  // memo panes running in the tab
	leftovers int  // leftover shells in the tab
	popups    int  // popups opened
	inMemo    bool // the keyboard is in the memo pane
	// returnsToUser: Esc in the memo pane takes the keyboard back to the user's pane.
	returnsToUser bool
}

func observe(t *testing.T, srv *herdrtest.Server, c Controller, k memo.Key) after {
	t.Helper()
	var a after
	running, leftover := "", ""
	for _, p := range srv.Panes() {
		if p.Tab != tab || p.Label != PaneTitle {
			continue
		}
		if p.Argv[0][0] == "/bin/bash" {
			a.leftovers++
			leftover = p.ID
		} else {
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
		{Popup, leftoverShell, after{leftovers: 1, popups: 1, returnsToUser: true}},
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
	narrowest := minNeighbor + DefaultCols + Chrome
	for width, want := range map[int]after{narrowest - 1: {popups: 1}, narrowest: {memoPanes: 1}} {
		srv, ctl, k := tabWith(t, width, noMemo)
		if err := ctl.Run(Toggle, k, userPane); err != nil {
			t.Fatal(err)
		}
		if got := observe(t, srv, ctl, k); got != want {
			t.Errorf("width %d: got %+v, want %+v", width, got, want)
		}
	}
}

// A key pressed while the memo pane, or its leftover after a restart, has the keyboard runs the
// command with that pane as the caller.
func TestACommandRunFromTheMemoPaneTreatsTheUsersPaneAsTheCaller(t *testing.T) {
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
				// The state still names the pane the user closed with Herdr's own keys, shown when last opened.
				state := filepath.Join(ctl.Store.Root, "tabs", "default", "w1_t1.json")
				if err := os.WriteFile(state, []byte(`{"visible":true,"pane_id":"w1:p2"}`), 0o600); err != nil {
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
		"process without argv":  `{"process_info":{"pane_id":"w1:p2","foreground_processes":[{"pid":1,"name":"herdr-memo","argv":null}]}}`,
		"shell and a process without argv": `{"process_info":{"pane_id":"w1:p2","foreground_processes":[` +
			`{"pid":1,"name":"bash","argv":["/bin/bash"]},{"pid":2,"name":"herdr-memo"}]}}`,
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

// Another foreground process whose argv Herdr could not read does not hide the memo that runs beside it.
func TestTheMemoPaneClosesWhenTheMemoRunsBesideAProcessWithoutArgv(t *testing.T) {
	srv, ctl, k := tabWith(t, 120, memoOpen)
	srv.Answer("pane.process_info", `{"process_info":{"pane_id":"w1:p2","foreground_processes":[`+
		`{"pid":1,"name":"helper"},{"pid":2,"name":"herdr-memo","argv":["/plugins/herdr-memo/bin/herdr-memo","ui","dock"]}]}}`)
	if err := ctl.Run(Toggle, k, userPane); err != nil {
		t.Fatal(err)
	}
	if got := observe(t, srv, ctl, k); got.memoPanes != 0 || got.leftovers != 0 {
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

func TestACommandThatChangesNothingWritesNoState(t *testing.T) {
	_, ctl, k := tabWith(t, 120, noMemo)
	if err := ctl.Run(Popup, k, userPane); err != nil {
		t.Fatal(err)
	}
	if keys, _ := ctl.Store.Keys("default"); len(keys) != 0 {
		t.Fatalf("state written for %v", keys)
	}
}

// memoTab builds a tab whose memo pane is open beside the given user panes; Esc returns to returnPane.
func memoTab(t *testing.T, users []herdrtest.Pane, returnPane string) (*herdrtest.Server, Controller, memo.Key) {
	t.Helper()
	srv := herdrtest.Start(t)
	srv.SetLayout(herdr.Rect{Width: 120, Height: 40})
	srv.SetTabs(tab)
	for _, p := range users {
		srv.AddPane(p)
	}
	c := Controller{Client: srv.Client(), Store: memo.Store{Root: t.TempDir()}}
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

// Two user panes stacked on the left of where the memo opens: w1:p1 above, w1:p3 below.
var stacked = []herdrtest.Pane{
	{ID: userPane, Tab: tab, Rect: herdr.Rect{Width: 120, Height: 20}},
	{ID: "w1:p3", Tab: tab, Rect: herdr.Rect{Y: 20, Width: 120, Height: 20}},
}

// The memo pane may be all that is left of the tab; closing it or opening the popup needs no other pane.
func TestTheMemoClosesAndThePopupOpensInATabWithOnlyTheMemoPane(t *testing.T) {
	for _, cmd := range []Command{Hide, Toggle, Popup} {
		srv, ctl, k := memoTab(t, nil, userPane)
		srv.Focus(oldMemo)
		if err := ctl.Run(cmd, k, oldMemo); err != nil {
			t.Errorf("%s: %v", cmd, err)
			continue
		}
		open, popups := len(srv.Panes()), len(srv.Popups())
		if cmd == Popup && (open != 1 || popups != 1) || cmd != Popup && (open != 0 || popups != 0) {
			t.Errorf("%s: %d panes, %d popups", cmd, open, popups)
		}
	}
}

// Pressed in the memo pane, the edit key acts as Esc does: the memo pane stays and the keyboard goes
// back to the pane the memo was opened from, w1:p3 below the user's pane here, or with none recorded,
// to the memo's left neighbor.
func TestEditFromTheMemoPaneTakesTheKeyboardBackToThePaneItCameFrom(t *testing.T) {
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
	srv, ctl, k := memoTab(t, stacked, "")
	srv.Focus("w1:p3")
	if err := ctl.Run(Edit, k, ""); err != nil {
		t.Fatal(err)
	}
	if got := ctl.Store.LoadState(k).ReturnPane; got != "w1:p3" {
		t.Fatalf("Esc returns to %q", got)
	}
}

// A command run with --tab opens the popup for the tab it names, not for the tab the user is in.
func TestThePopupOpensTheMemoOfTheTabTheCommandIsFor(t *testing.T) {
	narrow := minNeighbor + DefaultCols + Chrome - 1
	for _, cmd := range []Command{Popup, Toggle, Show, Edit} {
		srv, ctl, k := tabWith(t, narrow, noMemo)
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

// The popup opened when the tab is too narrow for the memo pane is sized the same.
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

// Before a client attaches, the tab may look too narrow for the memo pane, and a popup would cover a
// session nobody sees yet.
func TestAMemoPaneComingBackAfterARestartNeverOpensAsAPopup(t *testing.T) {
	srv, ctl, k := tabWith(t, 120, leftoverShell)
	// No pane reaches the right edge, so there is no pane to open the memo beside.
	srv.Answer("pane.layout", `{"type":"pane_layout","layout":{"area":{"x":0,"y":0,"width":120,"height":40},`+
		`"panes":[{"pane_id":"w1:p1","rect":{"x":0,"y":0,"width":60,"height":40}}],"splits":[]}}`)
	if err := ctl.Startup("default"); err == nil {
		t.Error("reported the memo pane back without a pane to open it beside")
	}
	if got := observe(t, srv, ctl, k); got.popups != 0 || got.memoPanes != 0 {
		t.Errorf("got %+v, want nothing opened", got)
	}
}
