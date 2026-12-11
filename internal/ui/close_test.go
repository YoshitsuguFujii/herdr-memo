package ui

import (
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"

	"herdr-memo/internal/editor"
	"herdr-memo/internal/herdr"
	"herdr-memo/internal/herdr/herdrtest"
)

// aloneScreen is a memo pane left as the only pane of its tab.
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

// clickCloseTwice clicks the close button, and again once a double click would be over.
func clickCloseTwice(s *Screen, sim tcell.SimulationScreen) {
	clickCloseButton(s, sim)
	s.closeClicked = s.closeClicked.Add(-closeClickedAfter)
	clickCloseButton(s, sim)
}

// clickCloseButton clicks the close button where the screen's loop, drawing before each event, shows it, or
// the top row's last column when it shows none.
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

func memoTabOpen(srv *herdrtest.Server) bool {
	for _, p := range srv.Panes() {
		if p.Tab == "w1:t1" {
			return true
		}
	}
	return false
}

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
		t.Fatalf("bottom row %q after the first click", got)
	}
	if !memoTabOpen(srv) {
		t.Fatal("the first click closed the tab")
	}
	s.closeClicked = s.closeClicked.Add(-closeClickedAfter)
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
		"wait":          func(s *Screen) { s.tick(time.Now().Add(closeClickedFor)) },
	}
	for name, cancel := range cases {
		t.Run(name, func(t *testing.T) {
			s, sim, srv := aloneScreen(t)
			clickCloseButton(s, sim)
			cancel(s)
			if got := topRow(s, sim); !strings.Contains(got, "[x] Close tab") {
				t.Fatalf("top row %q, want the button back", got)
			}
			s.closeClicked = s.closeClicked.Add(-closeClickedAfter)
			clickCloseButton(s, sim)
			if !memoTabOpen(srv) {
				t.Fatal("one click after the button came back closed the tab")
			}
		})
	}
}

func TestTheCloseButtonIsOnlyThereWhileTheMemoPaneIsTheLastPaneOfItsTab(t *testing.T) {
	s, sim, srv := dockedScreen(t)
	// Vim keys keep the bottom row, which is otherwise empty beside the user's pane.
	s.Vim = editor.NewVim()
	if got := topRow(s, sim); strings.Contains(got, "Close tab") {
		t.Fatalf("top row %q beside the user's pane", got)
	}
	clickCloseTwice(s, sim)
	if !memoTabOpen(srv) {
		t.Fatal("clicks on the bottom row closed a tab with the user's pane in it")
	}
}

func TestTheCloseButtonMakesWayForTextOrTheCursorUnderIt(t *testing.T) {
	s, sim, _ := aloneScreen(t)
	w, _ := sim.Size()
	// The longest top line that leaves the blank before the button.
	fits := w - len(" [x] Close tab ") - 1
	s.buf.SetText(strings.Repeat("a", fits) + "\n")
	if got := topRow(s, sim); !strings.Contains(got, "Close tab") {
		t.Fatalf("top row %q, want the button beside a line that leaves room", got)
	}
	s.buf.LineEnd()
	if got := topRow(s, sim); strings.Contains(got, "Close tab") {
		t.Errorf("top row %q, want the cursor after the line left alone", got)
	}
	s.buf.SetText(strings.Repeat("a", fits+1) + "\n")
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
	if got := lastRow(s, sim); !strings.Contains(got, "Another pane is in the tab") {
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

func TestColonQAndColonQBangBesideTheUsersPaneLeaveTheMemoAndCloseNoTab(t *testing.T) {
	for _, line := range []string{":q", ":q!"} {
		t.Run(line, func(t *testing.T) {
			s, _, srv := dockedScreen(t)
			s.Vim = editor.NewVim()
			srv.Focus(memoPane)
			typeInto(s, line)
			press(s, tcell.KeyEnter)
			if got := srv.Focused(); got != userPane {
				t.Fatalf("focus on %q, want the user's pane", got)
			}
			if !memoTabOpen(srv) {
				t.Fatalf("%s closed the tab beside the user's pane", line)
			}
		})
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
