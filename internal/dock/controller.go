package dock

import (
	"fmt"

	"herdr-memo/internal/herdr"
	"herdr-memo/internal/memo"
)

// PluginID is the manifest id; Herdr needs it to open the memo pane.
const PluginID = "herdr-memo"

// Controller carries out a Command on one tab.
type Controller struct {
	Client herdr.Client
	Store  memo.Store
}

// Run applies cmd to the tab of key. callerPane is the pane the user is in; the memo opens to its right
// and editing returns the keyboard to it.
//
// Commands run one at a time: a held key fires toggles faster than they finish, and two toggles
// that both saw the memo closed would open two memo panes.
func (c Controller) Run(cmd Command, k memo.Key, callerPane string) error {
	return c.Store.OneAtATime(k.Instance, func() error { return c.run(cmd, k, callerPane) })
}

func (c Controller) run(cmd Command, k memo.Key, callerPane string) error {
	st := c.Store.LoadState(k)
	now, err := c.Observe(k, st)
	if err != nil {
		return err
	}
	if callerPane == "" {
		if callerPane, err = c.anyPaneOf(k); err != nil {
			return err
		}
	}
	for _, step := range Plan(cmd, now) {
		switch step {
		case CloseLeftover:
			err = c.Client.ClosePane(st.PaneID)
			st.PaneID, st.Visible = "", false
		case CloseMemo:
			err = c.Client.ClosePluginPane(st.PaneID)
			st.PaneID, st.Visible = "", false
		case OpenMemo, OpenMemoFocused:
			err = c.open(&st, callerPane, step == OpenMemoFocused, false)
		case ReopenMemo:
			err = c.open(&st, callerPane, false, true)
		case OpenPopup:
			err = c.openPopup(st.Cols)
		case FocusMemo:
			st.ReturnPane = callerPane
			err = c.Client.FocusPluginPane(st.PaneID)
		}
		if err != nil {
			return err
		}
	}
	return c.Store.UpdateState(k, func(saved *memo.TabState) {
		saved.Visible, saved.PaneID, saved.ReturnPane = st.Visible, st.PaneID, st.ReturnPane
	})
}

// Observe tells whether the tab shows its memo pane, has a leftover of it, or has none.
func (c Controller) Observe(k memo.Key, st memo.TabState) (Observed, error) {
	if st.PaneID == "" {
		return Closed, nil
	}
	pane, found, err := c.Client.Pane(st.PaneID)
	if err != nil {
		return Closed, err
	}
	var foreground [][]string
	if found && pane.TabID == k.TabID && pane.Label == PaneTitle {
		if foreground, err = c.Client.ForegroundArgv(st.PaneID); err != nil {
			return Closed, err
		}
	}
	return Classify(found, pane.TabID, k.TabID, pane.Label, foreground), nil
}

func (c Controller) open(st *memo.TabState, callerPane string, focus, splitOnly bool) error {
	cols := st.Cols
	if cols <= 0 {
		cols = DefaultCols
	}
	lay, err := c.Client.Layout(callerPane)
	if err != nil {
		return err
	}
	if target, width, ok := Target(lay, callerPane); ok && (splitOnly || Fits(width, cols)) {
		id, err := c.Client.OpenPluginPane(herdr.PaneOpen{PluginID: PluginID, Entrypoint: "dock", Placement: "split",
			TargetPane: target, Direction: "right", Focus: focus})
		if err != nil {
			return err
		}
		st.PaneID, st.Visible = id, true
		if focus {
			st.ReturnPane = callerPane
		}
		return nil
	}
	// The popup sits over the whole session and closes with the memo, so it is not remembered as shown.
	return c.openPopup(cols)
}

func (c Controller) openPopup(cols int) error {
	if cols <= 0 {
		cols = DefaultCols
	}
	_, err := c.Client.OpenPluginPane(herdr.PaneOpen{PluginID: PluginID, Entrypoint: "popup", Placement: "popup",
		Width: cols + popupChrome, Height: "70%", Focus: true})
	return err
}

// popupChrome is the columns a popup spends on its border and scrollbar.
const popupChrome = 3

func (c Controller) anyPaneOf(k memo.Key) (string, error) {
	panes, err := c.Client.Panes(k.WorkspaceID)
	if err != nil {
		return "", err
	}
	for _, p := range panes {
		if p.TabID == k.TabID && p.Label != PaneTitle {
			return p.PaneID, nil
		}
	}
	return "", fmt.Errorf("tab %s has no pane", k.TabID)
}
