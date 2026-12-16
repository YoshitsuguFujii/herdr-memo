package dock

import (
	"cmp"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"

	"herdr-memo/internal/herdr"
	"herdr-memo/internal/memo"
)

const PluginID = "herdr-memo"

// ActionID is the id Herdr's config uses to bind a key to the command.
func ActionID(cmd Command) string { return PluginID + "." + string(cmd) }

type Controller struct {
	Client herdr.Client
	Store  memo.Store
	// Log gets problems that do not fail the command. Run by Herdr, they go to its plugin log; run from a
	// shell, they show in the terminal.
	Log io.Writer
	// MemoPaneClosesTab is set while the setting is on that has the memo pane close its tab once the user's
	// last pane in it closes. The hooks for a pane closing or exiting then do not notify that only the memo
	// pane is left.
	MemoPaneClosesTab bool
}

// Commands run one at a time: a held key fires toggles faster than they finish, and two toggles
// that both saw the memo closed would open two memo panes.
func (c Controller) Run(cmd Command, k memo.Key, callerPane string) error {
	return c.Store.OneAtATime(k.Instance, func() error { return c.run(cmd, k, callerPane) })
}

func (c Controller) run(cmd Command, k memo.Key, callerPane string) error {
	saved := c.Store.LoadState(k)
	now, st, err := c.observeAndReleaseKeptShell(k, saved)
	if err != nil && cmd == Popup {
		// The popup needs nothing from the memo pane, so a failure over the memo pane does not keep it shut.
		fmt.Fprintf(c.Log, "herdr-memo: opening the popup despite a failure over the memo pane: %v\n", err)
		return c.openPopupFrom(k, &memo.TabState{Cols: saved.Cols}, callerPane)
	}
	if err != nil {
		return err
	}
	// The memo pane, or its leftover, has the keyboard when a key runs the command from there. It is
	// neither where Esc should return to nor, once closed, a pane to open beside.
	if callerPane != "" && callerPane == st.PaneID {
		callerPane = ""
		if now == Open {
			now = OpenFocused
		}
	}
	steps := Plan(cmd, now)
	if slices.Contains(steps, CloseMemo) {
		last, err := c.lastPaneOfTab(k, st.PaneID)
		if err != nil {
			return err
		}
		if last {
			c.tellOnlyMemoLeft()
			return errors.New("not closing the memo pane: it is the last pane in the tab, and the tab and its memo would close with it")
		}
	}
	if callerPane == "" && slices.ContainsFunc(steps, needsCaller) {
		if callerPane, err = c.userPaneOf(k, st.PaneID); err != nil {
			return err
		}
	}
	err = c.apply(steps, k, &st, callerPane)
	if st.PaneID == saved.PaneID && st.ReturnPane == saved.ReturnPane {
		return err
	}
	return errors.Join(err, c.Store.UpdateState(k, func(latest *memo.TabState) {
		latest.PaneID, latest.ReturnPane = st.PaneID, st.ReturnPane
	}))
}

func (c Controller) observeAndReleaseKeptShell(k memo.Key, saved memo.TabState) (Observed, memo.TabState, error) {
	now, err := c.Observe(k, saved)
	if err != nil {
		return Closed, saved, err
	}
	st := saved
	if now == Closed {
		st.PaneID, st.ReturnPane = "", ""
		if st.PaneID, err = c.unrecordedMemoPane(k); err != nil {
			return Closed, saved, err
		}
		if st.PaneID != "" {
			now = Open
		}
	}
	if now == Leftover {
		last, err := c.lastPaneOfTab(k, st.PaneID)
		if err != nil {
			return Closed, saved, err
		}
		if last {
			now = KeptLeftover
		}
	}
	if now == KeptLeftover {
		// Still labelled, the kept shell would be taken for a memo pane: searched for a running memo
		// on every command, and closed as a leftover if a later memo pane's id comes back on it.
		if err := c.Client.ClearPaneLabel(st.PaneID); err != nil {
			return Closed, saved, err
		}
		st.PaneID, st.ReturnPane = "", ""
	}
	return now, st, nil
}

