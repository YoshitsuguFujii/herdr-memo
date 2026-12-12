package dock

import (
	"bufio"
	"io"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"herdr-memo/internal/herdr"
	"herdr-memo/internal/herdr/herdrtest"
	"herdr-memo/internal/memo"
)

// fakeHerdr answers every request on a Unix socket with the given line, or never answers when reply is "".
func fakeHerdr(t *testing.T, reply string) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "hm")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	path := filepath.Join(dir, "herdr.sock")
	ln, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				defer conn.Close()
				_, _ = bufio.NewReader(conn).ReadBytes('\n')
				if reply == "" {
					time.Sleep(time.Second)
					return
				}
				_, _ = conn.Write([]byte(reply + "\n"))
			}()
		}
	}()
	return path
}

func controllerWithMemos(t *testing.T, socket string, tabs ...string) Controller {
	t.Helper()
	c := Controller{Client: herdr.Client{SocketPath: socket, Timeout: 200 * time.Millisecond}, Store: memo.Store{Root: t.TempDir()}, Log: io.Discard}
	saveMemos(t, c, tabs...)
	return c
}

func remaining(t *testing.T, c Controller) []string {
	t.Helper()
	keys, err := c.Store.Keys("default")
	if err != nil {
		t.Fatal(err)
	}
	var tabs []string
	for _, k := range keys {
		tabs = append(tabs, k.TabID)
	}
	return tabs
}

func TestStartupForgetsMemosOfTabsThatWereNotRestored(t *testing.T) {
	socket := fakeHerdr(t, `{"id":"herdr-memo","result":{"type":"tab_list","tabs":[{"tab_id":"w1:t1"},{"tab_id":"w3:t2"}]}}`)
	c := controllerWithMemos(t, socket, "w1:t1", "w2:t1", "w3:t2")
	if err := c.Startup("default"); err != nil {
		t.Fatal(err)
	}
	if got := remaining(t, c); len(got) != 2 || got[0] != "w1:t1" || got[1] != "w3:t2" {
		t.Fatalf("remaining %v", got)
	}
}

// A Herdr started by a client has a tab before the startup hook runs, so an empty list is not a session
// whose tabs are all gone. A memo kept here is still forgotten when a new tab takes its id.
func TestStartupKeepsEveryMemoWhenHerdrListsNoTabs(t *testing.T) {
	socket := fakeHerdr(t, `{"id":"herdr-memo","result":{"type":"tab_list","tabs":[]}}`)
	c := controllerWithMemos(t, socket, "w1:t1", "w2:t1")
	if err := c.Startup("default"); err == nil {
		t.Error("startup reported success with an empty tab list")
	}
	if got := remaining(t, c); len(got) != 2 {
		t.Fatalf("remaining %v", got)
	}
}

func TestStartupKeepsEveryMemoWhenTheTabListCannotBeRead(t *testing.T) {
	cases := map[string]string{
		"no server":       filepath.Join(t.TempDir(), "absent.sock"),
		"no answer":       fakeHerdr(t, ""),
		"error answer":    fakeHerdr(t, `{"id":"herdr-memo","error":{"code":"internal","message":"busy"}}`),
		"garbled answer":  fakeHerdr(t, `{"id":"herdr-memo","result":`),
		"answer w/o list": fakeHerdr(t, `{"id":"herdr-memo"}`),
		"result w/o tabs": fakeHerdr(t, `{"id":"herdr-memo","result":{"type":"tab_list"}}`),
		"null tabs":       fakeHerdr(t, `{"id":"herdr-memo","result":{"type":"tab_list","tabs":null}}`),
		"tab w/o id":      fakeHerdr(t, `{"id":"herdr-memo","result":{"type":"tab_list","tabs":[{"tab_id":"w1:t1"},{}]}}`),
	}
	for name, socket := range cases {
		t.Run(name, func(t *testing.T) {
			c := controllerWithMemos(t, socket, "w1:t1", "w2:t1")
			if err := c.Startup("default"); err == nil {
				t.Error("startup reported success without a tab list")
			}
			if got := remaining(t, c); len(got) != 2 {
				t.Fatalf("remaining %v", got)
			}
		})
	}
}

