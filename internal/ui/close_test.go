package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"

	"herdr-memo/internal/dock"
	"herdr-memo/internal/editor"
	"herdr-memo/internal/herdr"
	"herdr-memo/internal/herdr/herdrtest"
	"herdr-memo/internal/memo"
)

func aloneScreen(t *testing.T) (*Screen, tcell.SimulationScreen, *herdrtest.Server) {
	t.Helper()
	s, sim, srv := dockedScreen(t)
	if err := srv.Client().ClosePane(userPane); err != nil {
		t.Fatal(err)
	}
	srv.SetLayout(herdr.Rect{Width: 120, Height: 40})
	resized(s, sim, srv, herdr.Rect{Width: 120, Height: 40}, 118)
	return s, sim, srv
}

func clickCloseTwice(s *Screen, sim tcell.SimulationScreen) {
	clickCloseButton(s, sim)
	waitPastADoubleClick(s)
	clickCloseButton(s, sim)
}

func waitPastADoubleClick(s *Screen) {
	if !s.closeClicked.IsZero() {
		s.closeClicked = s.closeClicked.Add(-doubleClickTime)
	}
}

// The screen is drawn first, as the screen's loop draws it before each event.
func clickCloseButton(s *Screen, sim tcell.SimulationScreen) {
	s.draw()
	w, _ := sim.Size()
	x := w - 1
	if s.closeButton.to > 0 {
		x = s.closeButton.from
	}
	click(s, x, 0)
}

func topRow(s *Screen, sim tcell.SimulationScreen) string {
	s.draw()
	return row(sim, 0)
}

func memoTabOpen(srv *herdrtest.Server) bool { return srv.HasTab("w1:t1") }

func TestTheCloseButtonStandsOutAtTheTopRightAndClosesTheTabOnTheSecondClick(t *testing.T) {
	s, sim, srv := aloneScreen(t)
	if got := topRow(s, sim); !strings.HasSuffix(got, " [x] Close tab") {
		t.Fatalf("top row %q, want the close button at its right end", got)
	}
	if _, style, _ := sim.Get(s.closeButton.from, 0); style != button {
		t.Errorf("the button is drawn in %v, want %v", style, button)
	}
	if got := lastRow(s, sim); got != hint {
		t.Errorf("bottom row %q, want the hint alone", got)
	}
	clickCloseButton(s, sim)
	if got := topRow(s, sim); !strings.Contains(got, "Click again to close") {
		t.Fatalf("top row %q after the first click", got)
	}
	if !memoTabOpen(srv) {
		t.Fatal("the first click closed the tab")
	}
	waitPastADoubleClick(s)
	clickCloseButton(s, sim)
	if memoTabOpen(srv) {
		t.Fatalf("panes %+v, want the tab closed by the second click", srv.Panes())
	}
}

func TestADoubleClickOnTheCloseButtonOnlyAsks(t *testing.T) {
	s, sim, srv := aloneScreen(t)
	clickCloseButton(s, sim)
	clickCloseButton(s, sim)
	if !memoTabOpen(srv) {
		t.Fatal("a double click closed the tab")
	}
	if got := topRow(s, sim); !strings.Contains(got, "Click again to close") {
		t.Fatalf("top row %q, want the button still asking", got)
	}
}

func TestTheCloseButtonAsksAgainAfterAKeyAClickOnTheTextOrAWait(t *testing.T) {
	cases := map[string]func(s *Screen){
		"key":           func(s *Screen) { typeInto(s, "a") },
		"click on text": func(s *Screen) { click(s, 0, 1) },
		"wait":          func(s *Screen) { s.tick(time.Now().Add(secondClickWait)) },
	}
	for name, cancel := range cases {
		t.Run(name, func(t *testing.T) {
			s, sim, srv := aloneScreen(t)
			clickCloseButton(s, sim)
			cancel(s)
			if got := topRow(s, sim); !strings.Contains(got, "[x] Close tab") {
				t.Fatalf("top row %q, want the button back", got)
			}
			waitPastADoubleClick(s)
			clickCloseButton(s, sim)
			if !memoTabOpen(srv) {
				t.Fatal("one click after the button came back closed the tab")
			}
		})
	}
}