// apply changes st only for the steps Herdr carried out, so a failure part way leaves the state
// describing the panes that are there.
func (c Controller) apply(steps []Step, k memo.Key, st *memo.TabState, callerPane string) error {
	for _, step := range steps {
		var err error
		switch step {
		case CloseLeftover:
			if err = c.Client.ClosePane(st.PaneID); err == nil {
				st.PaneID, st.ReturnPane = "", ""
			}
		case CloseMemo:
			if err = c.Client.ClosePluginPane(st.PaneID); err == nil {
				st.PaneID, st.ReturnPane = "", ""
			}
		case OpenMemo, OpenMemoFocused:
			err = c.open(k, st, callerPane, step == OpenMemoFocused, false)
		case ReopenMemo:
			err = c.open(k, st, callerPane, false, true)
		case OpenPopup:
			err = c.openPopupFrom(k, st, callerPane)
		case LeaveMemo:
			err = ReturnFocus(c.Client, k.TabID, st.PaneID, st.ReturnPane)
		case FocusMemo:
			if err = c.Client.FocusPluginPane(st.PaneID); err == nil {
				st.ReturnPane = callerPane
			}
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// Without an answer it does not fall back to the left neighbor: a focus without an answer may have moved
// the keyboard already, to another pane.
func ReturnFocus(c herdr.Client, tabID, memoPane, returnPane string) error {
	if returnPane != "" {
		pane, found, err := c.Pane(returnPane)
		if err != nil {
			return err
		}
		if found && pane.TabID == tabID {
			if err := c.FocusPane(returnPane); !herdr.Refused(err) {
				return err
			}
		}
	}
	return c.FocusDirection(memoPane, "left")
}

func (c Controller) Observe(k memo.Key, st memo.TabState) (Observed, error) {
	if st.PaneID == "" {
		return Closed, nil
	}
	pane, found, err := c.Client.Pane(st.PaneID)
	if err != nil {
		return Closed, err
	}
	var foreground herdr.Foreground
	if found && pane.TabID == k.TabID && pane.Label == PaneTitle {
		if foreground, err = c.foreground(st.PaneID); err != nil {
			return Closed, err
		}
	}
	return Classify(found, pane.TabID, k.TabID, pane.Label, foreground), nil
}

// A process without its argv fails the command rather than be guessed at: if it were the memo, the pane would
// be closed as a leftover. Only the pane's own process may be the memo, never a program started from its shell.
func (c Controller) foreground(paneID string) (herdr.Foreground, error) {
	fg, err := c.Client.Foreground(paneID)
	if err != nil {
		return herdr.Foreground{}, err
	}
	if fg.Own && !slices.ContainsFunc(fg.Argvs, runsMemo) && slices.ContainsFunc(fg.Argvs, func(argv []string) bool { return len(argv) == 0 }) {
		return herdr.Foreground{}, errors.New("pane.process_info answered a process without its argv")
	}
	return fg, nil
}

// unrecordedMemoPane finds a memo pane running in the tab that the state does not name: one whose open
// got no answer, or that opened just before the command ended. It is used as found, never opened again.
func (c Controller) unrecordedMemoPane(k memo.Key) (string, error) {
	panes, err := c.Client.Panes(k.WorkspaceID)
	if err != nil {
		return "", err
	}
	for _, p := range panes {
		if p.TabID != k.TabID || p.Label != PaneTitle {
			continue
		}
		foreground, err := c.foreground(p.PaneID)
		if err != nil {
			return "", err
		}
		if Classify(true, p.TabID, k.TabID, p.Label, foreground) == Open {
			return p.PaneID, nil
		}
	}
	return "", nil
}

func (c Controller) open(k memo.Key, st *memo.TabState, callerPane string, focus, splitOnly bool) error {
	cols := Cols(st.Cols)
	lay, err := c.Client.Layout(callerPane)
	if err != nil {
		return err
	}
	target, width, ok := Target(lay, callerPane)
	if !ok && splitOnly {
		return fmt.Errorf("tab %s has no pane to open the memo beside", k.TabID)
	}
	if ok && (splitOnly || Fits(width, cols)) {
		id, err := c.Client.OpenPluginPane(herdr.PaneOpen{PluginID: PluginID, Entrypoint: "dock", Placement: "split",
			TargetPane: target, Direction: "right", Focus: focus, Env: tabEnv(k)})
		if err != nil {
			return err
		}
		st.PaneID = id
		if focus {
			st.ReturnPane = callerPane
		}
		return nil
	}
	// The popup sits over the whole session and closes with the memo, so it is not remembered as shown.
	return c.openPopup(k, cols, lay.Area.Width)
}

// openPopupFrom reads the screen's width from any pane: every pane's layout reports the screen
// Herdr sizes a popup against.
func (c Controller) openPopupFrom(k memo.Key, st *memo.TabState, callerPane string) error {
	pane := cmp.Or(callerPane, st.PaneID)
	if pane == "" {
		var err error
		if pane, err = c.userPaneOf(k, st.PaneID); err != nil {
			return err
		}
	}
	lay, err := c.Client.Layout(pane)
	if err != nil {
		return err
	}
	return c.openPopup(k, Cols(st.Cols), lay.Area.Width)
}

// A share of the screen, rather than cells, keeps the popup in proportion when the window resizes;
// cells are used only where the share would be narrower than the memo. Herdr rounds a share down.
func (c Controller) openPopup(k memo.Key, cols, screenWidth int) error {
	var width any = strconv.Itoa(popupWidthPercent) + "%"
	if screenWidth*popupWidthPercent/100 < cols+popupChrome {
		width = cols + popupChrome
	}
	_, err := c.Client.OpenPluginPane(herdr.PaneOpen{PluginID: PluginID, Entrypoint: "popup", Placement: "popup",
		Width: width, Height: "70%", Focus: true, Env: tabEnv(k)})
	return err
}

func tabEnv(k memo.Key) map[string]string { return map[string]string{herdr.MemoTabVar: k.TabID} }

const (
	popupWidthPercent = 60
	// popupChrome is the columns a popup spends on its border and scrollbar.
	popupChrome = 3
)

var onlyMemoLeft = herdr.Notification{
	Title: "Only the memo is left in this tab",
	Body:  "Split a pane to keep working here, or close the tab. Closing the tab deletes the memo too.",
	Sound: "none",
}

// A notification Herdr did not show is not an error, so the reason Herdr gives only goes to the log.
func (c Controller) tellOnlyMemoLeft() {
	shown, reason, err := c.Client.ShowNotification(onlyMemoLeft)
	switch {
	case err != nil:
		fmt.Fprintf(c.Log, "herdr-memo: could not tell that only the memo is left in the tab: %v\n", err)
	case !shown:
		fmt.Fprintf(c.Log, "herdr-memo: Herdr did not show that only the memo is left in the tab: %s\n", reason)
	}
}

// Herdr closes a tab with its last pane, and the memo of a closed tab is forgotten.
func (c Controller) lastPaneOfTab(k memo.Key, memoPane string) (bool, error) {
	panes, err := c.usersPanes(k, memoPane)
	return len(panes) == 0, err
}

func needsCaller(step Step) bool {
	return step == OpenMemo || step == OpenMemoFocused || step == ReopenMemo || step == FocusMemo
}

// userPaneOf finds a pane of the tab other than the memo, to stand in for the calling pane.
func (c Controller) userPaneOf(k memo.Key, memoPane string) (string, error) {
	panes, err := c.usersPanes(k, memoPane)
	if err != nil {
		return "", err
	}
	if len(panes) == 0 {
		return "", fmt.Errorf("tab %s has no pane", k.TabID)
	}
	for _, p := range panes {
		if p.Focused {
			return p.PaneID, nil
		}
	}
	return panes[0].PaneID, nil
}

// usersPanes are the tab's panes other than the memo pane the state names. They are told apart by the
// state, not by the label: the shell left by a memo pane the state never named still has the memo's label.
func (c Controller) usersPanes(k memo.Key, memoPane string) ([]herdr.Pane, error) {
	panes, err := c.Client.Panes(k.WorkspaceID)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(panes, func(p herdr.Pane) bool { return p.TabID != k.TabID || p.PaneID == memoPane }), nil
}