func TestClosingATabForgetsOnlyItsMemo(t *testing.T) {
	c := controllerWithMemos(t, "", "w1:t1", "w1:t2")
	if err := c.HandleEvent("default", "tab.closed", `{"event":"tab_closed","data":{"type":"tab_closed","tab_id":"w1:t2","workspace_id":"w1"}}`, ""); err != nil {
		t.Fatal(err)
	}
	if got := remaining(t, c); len(got) != 1 || got[0] != "w1:t1" {
		t.Fatalf("remaining %v", got)
	}
}

// A popup closed while its memo could not be saved leaves only a copy of the text.
func TestClosingATabForgetsTheCopyOfItsUnsavedText(t *testing.T) {
	c := controllerWithMemos(t, "")
	k, _ := memo.KeyFor("default", "w1:t1")
	if _, err := c.Store.Rescue(k, "unsaved"); err != nil {
		t.Fatal(err)
	}
	if err := c.HandleEvent("default", "tab.closed", `{"event":"tab_closed","data":{"type":"tab_closed","tab_id":"w1:t1","workspace_id":"w1"}}`, ""); err != nil {
		t.Fatal(err)
	}
	if got, _ := c.Store.UnsavedCopies(k); len(got) != 0 {
		t.Fatalf("copies left: %v", got)
	}
}

func TestClosingAWorkspaceForgetsTheMemosOfAllItsTabs(t *testing.T) {
	c := controllerWithMemos(t, "", "w1:t1", "w1:t2", "w1X:t1")
	if err := c.HandleEvent("default", "workspace.closed", `{"event":"workspace_closed","data":{"type":"workspace_closed","workspace_id":"w1","workspace":{"workspace_id":"w1"}}}`, ""); err != nil {
		t.Fatal(err)
	}
	if got := remaining(t, c); len(got) != 1 || got[0] != "w1X:t1" {
		t.Fatalf("remaining %v", got)
	}
}

// After a restart Herdr hands out ids of closed tabs again; a memo left under such an id from before
// the restart must not appear in the new tab.
func TestANewTabOrWorkspaceStartsWithoutAMemoLeftFromBeforeTheRestart(t *testing.T) {
	c := controllerWithMemos(t, "", "w1:t1", "w2:t1", "w2:t2", "w3:t1")
	serverStartedAt(t, &c, time.Now().Add(time.Second))
	if err := c.HandleEvent("default", "tab.created", tabCreated("w1:t1"), ""); err != nil {
		t.Fatal(err)
	}
	if err := c.HandleEvent("default", "workspace.created", `{"event":"workspace_created","data":{"type":"workspace_created","workspace":{"workspace_id":"w2"}}}`, ""); err != nil {
		t.Fatal(err)
	}
	if got := remaining(t, c); len(got) != 1 || got[0] != "w3:t1" {
		t.Fatalf("remaining %v", got)
	}
}

// The created hook runs a moment after the tab appears; a memo the user wrote in that moment is kept.
func TestAMemoWrittenSinceTheServerStartedIsKeptWhenItsTabIsCreated(t *testing.T) {
	c := controllerWithMemos(t, "")
	serverStartedAt(t, &c, time.Now().Add(-time.Second))
	k, _ := memo.KeyFor("default", "w4:t1")
	if err := c.Store.Save(k, "written right after the tab opened"); err != nil {
		t.Fatal(err)
	}
	if err := c.HandleEvent("default", "tab.created", tabCreated("w4:t1"), ""); err != nil {
		t.Fatal(err)
	}
	if got := remaining(t, c); len(got) != 1 {
		t.Fatalf("remaining %v", got)
	}
}