func TestTheCloseButtonIsOnlyThereWhileTheMemoPaneIsTheLastPaneOfItsTab(t *testing.T) {
	s, sim, srv := dockedScreen(t)
	if got := topRow(s, sim); strings.Contains(got, "Close tab") {
		t.Fatalf("top row %q beside the user's pane", got)
	}
	clickCloseTwice(s, sim)
	if !memoTabOpen(srv) {
		t.Fatal("clicks on the top right closed a tab with the user's pane in it")
	}
}

func TestTheCloseButtonMakesWayForTextOrTheCursorUnderIt(t *testing.T) {
	s, sim, _ := aloneScreen(t)
	w, _ := sim.Size()
	longestLineThatLeavesRoomForTheAskingLabel := w - len(" Click again to close ") - 1
	s.buf = editor.NewBuffer(strings.Repeat("a", longestLineThatLeavesRoomForTheAskingLabel) + "\n")
	if got := topRow(s, sim); !strings.Contains(got, "Close tab") {
		t.Fatalf("top row %q, want the button beside a line that leaves room", got)
	}
	clickCloseButton(s, sim)
	if got := topRow(s, sim); !strings.Contains(got, "Click again to close") {
		t.Fatalf("top row %q, want the button still there after the first click", got)
	}
	s.closeClicked = time.Time{}
	s.buf.LineEnd()
	if got := topRow(s, sim); strings.Contains(got, "Close tab") {
		t.Errorf("top row %q, want the cursor after the line left alone", got)
	}
	s.buf.SetText(strings.Repeat("a", longestLineThatLeavesRoomForTheAskingLabel+1) + "\n")
	if got := topRow(s, sim); strings.Contains(got, "Close tab") {
		t.Errorf("top row %q, want the text left alone", got)
	}
}

func TestTheCloseButtonKeepsATabAPaneWasSplitOffInSinceTheLastResize(t *testing.T) {
	s, sim, srv := aloneScreen(t)
	srv.AddPane(herdrtest.Pane{ID: "w1:p3", Tab: "w1:t1", Rect: herdr.Rect{Y: 30, Width: 120, Height: 10}})
	clickCloseTwice(s, sim)
	if got := srv.Panes(); len(got) != 2 {
		t.Fatalf("panes %+v, want the tab kept with the new pane", got)
	}
	if got := lastRow(s, sim); !strings.Contains(got, "another pane is in it") {
		t.Fatalf("bottom row %q", got)
	}
}

func TestTheCloseButtonSaysWhyHerdrKeptTheTabOpen(t *testing.T) {
	s, sim, srv := aloneScreen(t)
	srv.Fail("tab.close", "confirmation_required")
	clickCloseTwice(s, sim)
	if !memoTabOpen(srv) {
		t.Fatal("the tab closed")
	}
	if got := lastRow(s, sim); !strings.Contains(got, "confirmation_required") || !strings.Contains(got, "could not close the tab") {
		t.Fatalf("bottom row %q, want the failure", got)
	}
}

func TestColonQInVimKeysSaysHowToCloseTheTabAndColonQBangClosesIt(t *testing.T) {
	s, sim, srv := aloneScreen(t)
	s.Vim = editor.NewVim()
	typeInto(s, ":q")
	press(s, tcell.KeyEnter)
	if got := lastRow(s, sim); !strings.Contains(got, ":q! closes it") {
		t.Fatalf("bottom row %q after :q, want how to close the tab", got)
	}
	if !memoTabOpen(srv) {
		t.Fatal(":q closed the tab")
	}
	typeInto(s, ":q!")
	press(s, tcell.KeyEnter)
	if memoTabOpen(srv) {
		t.Fatalf("panes %+v, want the tab closed by :q!", srv.Panes())
	}
}

func TestColonQBangSavesTheMemoBeforeItReadsThePanesToCloseTheTab(t *testing.T) {
	s, _, srv := aloneScreen(t)
	s.Vim = editor.NewVim()
	var saved string
	srv.Before("pane.get", func(id string) {
		if id == memoPane {
			saved, _ = s.Store.Load(s.Key)
		}
	})
	typeInto(s, "inote")
	press(s, tcell.KeyEscape)
	typeInto(s, ":q!")
	press(s, tcell.KeyEnter)
	if memoTabOpen(srv) {
		t.Fatal("the tab stayed open")
	}
	if saved != "note" {
		t.Fatalf("the memo held %q as the panes were read, want what was typed", saved)
	}
}

