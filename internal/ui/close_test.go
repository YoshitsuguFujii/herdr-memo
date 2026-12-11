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

// aloneScreen is a memo pane left as the only pane of its tab, 78 columns wide.
func aloneScreen(t *testing.T) (*Screen, tcell.SimulationScreen, *herdrtest.Server) {
	t.Helper()
	s, sim, srv := dockedScreen(t)
	if err := srv.Client().ClosePane(userPane); err != nil {
		t.Fatal(err)
	}
	srv.SetLayout(herdr.Rect{Width: 80, Height: 40})
	resized(s, sim, srv, herdr.Rect{Width: 80, Height: 40}, 78)
	return s, sim, srv
}

// clickBottomRight clicks the last column of the bottom row, where the close button ends, on the screen
// drawn as the screen's loop draws it before each event.
func clickBottomRight(s *Screen, sim tcell.SimulationScreen) {
	s.draw()
	w, h := sim.Size()
	s.handle(tcell.NewEventMouse(w-1, h-1, tcell.Button1, tcell.ModNone))
	s.handle(tcell.NewEventMouse(w-1, h-1, tcell.ButtonNone, tcell.ModNone))
}

func memoTabOpen(srv *herdrtest.Server) bool {
	for _, p := range srv.Panes() {
		if p.Tab == "w1:t1" {
			return true
		}
	}
	return false
}

func TestTheCloseButtonClosesTheTabOnTheSecondClick(t *testing.T) {
	s, sim, srv := aloneScreen(t)
	if got := lastRow(s, sim); !strings.HasSuffix(got, "[x] Close tab") {
		t.Fatalf("bottom row %q, want the close button at its right end", got)
	}
	clickBottomRight(s, sim)
	if got := lastRow(s, sim); !strings.HasSuffix(got, "[x] Click again to close") {
		t.Fatalf("bottom row %q after the first click", got)
	}
	if !memoTabOpen(srv) {
		t.Fatal("the first click closed the tab")
	}
	clickBottomRight(s, sim)
	if memoTabOpen(srv) {
		t.Fatalf("panes %+v, want the tab closed by the second click", srv.Panes())
	}
}

func TestTheCloseButtonAsksAgainAfterAKeyOrAWait(t *testing.T) {
	cases := map[string]func(s *Screen){
		"key":  func(s *Screen) { typeInto(s, "a") },
		"wait": func(s *Screen) { s.tick(time.Now().Add(closeClickedFor)) },
	}
	for name, cancel := range cases {
		t.Run(name, func(t *testing.T) {
			s, sim, srv := aloneScreen(t)
			clickBottomRight(s, sim)
			cancel(s)
			if got := lastRow(s, sim); !strings.HasSuffix(got, "[x] Close tab") {
				t.Fatalf("bottom row %q, want the button back", got)
			}
			clickBottomRight(s, sim)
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
	if got := lastRow(s, sim); strings.Contains(got, "Close tab") {
		t.Fatalf("bottom row %q beside the user's pane", got)
	}
	clickBottomRight(s, sim)
	clickBottomRight(s, sim)
	if !memoTabOpen(srv) {
		t.Fatal("clicks on the bottom row closed a tab with the user's pane in it")
	}
}

func TestTheCloseButtonSaysWhyTheTabStayedOpen(t *testing.T) {
	s, sim, srv := aloneScreen(t)
	srv.Fail("tab.close", "confirmation_required")
	clickBottomRight(s, sim)
	clickBottomRight(s, sim)
	if got := lastRow(s, sim); !strings.Contains(got, "could not close the tab") {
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

func TestColonQBesideTheUsersPaneLeavesTheMemoAndClosesNoTab(t *testing.T) {
	s, _, srv := dockedScreen(t)
	s.Vim = editor.NewVim()
	srv.Focus(memoPane)
	typeInto(s, ":q!")
	press(s, tcell.KeyEnter)
	if got := srv.Focused(); got != userPane {
		t.Fatalf("focus on %q, want the user's pane", got)
	}
	if !memoTabOpen(srv) {
		t.Fatal(":q! closed the tab beside the user's pane")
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