func TestACopyOfUnsavedTextWrittenSinceTheServerStartedIsKeptWhenItsTabIsCreated(t *testing.T) {
	c := controllerWithMemos(t, "")
	serverStartedAt(t, &c, time.Now().Add(-time.Second))
	k, _ := memo.KeyFor("default", "w4:t1")
	if _, err := c.Store.Rescue(k, "typed right after the tab opened"); err != nil {
		t.Fatal(err)
	}
	if err := c.HandleEvent("default", "tab.created", tabCreated("w4:t1"), ""); err != nil {
		t.Fatal(err)
	}
	if got, _ := c.Store.UnsavedCopies(k); len(got) != 1 {
		t.Fatalf("copies %v", got)
	}
}

// The created hook can run before the startup hook; the start is known from the server either way.
func TestAMemoFromBeforeTheRestartIsForgottenEvenBeforeTheStartupHookRan(t *testing.T) {
	c := controllerWithMemos(t, "", "w1:t1")
	serverStartedAt(t, &c, time.Now().Add(time.Second))
	if err := c.HandleEvent("default", "tab.created", tabCreated("w1:t1"), ""); err != nil {
		t.Fatal(err)
	}
	if got := remaining(t, c); len(got) != 0 {
		t.Fatalf("remaining %v", got)
	}
}

// Without the server's socket its start is unknown, and nothing counts as stale.
func TestWithoutAKnownServerStartACreatedTabKeepsItsMemo(t *testing.T) {
	c := controllerWithMemos(t, "", "w1:t1")
	if err := c.HandleEvent("default", "tab.created", tabCreated("w1:t1"), ""); err != nil {
		t.Fatal(err)
	}
	if got := remaining(t, c); len(got) != 1 {
		t.Fatalf("remaining %v", got)
	}
}