func TestWithTheSettingOnTheMemoIsSavedBeforeThePanesAreReadToCloseTheTab(t *testing.T) {
	s, _, srv := dockedScreen(t)
	turnOnClosingTheTab(s)
	var saved string
	srv.Before("pane.get", func(id string) {
		if id == memoPane {
			saved, _ = s.Store.Load(s.Key)
		}
	})
	typeInto(s, "note")
	if err := srv.Client().ClosePane(userPane); err != nil {
		t.Fatal(err)
	}
	s.tick(time.Now())
	if memoTabOpen(srv) {
		t.Fatal("the tab stayed open")
	}
	if saved != "note" {
		t.Fatalf("the memo held %q as the panes were read, want what was typed", saved)
	}
}

func TestColonQBesideTheUsersPaneLeavesTheMemoPaneOpen(t *testing.T) {
	s, _, srv := dockedScreen(t)
	s.Vim = editor.NewVim()
	srv.Focus(memoPane)
	typeInto(s, ":q")
	press(s, tcell.KeyEnter)
	if got := srv.Focused(); got != userPane {
		t.Fatalf("focus on %q, want the user's pane", got)
	}
	if !srv.HasPane(memoPane) {
		t.Fatal(":q closed the memo pane")
	}
}

func TestColonQBangBesideTheUsersPaneClosesOnlyTheMemoPaneAndKeepsWhatWasTyped(t *testing.T) {
	for _, line := range []string{"q!", "quit!", "wq!", "x!", "qa!", "qall!", "wqa!", "wqall!", "xa!", "xall!"} {
		t.Run(line, func(t *testing.T) {
			s, _, srv := dockedScreen(t)
			s.Vim = editor.NewVim()
			srv.Focus(memoPane)
			typeInto(s, "inote")
			press(s, tcell.KeyEscape)
			typeInto(s, ":"+line)
			press(s, tcell.KeyEnter)
			if srv.HasPane(memoPane) {
				t.Fatalf(":%s left the memo pane open", line)
			}
			if !srv.HasPane(userPane) {
				t.Fatalf(":%s closed the user's pane", line)
			}
			if !s.quitting {
				t.Errorf(":%s kept taking keys in the closed memo pane", line)
			}
			if got, _ := s.Store.Load(s.Key); got != "note" {
				t.Fatalf("memo %q, want what was typed", got)
			}
		})
	}
}

func TestWithTheSettingOnTheMemoPaneClosesTheTabOnceTheUsersLastPaneCloses(t *testing.T) {
	s, sim, srv := dockedScreen(t)
	turnOnClosingTheTab(s)
	if err := srv.Client().ClosePane(userPane); err != nil {
		t.Fatal(err)
	}
	srv.SetLayout(herdr.Rect{Width: 120, Height: 40})
	resized(s, sim, srv, herdr.Rect{Width: 120, Height: 40}, 118)
	if memoTabOpen(srv) {
		t.Fatalf("panes %+v, want the tab closed", srv.Panes())
	}
}

func TestWithTheSettingOnATabThatWasAlreadyOnlyTheMemoStaysOpenOnAResize(t *testing.T) {
	s, sim, srv := aloneScreen(t)
	turnOnClosingTheTab(s)
	srv.SetLayout(herdr.Rect{Width: 100, Height: 40})
	resized(s, sim, srv, herdr.Rect{Width: 100, Height: 40}, 98)
	if !memoTabOpen(srv) {
		t.Fatal("the tab closed")
	}
}

func TestWithTheSettingOnTheTabStaysOpenWhenAPaneIsSplitOffBeforeTheMemoSeesTheResize(t *testing.T) {
	s, sim, srv := dockedScreen(t)
	turnOnClosingTheTab(s)
	if err := srv.Client().ClosePane(userPane); err != nil {
		t.Fatal(err)
	}
	srv.SetLayout(herdr.Rect{Width: 120, Height: 40})
	srv.Move(memoPane, herdr.Rect{Width: 120, Height: 40})
	sim.SetSize(118, 40)
	srv.AddPane(herdrtest.Pane{ID: "w1:p3", Tab: "w1:t1", Rect: herdr.Rect{Y: 30, Width: 120, Height: 10}})
	s.handle(tcell.NewEventResize(118, 40))
	if !srv.HasPane("w1:p3") {
		t.Fatal("the tab closed with the pane split off in it")
	}
}

