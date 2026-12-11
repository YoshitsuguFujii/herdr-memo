package ui

import (
	"math"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"

	"herdr-memo/internal/dock"
	"herdr-memo/internal/editor"
	"herdr-memo/internal/herdr"
	"herdr-memo/internal/herdr/herdrtest"
	"herdr-memo/internal/memo"
)

const (
	userPane = "w1:p1"
	memoPane = "w1:p2"
)

var rootSplit = herdr.Split{ID: "split_1_root", Direction: "right", Rect: herdr.Rect{Width: 120, Height: 40}}

// dockedScreen is a memo pane opened at its default width right of the user's pane.
func dockedScreen(t *testing.T) (*Screen, tcell.SimulationScreen, *herdrtest.Server) {
	t.Helper()
	srv := herdrtest.Start(t)
	srv.SetLayout(herdr.Rect{Width: 120, Height: 40}, rootSplit)
	srv.AddPane(herdrtest.Pane{ID: userPane, Tab: "w1:t1", Rect: herdr.Rect{Width: 82, Height: 40}})
	srv.AddPane(herdrtest.Pane{ID: memoPane, Tab: "w1:t1", Label: dock.PaneTitle, Argv: herdrtest.MemoArgv,
		Rect: herdr.Rect{X: 82, Width: 38, Height: 40}})
	k, _ := memo.KeyFor("default", "w1:t1")
	s := &Screen{Placement: Docked, Key: k, Store: memo.Store{Root: t.TempDir()}, Client: srv.Client(), PaneID: memoPane}
	// As the command that opened the pane leaves it.
	if err := s.Store.UpdateState(k, func(st *memo.TabState) { st.PaneID = memoPane }); err != nil {
		t.Fatal(err)
	}
	if err := s.load(); err != nil {
		t.Fatal(err)
	}
	s.fitWidth(0)
	sim := tcell.NewSimulationScreen("UTF-8")
	if err := s.attach(sim); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(sim.Fini)
	sim.SetSize(36, 40)
	return s, sim, srv
}

// resized lets the screen see its pane at a new rectangle with an inner width of cols.
func resized(s *Screen, sim tcell.SimulationScreen, srv *herdrtest.Server, rect herdr.Rect, cols int) {
	srv.Move(memoPane, rect)
	sim.SetSize(cols, 40)
	s.handle(tcell.NewEventResize(cols, 40))
}

func TestAWidthTheUserGivesTheMemoBesideTheSameNeighborIsRemembered(t *testing.T) {
	s, sim, srv := dockedScreen(t)
	srv.Move(userPane, herdr.Rect{Width: 65, Height: 40})
	resized(s, sim, srv, herdr.Rect{X: 65, Width: 55, Height: 40}, 53)
	if got := s.Store.LoadState(s.Key).Cols; got != 53 {
		t.Fatalf("remembered %d columns, want 53", got)
	}
}

func TestClosingTheNeighborDoesNotChangeTheRememberedWidth(t *testing.T) {
	s, sim, srv := dockedScreen(t)
	if err := srv.Client().ClosePane(userPane); err != nil {
		t.Fatal(err)
	}
	srv.SetLayout(herdr.Rect{Width: 120, Height: 40})
	resized(s, sim, srv, herdr.Rect{Width: 120, Height: 40}, 119)
	if got := s.Store.LoadState(s.Key).Cols; got != 0 {
		t.Fatalf("remembered %d columns from a closed neighbor", got)
	}
}

func TestAWidthThatLeavesTheNeighborTooNarrowIsNotRemembered(t *testing.T) {
	// The first width is the widest memo that leaves the neighbor its minimum.
	for cols, want := range map[int]int{78: 78, 79: 0} {
		s, sim, srv := dockedScreen(t)
		srv.Move(userPane, herdr.Rect{Width: 120 - cols - 2, Height: 40})
		resized(s, sim, srv, herdr.Rect{X: 120 - cols - 2, Width: cols + 2, Height: 40}, cols)
		if got := s.Store.LoadState(s.Key).Cols; got != want {
			t.Errorf("%d columns inside: remembered %d, want %d", cols, got, want)
		}
	}
}

func TestAWindowResizeKeepsTheRememberedWidth(t *testing.T) {
	s, sim, srv := dockedScreen(t)
	if err := s.Store.UpdateState(s.Key, func(st *memo.TabState) { st.Cols = 50 }); err != nil {
		t.Fatal(err)
	}
	wide := herdr.Split{ID: "split_1_root", Direction: "right", Rect: herdr.Rect{Width: 200, Height: 40}}
	srv.SetLayout(herdr.Rect{Width: 200, Height: 40}, wide)
	srv.Move(userPane, herdr.Rect{Width: 137, Height: 40})
	resized(s, sim, srv, herdr.Rect{X: 137, Width: 63, Height: 40}, 61)
	ratios := srv.Ratios()
	if got := s.Store.LoadState(s.Key).Cols; got != 50 {
		t.Fatalf("remembered %d columns, want 50", got)
	}
	// Herdr gives the left side round(width × ratio); the memo keeps 50 columns inside, 52 with borders.
	if left := math.Round(200 * ratios[len(ratios)-1]); 200-left != 52 {
		t.Fatalf("the memo pane gets %v columns", 200-left)
	}
}