// serverStartedAt gives c a server whose socket was created at the given time, as Herdr creates it
// when the server starts.
func serverStartedAt(t *testing.T, c *Controller, at time.Time) {
	t.Helper()
	socket := filepath.Join(t.TempDir(), "herdr.sock")
	if err := os.WriteFile(socket, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(socket, at, at); err != nil {
		t.Fatal(err)
	}
	c.Client.SocketPath = socket
}

func tabCreated(tab string) string {
	return `{"event":"tab_created","data":{"type":"tab_created","tab":{"tab_id":"` + tab + `"}}}`
}

// A command holds the instance while it runs; a hook must not delete the memo underneath it, or the
// command's final state write would bring the closed tab's state back.
func TestAHookWaitsForTheRunningCommand(t *testing.T) {
	events := map[string]string{
		"tab.closed":  `{"event":"tab_closed","data":{"tab_id":"w1:t1","workspace_id":"w1"}}`,
		"pane.closed": paneGoneEvent("pane.closed"),
		"pane.exited": paneGoneEvent("pane.exited"),
	}
	for name, event := range events {
		t.Run(name, func(t *testing.T) {
			_, c := herdrWith(t, "w1:p3", herdrtest.Pane{ID: "w1:p3", Tab: "w1:t2"})
			saveMemos(t, c, "w1:t1")
			release, hookDone := make(chan struct{}), make(chan error, 1)
			holding := make(chan struct{})
			go func() {
				_ = c.Store.OneAtATime("default", func() error {
					close(holding)
					<-release
					return nil
				})
			}()
			<-holding
			go func() {
				hookDone <- c.HandleEvent("default", name, event, "")
			}()
			select {
			case <-hookDone:
				t.Fatal("the hook ran while a command held the instance")
			case <-time.After(200 * time.Millisecond):
			}
			close(release)
			if err := <-hookDone; err != nil {
				t.Fatal(err)
			}
			if got := remaining(t, c); len(got) != 0 {
				t.Fatalf("remaining %v", got)
			}
		})
	}
}

func TestAnEventWithoutItsIDIsAnErrorAndDeletesNothing(t *testing.T) {
	for _, name := range []string{"tab.closed", "workspace.closed", "tab.created", "workspace.created", "pane.closed", "pane.exited"} {
		c := controllerWithMemos(t, "", "w1:t1")
		serverStartedAt(t, &c, time.Now().Add(time.Second))
		if err := c.HandleEvent("default", name, `{"event":"x","data":{"tab_id":"","workspace_id":""}}`, ""); err == nil {
			t.Errorf("%s without an id reported success", name)
		}
		if got := remaining(t, c); len(got) != 1 {
			t.Errorf("%s: remaining %v", name, got)
		}
	}
}

func paneGoneEvent(name string) string {
	return `{"event":"` + strings.ReplaceAll(name, ".", "_") + `","data":{"type":"` + strings.ReplaceAll(name, ".", "_") +
		`","pane_id":"w1:p9","workspace_id":"w1"}}`
}

func herdrWith(t *testing.T, focused string, panes ...herdrtest.Pane) (*herdrtest.Server, Controller) {
	t.Helper()
	srv := herdrtest.Start(t)
	for _, p := range panes {
		srv.AddPane(p)
	}
	srv.Focus(focused)
	return srv, Controller{Client: srv.Client(), Store: memo.Store{Root: t.TempDir()}, Log: io.Discard}
}

var runningMemo = herdrtest.Pane{ID: "w1:p2", Tab: "w1:t1", Label: PaneTitle, Argv: herdrtest.MemoArgv}

// Herdr's pane.closed does not say which tab the pane was in, so a pane closed in any tab counts.
func TestTheUserIsToldWhenAPaneClosingLeavesOnlyTheMemoPaneInTheirTab(t *testing.T) {
	srv, c := herdrWith(t, runningMemo.ID, runningMemo, herdrtest.Pane{ID: "w1:p3", Tab: "w1:t2"})
	if err := c.HandleEvent("default", "pane.closed", paneGoneEvent("pane.closed"), ""); err != nil {
		t.Fatal(err)
	}
	if got := srv.Notifications(); len(got) != 1 || got[0] != wantOnlyMemoLeft {
		t.Errorf("notifications %+v, want only %+v", got, wantOnlyMemoLeft)
	}
}

func TestTheUserIsToldWhenAShellExitingInTheirTabLeavesOnlyTheMemoPane(t *testing.T) {
	srv, c := herdrWith(t, runningMemo.ID, runningMemo, herdrtest.Pane{ID: "w1:p3", Tab: "w1:t2"})
	if err := c.HandleEvent("default", "pane.exited", paneGoneEvent("pane.exited"), runningMemo.Tab); err != nil {
		t.Fatal(err)
	}
	if got := srv.Notifications(); len(got) != 1 || got[0] != wantOnlyMemoLeft {
		t.Errorf("notifications %+v, want only %+v", got, wantOnlyMemoLeft)
	}
}

// A tab elsewhere may have been left with only its memo pane long before; a shell exiting in another
// tab did not leave it so.
func TestAShellExitingOutsideTheTabTheUserIsInTellsNothing(t *testing.T) {
	cases := map[string]string{
		"the shell was in another tab": "w1:t2",
		"Herdr does not say which tab": "",
	}
	for name, exitedTab := range cases {
		t.Run(name, func(t *testing.T) {
			srv, c := herdrWith(t, runningMemo.ID, runningMemo, herdrtest.Pane{ID: "w1:p3", Tab: "w1:t2"})
			if err := c.HandleEvent("default", "pane.exited", paneGoneEvent("pane.exited"), exitedTab); err != nil {
				t.Fatal(err)
			}
			if got := srv.Notifications(); len(got) != 0 {
				t.Errorf("notifications %+v, want none", got)
			}
		})
	}
}

func TestNoNotificationComesUnlessTheTabTheUserIsInHasOnlyARunningMemoPane(t *testing.T) {
	userPane := herdrtest.Pane{ID: "w1:p1", Tab: "w1:t1"}
	otherTab := herdrtest.Pane{ID: "w1:p3", Tab: "w1:t2"}
	leftover := herdrtest.Pane{ID: "w1:p2", Tab: "w1:t1", Label: PaneTitle, Argv: [][]string{{"/bin/bash"}}}
	cases := map[string]struct {
		focused string
		panes   []herdrtest.Pane
	}{
		"a pane of the user is left beside the memo": {runningMemo.ID, []herdrtest.Pane{userPane, runningMemo}},
		"the user is in another tab":                 {otherTab.ID, []herdrtest.Pane{runningMemo, otherTab}},
		"the user is in another workspace":           {"", []herdrtest.Pane{runningMemo}},
		"only a shell is left":                       {userPane.ID, []herdrtest.Pane{userPane}},
		"only the shell a memo pane left is left":    {leftover.ID, []herdrtest.Pane{leftover}},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			srv, c := herdrWith(t, tc.focused, tc.panes...)
			if err := c.HandleEvent("default", "pane.closed", paneGoneEvent("pane.closed"), ""); err != nil {
				t.Fatal(err)
			}
			if got := srv.Notifications(); len(got) != 0 {
				t.Errorf("notifications %+v, want none", got)
			}
		})
	}
}