func TestAColonCommandTheMemoDoesNotKnowIsNamedOnTheBottomRow(t *testing.T) {
	s, sim, _ := aloneScreen(t)
	s.Vim = editor.NewVim()
	typeInto(s, ":set nu")
	press(s, tcell.KeyEnter)
	if got := lastRow(s, sim); !strings.Contains(got, "Not an editor command: set nu") {
		t.Fatalf("bottom row %q", got)
	}
}

func TestColonQClosesThePopup(t *testing.T) {
	store, k := savedMemo(t, "a\n")
	s, _ := openScreen(t, store, k, 40, 10)
	s.Vim = editor.NewVim()
	typeInto(s, ":q")
	press(s, tcell.KeyEnter)
	if !s.quitting {
		t.Fatal(":q left the popup open")
	}
}

func TestTheOtherWaysVimWritesQuitActAsColonQAndColonQBang(t *testing.T) {
	for _, line := range []string{"quit", "wq", "x", "qa", "qall", "wqa", "wqall", "xa", "xall"} {
		for _, bang := range []bool{false, true} {
			command := line
			if bang {
				command += "!"
			}
			t.Run(command, func(t *testing.T) {
				s, sim, srv := aloneScreen(t)
				s.Vim = editor.NewVim()
				typeInto(s, ":"+command)
				press(s, tcell.KeyEnter)
				if memoTabOpen(srv) != !bang {
					t.Fatalf("tab open %v after :%s", memoTabOpen(srv), command)
				}
				if got := lastRow(s, sim); !bang && !strings.Contains(got, ":q! closes it") {
					t.Errorf("bottom row %q after :%s", got, command)
				}
			})
		}
	}
}

func TestColonWDoesNothingAsTheMemoIsSavedAsItIsTyped(t *testing.T) {
	for _, command := range []string{"w", "w!"} {
		t.Run(command, func(t *testing.T) {
			s, sim, srv := aloneScreen(t)
			s.Vim = editor.NewVim()
			typeInto(s, ":"+command)
			press(s, tcell.KeyEnter)
			if got := lastRow(s, sim); got != hint {
				t.Errorf("bottom row %q, want the hint unchanged", got)
			}
			if !memoTabOpen(srv) {
				t.Fatalf(":%s closed the tab", command)
			}
		})
	}
}

func TestTheCloseButtonKeepsTheTabOfTheMemoOnceTheMemoPaneMovedToAnotherTab(t *testing.T) {
	s, sim, srv := aloneScreen(t)
	if err := srv.Client().ClosePane(memoPane); err != nil {
		t.Fatal(err)
	}
	srv.AddPane(herdrtest.Pane{ID: "w1:p3", Tab: "w1:t1", Rect: herdr.Rect{Width: 120, Height: 40}})
	srv.AddPane(herdrtest.Pane{ID: memoPane, Tab: "w1:t2", Label: dock.PaneTitle, Argv: herdrtest.MemoArgv,
		Rect: herdr.Rect{Width: 120, Height: 40}})
	clickCloseTwice(s, sim)
	if !memoTabOpen(srv) {
		t.Fatal("the button closed the memo's tab, which the user's pane is in")
	}
}

func TestTheCloseButtonMakesWayForASearchBeingTyped(t *testing.T) {
	s, sim, _ := aloneScreen(t)
	s.Vim = editor.NewVim()
	typeInto(s, "/a")
	if got := topRow(s, sim); strings.Contains(got, "Close tab") {
		t.Fatalf("top row %q, want no button the search takes the clicks of", got)
	}
}

func TestColonQDoesNotAskToCloseATabAPaneWasSplitOffInSinceTheLastResize(t *testing.T) {
	s, sim, srv := aloneScreen(t)
	s.Vim = editor.NewVim()
	srv.AddPane(herdrtest.Pane{ID: "w1:p3", Tab: "w1:t1", Rect: herdr.Rect{Y: 30, Width: 120, Height: 10}})
	typeInto(s, ":q")
	press(s, tcell.KeyEnter)
	if got := lastRow(s, sim); strings.Contains(got, ":q! closes it") {
		t.Errorf("bottom row %q, want no word of closing the tab the new pane is in", got)
	}
	if !memoTabOpen(srv) {
		t.Fatal(":q closed the tab")
	}
}