// Closing a tab deletes its state while the memo pane is going away; a late resize must not write it back.
func TestAWidthChangeAfterTheTabsStateWasDeletedDoesNotBringItBack(t *testing.T) {
	s, sim, srv := dockedScreen(t)
	if err := s.Store.Delete(s.Key); err != nil {
		t.Fatal(err)
	}
	srv.Move(userPane, herdr.Rect{Width: 65, Height: 40})
	resized(s, sim, srv, herdr.Rect{X: 65, Width: 55, Height: 40}, 53)
	if keys, _ := s.Store.Keys("default"); len(keys) != 0 {
		t.Fatalf("state written back for %v", keys)
	}
}

// Esc returns to the pane the memo was opened from, the pane w1:p3 below the user's pane here; when that
// pane is gone, to the memo's left neighbor.
func TestEscReturnsToThePaneTheMemoWasOpenedFrom(t *testing.T) {
	cases := map[string]struct {
		returnTo, want string
		silence        bool
	}{
		"focused without an answer": {"w1:p3", "w1:p3", true},
		"gone":                      {"w1:p9", userPane, false},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			s, _, srv := dockedScreen(t)
			srv.AddPane(herdrtest.Pane{ID: "w1:p3", Tab: "w1:t1", Rect: herdr.Rect{Y: 40, Width: 120, Height: 10}})
			if err := s.Store.UpdateState(s.Key, func(st *memo.TabState) { st.ReturnPane = c.returnTo }); err != nil {
				t.Fatal(err)
			}
			srv.Focus(memoPane)
			if c.silence {
				srv.Silence("pane.focus")
			}
			s.handle(tcell.NewEventKey(tcell.KeyEscape, 0, 0))
			if got := srv.Focused(); got != c.want {
				t.Fatalf("focus on %q, want %q", got, c.want)
			}
		})
	}
}

// The bottom row is cut at the pane's width, so the hint is looked for by its start where it must not be.
const hintStart = "Closing this tab"

const hint = hintStart + " deletes the memo. Split a pane to keep working."

func TestTheBottomRowSaysWhatToDoOnlyWhileTheMemoPaneIsTheLastPaneOfItsTab(t *testing.T) {
	s, sim, srv := dockedScreen(t)
	if got := lastRow(s, sim); strings.Contains(got, hintStart) {
		t.Fatalf("bottom row %q beside the user's pane", got)
	}
	if err := srv.Client().ClosePane(userPane); err != nil {
		t.Fatal(err)
	}
	srv.SetLayout(herdr.Rect{Width: 120, Height: 40})
	resized(s, sim, srv, herdr.Rect{Width: 120, Height: 40}, 118)
	if got := lastRow(s, sim); !strings.HasPrefix(got, hint) {
		t.Fatalf("bottom row %q, want the hint once the memo pane is the tab's last pane", got)
	}
	srv.AddPane(herdrtest.Pane{ID: "w1:p3", Tab: "w1:t1", Rect: herdr.Rect{Y: 30, Width: 120, Height: 10}})
	srv.Move(memoPane, herdr.Rect{Width: 120, Height: 30})
	sim.SetSize(118, 28)
	s.handle(tcell.NewEventResize(118, 28))
	if got := lastRow(s, sim); strings.Contains(got, hintStart) {
		t.Fatalf("bottom row %q after a pane was split off below the memo", got)
	}
}

func TestTheHintMakesWayForASearchOrAMessageAndComesBackWhenTheSearchIsGivenUp(t *testing.T) {
	s, sim, srv := dockedScreen(t)
	s.Vim = editor.NewVim()
	if err := srv.Client().ClosePane(userPane); err != nil {
		t.Fatal(err)
	}
	srv.SetLayout(herdr.Rect{Width: 120, Height: 40})
	resized(s, sim, srv, herdr.Rect{Width: 120, Height: 40}, 118)
	if got := lastRow(s, sim); !strings.HasPrefix(got, hint) {
		t.Fatalf("bottom row %q, want the hint once the memo pane is the tab's last pane", got)
	}
	typeInto(s, "n")
	if got := lastRow(s, sim); !strings.Contains(got, "No search to repeat") || strings.Contains(got, hintStart) {
		t.Errorf("bottom row %q, want the message in place of the hint", got)
	}
	typeInto(s, "/ab")
	if got := lastRow(s, sim); !strings.HasPrefix(got, "/ab") || strings.Contains(got, hintStart) {
		t.Errorf("bottom row %q, want the search being typed in place of the hint", got)
	}
	press(s, tcell.KeyEscape)
	if got := lastRow(s, sim); !strings.HasPrefix(got, hint) {
		t.Errorf("bottom row %q, want the hint back once the search is given up", got)
	}
}