func TestANotificationHerdrDoesNotShowAfterAPaneExitedGoesToTheLogAndTheHookSucceeds(t *testing.T) {
	srv, c := herdrWith(t, runningMemo.ID, runningMemo)
	srv.Answer("notification.show", `{"type":"notification_show","shown":false,"reason":"disabled"}`)
	var log strings.Builder
	c.Log = &log
	if err := c.HandleEvent("default", "pane.exited", paneGoneEvent("pane.exited"), runningMemo.Tab); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(log.String(), "disabled") {
		t.Errorf("log %q does not say why the notification was not shown", log.String())
	}
}

func TestAPaneClosingWhoseWorkspaceOrPaneIsAlreadyGoneTellsNothingAndTheHookSucceeds(t *testing.T) {
	cases := map[string]func(t *testing.T) (*herdrtest.Server, Controller){
		"the workspace closed with its last pane": func(t *testing.T) (*herdrtest.Server, Controller) {
			return herdrWith(t, "w2:p1", herdrtest.Pane{ID: "w2:p1", Tab: "w2:t1"})
		},
		"the memo pane closed before its processes were asked for": func(t *testing.T) (*herdrtest.Server, Controller) {
			srv, c := herdrWith(t, runningMemo.ID, runningMemo)
			srv.Fail("pane.process_info", "pane_not_found")
			return srv, c
		},
	}
	for name, start := range cases {
		t.Run(name, func(t *testing.T) {
			srv, c := start(t)
			if err := c.HandleEvent("default", "pane.closed", paneGoneEvent("pane.closed"), ""); err != nil {
				t.Fatal(err)
			}
			if got := srv.Notifications(); len(got) != 0 {
				t.Errorf("notifications %+v, want none", got)
			}
		})
	}
}

func TestAPaneClosingIsAnErrorWhenHerdrRefusesToListThePanesOfAWorkspaceThatIsThere(t *testing.T) {
	srv, c := herdrWith(t, runningMemo.ID, runningMemo)
	srv.Fail("pane.list", "internal")
	if err := c.HandleEvent("default", "pane.closed", paneGoneEvent("pane.closed"), ""); err == nil {
		t.Error("the hook reported success without the pane list")
	}
}

func saveMemos(t *testing.T, c Controller, tabs ...string) {
	t.Helper()
	for _, tab := range tabs {
		k, _ := memo.KeyFor("default", tab)
		if err := c.Store.Save(k, "memo of "+tab); err != nil {
			t.Fatal(err)
		}
	}
}