func TestWithTheSettingOnTheTabStaysOpenWhenHerdrCannotSayWhetherTheUsersLastPaneClosed(t *testing.T) {
	s, _, srv := dockedScreen(t)
	turnOnClosingTheTab(s)
	if err := srv.Client().ClosePane(userPane); err != nil {
		t.Fatal(err)
	}
	srv.Before("pane.get", func(id string) {
		if id == userPane {
			srv.Fail("pane.get", "server_busy")
		} else {
			srv.Fail("pane.get", "")
		}
	})
	s.tick(time.Now())
	if !memoTabOpen(srv) {
		t.Fatal("the tab closed")
	}
}

func TestWithTheSettingOnATabLeftWithOnlyTheMemoDuringAFailedReadStaysOpenOnALaterResize(t *testing.T) {
	s, sim, srv := dockedScreen(t)
	turnOnClosingTheTab(s)
	if err := srv.Client().ClosePane(userPane); err != nil {
		t.Fatal(err)
	}
	srv.SetLayout(herdr.Rect{Width: 120, Height: 40})
	srv.Fail("pane.layout", "server_busy")
	resized(s, sim, srv, herdr.Rect{Width: 120, Height: 40}, 118)
	srv.Fail("pane.layout", "")
	srv.SetLayout(herdr.Rect{Width: 100, Height: 40})
	resized(s, sim, srv, herdr.Rect{Width: 100, Height: 40}, 98)
	if !memoTabOpen(srv) {
		t.Fatal("the tab closed")
	}
}

func TestWithTheSettingOnTheTabStaysOpenWhenTheUsersLastPaneMovesToAnotherTab(t *testing.T) {
	s, sim, srv := dockedScreen(t)
	turnOnClosingTheTab(s)
	moveToTab(t, srv, herdrtest.Pane{ID: userPane, Tab: "w1:t2", Rect: herdr.Rect{Width: 120, Height: 40}})
	srv.SetLayout(herdr.Rect{Width: 120, Height: 40})
	resized(s, sim, srv, herdr.Rect{Width: 120, Height: 40}, 118)
	if !memoTabOpen(srv) {
		t.Fatal("the tab closed")
	}
}

func TestWithTheSettingOnTheTabStaysOpenAndSaysNothingWhenAPaneIsSplitOffJustBeforeItCloses(t *testing.T) {
	s, sim, srv := dockedScreen(t)
	turnOnClosingTheTab(s)
	if err := srv.Client().ClosePane(userPane); err != nil {
		t.Fatal(err)
	}
	srv.SetLayout(herdr.Rect{Width: 120, Height: 40})
	srv.Before("pane.get", func(id string) {
		if id == memoPane && !srv.HasPane("w1:p3") {
			srv.AddPane(herdrtest.Pane{ID: "w1:p3", Tab: "w1:t1", Rect: herdr.Rect{Y: 30, Width: 120, Height: 10}})
		}
	})
	resized(s, sim, srv, herdr.Rect{Width: 120, Height: 40}, 118)
	if !srv.HasPane("w1:p3") {
		t.Fatal("the tab closed with the pane split off in it")
	}
	if got := lastRow(s, sim); strings.TrimSpace(got) != "" {
		t.Errorf("bottom row %q, want no word of a close nobody asked for", got)
	}
}

func TestColonQBangInAMemoPaneMovedToAnotherTabLeavesItOpen(t *testing.T) {
	s, _, srv := aloneScreen(t)
	s.Vim = editor.NewVim()
	srv.AddPane(herdrtest.Pane{ID: "w1:p3", Tab: "w1:t1", Rect: herdr.Rect{Width: 120, Height: 40}})
	moveToTab(t, srv, herdrtest.Pane{ID: memoPane, Tab: "w1:t2", Label: dock.PaneTitle, Argv: herdrtest.MemoArgv,
		Rect: herdr.Rect{Width: 120, Height: 40}})
	typeInto(s, ":q!")
	press(s, tcell.KeyEnter)
	if !srv.HasPane(memoPane) {
		t.Fatal(":q! closed the memo pane alone in another tab")
	}
}

func turnOnClosingTheTab(s *Screen) { s.CloseTabWhenOnlyMemoLeft = func() bool { return true } }

