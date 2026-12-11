package dock

import (
	"math"
	"reflect"
	"testing"

	"herdr-memo/internal/herdr"
)

func TestToggleOpensAClosedMemoAndClosesAnOpenOne(t *testing.T) {
	if got := Plan(Toggle, Closed); !reflect.DeepEqual(got, []Step{OpenMemo}) {
		t.Errorf("closed: %v", got)
	}
	if got := Plan(Toggle, Open); !reflect.DeepEqual(got, []Step{CloseMemo}) {
		t.Errorf("open: %v", got)
	}
}

func TestALeftoverShellFromARestartIsReplacedNotReused(t *testing.T) {
	cases := map[Command][]Step{
		Toggle:  {CloseLeftover, OpenMemo},
		Show:    {CloseLeftover, OpenMemo},
		Edit:    {CloseLeftover, OpenMemoFocused},
		Restore: {CloseLeftover, ReopenMemo},
	}
	for cmd, want := range cases {
		if got := Plan(cmd, Leftover); !reflect.DeepEqual(got, want) {
			t.Errorf("%s on leftover: %v, want %v", cmd, got, want)
		}
	}
	if got := Plan(Hide, Leftover); !reflect.DeepEqual(got, []Step{CloseLeftover}) {
		t.Errorf("hide on leftover: %v", got)
	}
}

func TestShowAndHideDoNothingWhenAlreadyThere(t *testing.T) {
	if got := Plan(Show, Open); len(got) != 0 {
		t.Errorf("show on open: %v", got)
	}
	if got := Plan(Hide, Closed); len(got) != 0 {
		t.Errorf("hide on closed: %v", got)
	}
}

func TestEditMovesTheKeyboardIntoTheMemo(t *testing.T) {
	if got := Plan(Edit, Open); !reflect.DeepEqual(got, []Step{FocusMemo}) {
		t.Errorf("edit on open: %v", got)
	}
	if got := Plan(Edit, Closed); !reflect.DeepEqual(got, []Step{OpenMemoFocused}) {
		t.Errorf("edit on closed: %v", got)
	}
}

func TestClassifyTellsTheMemoFromItsLeftoverAndFromOtherPanes(t *testing.T) {
	memo := herdr.Foreground{Argvs: [][]string{{"/plugins/herdr-memo/bin/herdr-memo", "ui", "dock"}}, Own: true}
	shell := herdr.Foreground{Argvs: [][]string{{"/bin/zsh"}}, Own: true}
	cases := []struct {
		name       string
		found      bool
		paneTab    string
		label      string
		foreground herdr.Foreground
		want       Observed
	}{
		{"memo running", true, "w1:t1", PaneTitle, memo, Open},
		{"shell left by a restart", true, "w1:t1", PaneTitle, shell, Leftover},
		{"program the user started in the shell left by a restart", true, "w1:t1", PaneTitle,
			herdr.Foreground{Argvs: [][]string{{"vim", "notes.md"}}}, KeptLeftover},
		{"leftover shell appending the word ui", true, "w1:t1", PaneTitle,
			herdr.Foreground{Argvs: [][]string{{"/bin/zsh"}, {"/plugins/herdr-memo/bin/herdr-memo", "append", "ui"}}, Own: true}, Leftover},
		{"pane is gone", false, "", "", herdr.Foreground{}, Closed},
		{"id now belongs to another tab", true, "w1:t2", PaneTitle, memo, Closed},
		{"id now belongs to another pane", true, "w1:t1", "", shell, Closed},
	}
	for _, c := range cases {
		if got := Classify(c.found, c.paneTab, "w1:t1", c.label, c.foreground); got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}

func pane(id string, x, y, w, h int) struct {
	PaneID string     `json:"pane_id"`
	Rect   herdr.Rect `json:"rect"`
} {
	return struct {
		PaneID string     `json:"pane_id"`
		Rect   herdr.Rect `json:"rect"`
	}{id, herdr.Rect{X: x, Y: y, Width: w, Height: h}}
}

func onePaneBesideTwoStacked() herdr.Layout {
	l := herdr.Layout{Area: herdr.Rect{Width: 94, Height: 40}}
	l.Panes = append(l.Panes, pane("w1:p1", 0, 0, 47, 40), pane("w1:p2", 47, 0, 47, 20), pane("w1:p3", 47, 20, 47, 20))
	l.Splits = []herdr.Split{
		{ID: "split_1_root", Direction: "right", Ratio: 0.5, Rect: herdr.Rect{Width: 94, Height: 40}},
		{ID: "split_2_1", Direction: "down", Ratio: 0.5, Rect: herdr.Rect{X: 47, Width: 47, Height: 40}},
	}
	return l
}

func TestTheMemoOpensRightOfThePaneOnTheRowsTheUserIsOn(t *testing.T) {
	l := onePaneBesideTwoStacked()
	cases := map[string]string{"w1:p1": "w1:p2", "w1:p2": "w1:p2", "w1:p3": "w1:p3"}
	for focused, want := range cases {
		if got, _, _ := Target(l, focused); got != want {
			t.Errorf("focused %s: target %s, want %s", focused, got, want)
		}
	}
}

func TestTheMemoFitsOnlyWhenTheNeighborKeepsItsMinimumWidth(t *testing.T) {
	if !Fits(78, 36) {
		t.Error("a neighbor left with exactly its minimum width should fit")
	}
	if Fits(77, 36) {
		t.Error("a neighbor left one column short of its minimum width should not fit")
	}
}

func TestSplitBesideFindsTheInnermostSplitSharingTheRightEdge(t *testing.T) {
	l := herdr.Layout{Area: herdr.Rect{Width: 94, Height: 40}}
	l.Panes = append(l.Panes, pane("w1:p1", 0, 0, 47, 40), pane("w1:p2", 47, 0, 9, 40), pane("w1:p5", 56, 0, 38, 40))
	l.Splits = []herdr.Split{
		{ID: "split_1_root", Direction: "right", Rect: herdr.Rect{Width: 94, Height: 40}},
		{ID: "split_3_1", Direction: "right", Rect: herdr.Rect{X: 47, Width: 47, Height: 40}},
	}
	split, path, ok := SplitBeside(l, "w1:p5")
	if !ok || split.ID != "split_3_1" || !reflect.DeepEqual(path, []bool{true}) {
		t.Fatalf("got %s %v %v", split.ID, path, ok)
	}
	if _, path, _ := SplitBeside(l, "w1:p2"); path != nil {
		t.Errorf("a pane with a neighbor only on its right has no split to size: %v", path)
	}
	root, rootPath, _ := SplitBeside(onePaneBesideTwoStacked(), "w1:p2")
	if root.ID != "split_1_root" || len(rootPath) != 0 {
		t.Errorf("root split: %s %v", root.ID, rootPath)
	}
}

// Herdr gives the left child round(width × ratio) columns; the memo gets the rest.
func TestRatioLeavesTheRequestedWidthOnTheRight(t *testing.T) {
	for _, c := range []struct{ split, memo int }{{94, 38}, {174, 38}, {47, 38}, {200, 55}} {
		left := int(math.Round(float64(c.split) * RatioFor(c.split, c.memo)))
		if c.split-left != c.memo {
			t.Errorf("split %d: memo gets %d, want %d", c.split, c.split-left, c.memo)
		}
	}
}