// Herdr says tab.closed only when the tab itself is closed. A tab or workspace that ends because its
// last pane closed or exited says only pane.closed or pane.exited.
func TestATabThatEndedWithItsLastPaneLosesItsMemo(t *testing.T) {
	cases := map[string]struct{ event, exitedTab string }{
		"pane.closed":                        {"pane.closed", ""},
		"pane.exited":                        {"pane.exited", "w1:t2"},
		"pane.exited without the pane's tab": {"pane.exited", ""},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			_, c := herdrWith(t, "w1:p1", herdrtest.Pane{ID: "w1:p1", Tab: "w1:t1"})
			saveMemos(t, c, "w1:t1", "w1:t2", "w2:t1")
			if err := c.HandleEvent("default", tc.event, paneGoneEvent(tc.event), tc.exitedTab); err != nil {
				t.Fatal(err)
			}
			if got := remaining(t, c); len(got) != 1 || got[0] != "w1:t1" {
				t.Fatalf("remaining %v, want only w1:t1", got)
			}
		})
	}
}

func TestAPaneGoneKeepsEveryMemoWhenTheTabListCannotBeRead(t *testing.T) {
	srv, c := herdrWith(t, "w1:p1", herdrtest.Pane{ID: "w1:p1", Tab: "w1:t1"})
	srv.Fail("tab.list", "internal")
	saveMemos(t, c, "w1:t1", "w1:t2")
	if err := c.HandleEvent("default", "pane.closed", paneGoneEvent("pane.closed"), ""); err == nil {
		t.Error("the hook reported success without the tab list")
	}
	if got := remaining(t, c); len(got) != 2 {
		t.Fatalf("remaining %v", got)
	}
}

func TestTheUserIsStillToldWhenOnlyTheMemoPaneIsLeftAndTheTabListCannotBeRead(t *testing.T) {
	srv, c := herdrWith(t, runningMemo.ID, runningMemo)
	srv.Fail("tab.list", "internal")
	if err := c.HandleEvent("default", "pane.exited", paneGoneEvent("pane.exited"), runningMemo.Tab); err == nil {
		t.Error("the hook reported success without the tab list")
	}
	if got := srv.Notifications(); len(got) != 1 || got[0] != wantOnlyMemoLeft {
		t.Errorf("notifications %+v, want only %+v", got, wantOnlyMemoLeft)
	}
}

// Herdr keeps running without a client after the last pane of its last workspace exits.
func TestTheLastTabEndingWithItsLastPaneLosesItsMemo(t *testing.T) {
	_, c := herdrWith(t, "")
	saveMemos(t, c, "w1:t1")
	if err := c.HandleEvent("default", "pane.exited", paneGoneEvent("pane.exited"), "w1:t1"); err != nil {
		t.Fatal(err)
	}
	if got := remaining(t, c); len(got) != 0 {
		t.Fatalf("remaining %v", got)
	}
}

func TestAMemoWrittenForATabMadeWhileThePaneHookRunsIsKept(t *testing.T) {
	srv, c := herdrWith(t, "w1:p1", herdrtest.Pane{ID: "w1:p1", Tab: "w1:t1"})
	k, _ := memo.KeyFor("default", "w1:t5")
	var saveErr error
	srv.OnTabList(func() { saveErr = c.Store.Save(k, "memo of a new tab") })
	if err := c.HandleEvent("default", "pane.closed", paneGoneEvent("pane.closed"), ""); err != nil {
		t.Fatal(err)
	}
	if saveErr != nil {
		t.Fatal(saveErr)
	}
	if got := remaining(t, c); len(got) != 1 || got[0] != "w1:t5" {
		t.Fatalf("remaining %v, want the memo of the new tab", got)
	}
}