func TestColonQBangKeepsTheMemoPaneOpenOnceWhileItsMemoCannotBeSaved(t *testing.T) {
	s, sim, srv := dockedScreen(t)
	s.Vim = editor.NewVim()
	unsavable(t, s.Store, s.Key)
	typeInto(s, "inote")
	press(s, tcell.KeyEscape)
	typeInto(s, ":q!")
	press(s, tcell.KeyEnter)
	if !srv.HasPane(memoPane) {
		t.Fatal("the memo pane closed with the memo unsaved")
	}
	if got := lastRow(s, sim); !strings.Contains(got, "again") {
		t.Fatalf("bottom row %q", got)
	}
	typeInto(s, ":q!")
	press(s, tcell.KeyEnter)
	if srv.HasPane(memoPane) {
		t.Fatal("closing again left the memo pane open")
	}
}

func TestColonQBangForgetsTheMemoPaneBeforeItCloses(t *testing.T) {
	s, _, srv := dockedScreen(t)
	s.Vim = editor.NewVim()
	named := "not closed"
	srv.Before("plugin.pane.close", func(string) { named = s.Store.LoadState(s.Key).PaneID })
	typeInto(s, ":q!")
	press(s, tcell.KeyEnter)
	if named != "" {
		t.Fatalf("the state named %q as the memo pane closed", named)
	}
}

func TestColonQBangAgainKeepsOneCopyOfTheUnsavedMemoBeforeItClosesAndNoMoreAsItEnds(t *testing.T) {
	s, _, srv := dockedScreen(t)
	s.Vim = editor.NewVim()
	unsavable(t, s.Store, s.Key)
	var copies []string
	srv.Before("plugin.pane.close", func(string) { copies, _ = s.Store.UnsavedCopies(s.Key) })
	typeInto(s, "inote")
	press(s, tcell.KeyEscape)
	for range 2 {
		typeInto(s, ":q!")
		press(s, tcell.KeyEnter)
	}
	if len(copies) != 1 {
		t.Fatalf("%d copies as the memo pane closed, want 1", len(copies))
	}
	if got, _ := os.ReadFile(copies[0]); string(got) != "note" {
		t.Fatalf("the copy holds %q", got)
	}
	_ = s.saveBeforeExit()
	if again, _ := s.Store.UnsavedCopies(s.Key); len(again) != 1 {
		t.Fatalf("%d copies after the program ended, want the one already kept", len(again))
	}
}

func TestAGoneCopyOfTheUnsavedMemoIsWrittenAgain(t *testing.T) {
	s, _, _ := dockedScreen(t)
	s.Vim = editor.NewVim()
	unsavable(t, s.Store, s.Key)
	typeInto(s, "inote")
	press(s, tcell.KeyEscape)
	_ = s.saveBeforeExit()
	first, _ := s.Store.UnsavedCopies(s.Key)
	for _, path := range first {
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
	}
	_ = s.saveBeforeExit()
	if again, _ := s.Store.UnsavedCopies(s.Key); len(first) != 1 || len(again) != 1 {
		t.Fatalf("%d copies, then %d once the first was gone, want 1 each", len(first), len(again))
	}
}

func TestColonQBangLeavesTheMemoPaneOpenWhenNoCopyOfTheUnsavedMemoCanBeKept(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root writes the copy into a folder closed to everyone")
	}
	s, sim, srv := dockedScreen(t)
	s.Vim = editor.NewVim()
	unsavable(t, s.Store, s.Key)
	// The state's lock is in the same folder as the copies: with no pane named, the close writes no state,
	// so only the missing copy can keep the pane open.
	if err := s.Store.UpdateExistingState(s.Key, func(st *memo.TabState) { st.PaneID = "" }); err != nil {
		t.Fatal(err)
	}
	shut := filepath.Dir(filepath.Dir(s.Store.MemoPath(s.Key)))
	if err := os.Chmod(shut, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(shut, 0o700) })
	typeInto(s, "inote")
	press(s, tcell.KeyEscape)
	for range 2 {
		typeInto(s, ":q!")
		press(s, tcell.KeyEnter)
	}
	if !srv.HasPane(memoPane) {
		t.Fatal("the memo pane closed with neither the memo saved nor a copy kept")
	}
	if got := lastRow(s, sim); !strings.HasPrefix(got, "permission denied") {
		t.Fatalf("bottom row %q, want why no copy was kept", got)
	}
}

func moveToTab(t *testing.T, srv *herdrtest.Server, moved herdrtest.Pane) {
	t.Helper()
	if err := srv.Client().ClosePane(moved.ID); err != nil {
		t.Fatal(err)
	}
	srv.AddPane(moved)
}

func TestWithTheSettingOnTheTabStaysOpenWhenAPaneSplitOffAndLeftAloneMovesToAnotherTab(t *testing.T) {
	s, sim, srv := dockedScreen(t)
	turnOnClosingTheTab(s)
	srv.AddPane(herdrtest.Pane{ID: "w1:p3", Tab: "w1:t1", Rect: herdr.Rect{Y: 20, Width: 82, Height: 20}})
	s.tick(time.Now())
	if err := srv.Client().ClosePane(userPane); err != nil {
		t.Fatal(err)
	}
	s.tick(time.Now())
	moveToTab(t, srv, herdrtest.Pane{ID: "w1:p3", Tab: "w1:t2", Rect: herdr.Rect{Width: 120, Height: 40}})
	srv.SetLayout(herdr.Rect{Width: 120, Height: 40})
	resized(s, sim, srv, herdr.Rect{Width: 120, Height: 40}, 118)
	if !memoTabOpen(srv) {
		t.Fatal("the tab closed")
	}
}

func TestWithTheSettingOnTheTabClosesOnTheNextTickWhenNoResizeCame(t *testing.T) {
	s, _, srv := dockedScreen(t)
	turnOnClosingTheTab(s)
	if err := srv.Client().ClosePane(userPane); err != nil {
		t.Fatal(err)
	}
	s.tick(time.Now())
	if memoTabOpen(srv) {
		t.Fatal("the tab stayed open")
	}
}

func TestWithTheSettingOffTheTabStaysOpenWhenTheUsersLastPaneCloses(t *testing.T) {
	s, sim, srv := dockedScreen(t)
	if err := srv.Client().ClosePane(userPane); err != nil {
		t.Fatal(err)
	}
	srv.SetLayout(herdr.Rect{Width: 120, Height: 40})
	resized(s, sim, srv, herdr.Rect{Width: 120, Height: 40}, 118)
	s.tick(time.Now())
	if !memoTabOpen(srv) {
		t.Fatal("the tab closed")
	}
}

func TestWithTheSettingOnTheTabStaysOpenWhileAnotherPaneOfTheUserIsLeft(t *testing.T) {
	s, sim, srv := dockedScreen(t)
	turnOnClosingTheTab(s)
	srv.AddPane(herdrtest.Pane{ID: "w1:p3", Tab: "w1:t1", Rect: herdr.Rect{Y: 20, Width: 82, Height: 20}})
	s.tick(time.Now())
	if err := srv.Client().ClosePane(userPane); err != nil {
		t.Fatal(err)
	}
	resized(s, sim, srv, herdr.Rect{X: 82, Width: 38, Height: 40}, 36)
	if !srv.HasPane("w1:p3") {
		t.Fatal("the tab closed with a pane of the user in it")
	}
}

func TestWithTheSettingOnAMemoPaneMovedToAnotherTabDoesNotCloseThatTab(t *testing.T) {
	s, sim, srv := dockedScreen(t)
	turnOnClosingTheTab(s)
	if err := srv.Client().ClosePane(userPane); err != nil {
		t.Fatal(err)
	}
	moveToTab(t, srv, herdrtest.Pane{ID: memoPane, Tab: "w1:t2", Label: dock.PaneTitle, Argv: herdrtest.MemoArgv,
		Rect: herdr.Rect{Width: 120, Height: 40}})
	srv.SetLayout(herdr.Rect{Width: 120, Height: 40})
	sim.SetSize(118, 40)
	s.handle(tcell.NewEventResize(118, 40))
	if !srv.HasPane(memoPane) {
		t.Fatal("the memo pane's new tab closed")
	}
}