func TestTheUserIsToldBeforeThePaneHookWaitsForTheRunningCommand(t *testing.T) {
	srv, c := herdrWith(t, runningMemo.ID, runningMemo)
	release, holding, hookDone := make(chan struct{}), make(chan struct{}), make(chan error, 1)
	go func() {
		_ = c.Store.OneAtATime("default", func() error {
			close(holding)
			<-release
			return nil
		})
	}()
	<-holding
	go func() {
		hookDone <- c.HandleEvent("default", "pane.exited", paneGoneEvent("pane.exited"), runningMemo.Tab)
	}()
	deadline := time.After(time.Second)
	for len(srv.Notifications()) == 0 {
		select {
		case <-deadline:
			close(release)
			<-hookDone
			t.Fatal("no notification while a command held the instance")
		case <-time.After(10 * time.Millisecond):
		}
	}
	close(release)
	if err := <-hookDone; err != nil {
		t.Fatal(err)
	}
}

// An empty list says the tabs are gone, so an answer that leaves the list out must not read as one.
func TestAPaneGoneKeepsEveryMemoWhenHerdrAnswersWithoutTheTabList(t *testing.T) {
	cases := map[string]string{
		"result w/o tabs": `{"id":"herdr-memo","result":{"type":"tab_list"}}`,
		"null tabs":       `{"id":"herdr-memo","result":{"type":"tab_list","tabs":null}}`,
	}
	for name, reply := range cases {
		t.Run(name, func(t *testing.T) {
			c := controllerWithMemos(t, fakeHerdr(t, reply), "w1:t1", "w1:t2")
			if err := c.HandleEvent("default", "pane.exited", paneGoneEvent("pane.exited"), ""); err == nil {
				t.Error("the hook reported success without the tab list")
			}
			if got := remaining(t, c); len(got) != 2 {
				t.Fatalf("remaining %v", got)
			}
		})
	}
}

func tabOpen(srv *herdrtest.Server, tab string) bool {
	return slices.ContainsFunc(srv.Panes(), func(p herdrtest.Pane) bool { return p.Tab == tab })
}

func TestWithTheSettingOnAPaneGoingThatLeavesOnlyTheMemoPaneClosesTheTabInsteadOfTelling(t *testing.T) {
	for _, name := range []string{"pane.closed", "pane.exited"} {
		t.Run(name, func(t *testing.T) {
			srv, c := herdrWith(t, runningMemo.ID, runningMemo, herdrtest.Pane{ID: "w1:p3", Tab: "w1:t2"})
			c.CloseTabWhenOnlyMemoLeft = true
			if err := c.HandleEvent("default", name, paneGoneEvent(name), runningMemo.Tab); err != nil {
				t.Fatal(err)
			}
			if tabOpen(srv, runningMemo.Tab) {
				t.Fatalf("panes %+v, want the memo's tab closed", srv.Panes())
			}
			if !tabOpen(srv, "w1:t2") {
				t.Fatal("another tab closed")
			}
			if got := srv.Notifications(); len(got) != 0 {
				t.Errorf("notifications %+v, want none", got)
			}
		})
	}
}

func TestWithTheSettingOnATabThatStillHasAPaneOfTheUserStaysOpen(t *testing.T) {
	userPane := herdrtest.Pane{ID: "w1:p1", Tab: "w1:t1"}
	leftover := herdrtest.Pane{ID: "w1:p2", Tab: "w1:t1", Label: PaneTitle, Argv: [][]string{{"/bin/bash"}}}
	cases := map[string]struct {
		focused string
		panes   []herdrtest.Pane
	}{
		"a pane of the user is left beside the memo": {runningMemo.ID, []herdrtest.Pane{userPane, runningMemo}},
		"only the shell a memo pane left is left":    {leftover.ID, []herdrtest.Pane{leftover}},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			srv, c := herdrWith(t, tc.focused, tc.panes...)
			c.CloseTabWhenOnlyMemoLeft = true
			if err := c.HandleEvent("default", "pane.closed", paneGoneEvent("pane.closed"), ""); err != nil {
				t.Fatal(err)
			}
			if !tabOpen(srv, "w1:t1") {
				t.Fatal("the tab closed")
			}
		})
	}
}