func TestWithTheSettingOnACloseHerdrRefusesIsShownOnTheBottomRow(t *testing.T) {
	s, sim, srv := dockedScreen(t)
	turnOnClosingTheTab(s)
	srv.Fail("tab.close", "confirmation_required")
	if err := srv.Client().ClosePane(userPane); err != nil {
		t.Fatal(err)
	}
	srv.SetLayout(herdr.Rect{Width: 120, Height: 40})
	resized(s, sim, srv, herdr.Rect{Width: 120, Height: 40}, 118)
	if got := lastRow(s, sim); !strings.Contains(got, "could not close the tab") {
		t.Fatalf("bottom row %q", got)
	}
}

func TestColonQBangLeavesTheMemoPaneOpenAndInTheStateWhenTheUsersLastPaneClosesJustBefore(t *testing.T) {
	s, _, srv := dockedScreen(t)
	s.Vim = editor.NewVim()
	asked := 0
	srv.Before("pane.get", func(id string) {
		if id == memoPane {
			if asked++; asked == 2 {
				_ = srv.Client().ClosePane(userPane)
			}
		}
	})
	typeInto(s, ":q!")
	press(s, tcell.KeyEnter)
	if asked < 2 {
		t.Fatalf(":q! read the memo pane %d times, and never after the user's last pane closed", asked)
	}
	if !srv.HasPane(memoPane) {
		t.Fatal(":q! closed the last pane of the tab")
	}
	if got := s.Store.LoadState(s.Key).PaneID; got != memoPane {
		t.Fatalf("the state names %q, want the memo pane it left open", got)
	}
}

func TestColonQBangReadsThePanesLastAfterKeepingTheCopyAndForgettingThePane(t *testing.T) {
	s, _, srv := dockedScreen(t)
	s.Vim = editor.NewVim()
	unsavable(t, s.Store, s.Key)
	var named string
	var copies []string
	srv.Before("pane.layout", func(string) {
		named = s.Store.LoadState(s.Key).PaneID
		copies, _ = s.Store.UnsavedCopies(s.Key)
	})
	typeInto(s, "inote")
	press(s, tcell.KeyEscape)
	for range 2 {
		typeInto(s, ":q!")
		press(s, tcell.KeyEnter)
	}
	if srv.HasPane(memoPane) {
		t.Fatal("the memo pane stayed open")
	}
	if named != "" || len(copies) != 1 {
		t.Fatalf("the last read of the panes saw the state name %q and %d copies, want none and 1", named, len(copies))
	}
}

func TestColonQBangThatCouldNotPutTheMemoPaneBackInTheStateSaysWhy(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root writes the state into a folder closed to everyone")
	}
	s, sim, srv := dockedScreen(t)
	s.Vim = editor.NewVim()
	shut := filepath.Dir(filepath.Dir(s.Store.MemoPath(s.Key)))
	asked := 0
	srv.Before("pane.layout", func(string) {
		if asked++; asked == 2 {
			_ = srv.Client().ClosePane(userPane)
			_ = os.Chmod(shut, 0)
		}
	})
	t.Cleanup(func() { _ = os.Chmod(shut, 0o700) })
	typeInto(s, ":q!")
	press(s, tcell.KeyEnter)
	if asked < 2 {
		t.Fatalf(":q! read the panes %d times, and never after the user's last pane closed", asked)
	}
	if !srv.HasPane(memoPane) {
		t.Fatal(":q! closed the last pane of the tab")
	}
	if got := lastRow(s, sim); !strings.HasPrefix(got, "permission denied") {
		t.Fatalf("bottom row %q, want why the state could not name the memo pane again", got)
	}
}

func TestColonQBangThatCouldNotCloseTheMemoPaneKeepsItInTheState(t *testing.T) {
	s, sim, srv := dockedScreen(t)
	s.Vim = editor.NewVim()
	if err := s.Store.UpdateState(s.Key, func(st *memo.TabState) { st.ReturnPane = userPane }); err != nil {
		t.Fatal(err)
	}
	srv.Fail("plugin.pane.close", "internal")
	typeInto(s, ":q!")
	press(s, tcell.KeyEnter)
	if got := s.Store.LoadState(s.Key); got.PaneID != memoPane || got.ReturnPane != userPane {
		t.Fatalf("the state names %q to return from %q, want the memo pane still open, returning to %q",
			got.PaneID, got.ReturnPane, userPane)
	}
	if got := lastRow(s, sim); !strings.HasPrefix(got, "plugin.pane.close") {
		t.Fatalf("bottom row %q, want why Herdr did not close the pane", got)
	}
}
