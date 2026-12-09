package dock

import (
	"path/filepath"
	"slices"
)

// Command is what the user asked for.
type Command string

const (
	Toggle Command = "toggle"
	Show   Command = "show"
	Hide   Command = "hide"
	Edit   Command = "edit"
	// Popup shows the memo over the session without touching the layout.
	Popup Command = "popup"
	// Restore reopens a memo pane that was open before Herdr restarted.
	Restore Command = "restore"
)

// Observed is the memo pane of a tab as Herdr shows it now.
type Observed int

const (
	// Closed: the tab has no memo pane.
	Closed Observed = iota
	// Open: the memo pane runs herdr-memo.
	Open
	// Leftover: the memo pane came back from a restart as a plain shell; Herdr does not rerun pane commands.
	Leftover
)

// Step is one change to the tab.
type Step int

const (
	CloseLeftover Step = iota
	CloseMemo
	// OpenMemo opens the memo beside the user's pane, or as a popup when there is no room.
	OpenMemo
	// OpenMemoFocused is OpenMemo with the keyboard moved into the memo.
	OpenMemoFocused
	FocusMemo
	OpenPopup
	// ReopenMemo opens the memo pane even when the tab looks too narrow: before a client attaches,
	// Herdr lays tabs out at a default size, and a popup must not cover a session nobody sees yet.
	ReopenMemo
)

var plans = map[Command]map[Observed][]Step{
	Toggle:  {Closed: {OpenMemo}, Open: {CloseMemo}, Leftover: {CloseLeftover, OpenMemo}},
	Show:    {Closed: {OpenMemo}, Open: {}, Leftover: {CloseLeftover, OpenMemo}},
	Hide:    {Closed: {}, Open: {CloseMemo}, Leftover: {CloseLeftover}},
	Edit:    {Closed: {OpenMemoFocused}, Open: {FocusMemo}, Leftover: {CloseLeftover, OpenMemoFocused}},
	Popup:   {Closed: {OpenPopup}, Open: {OpenPopup}, Leftover: {OpenPopup}},
	Restore: {Closed: {ReopenMemo}, Open: {}, Leftover: {CloseLeftover, ReopenMemo}},
}

// Plan lists the steps that take the tab from what Herdr shows to what the user asked for.
func Plan(cmd Command, now Observed) []Step { return plans[cmd][now] }

// PaneTitle is the label Herdr gives the memo pane (the manifest's pane title).
const PaneTitle = "herdr-memo"

// Classify tells what the pane remembered for a tab is now. A pane id that Herdr gave to another
// pane after a restart, or that moved to another tab, is not ours and must not be closed.
func Classify(found bool, paneTab, tab, label string, foreground [][]string) Observed {
	if !found || paneTab != tab || label != PaneTitle {
		return Closed
	}
	for _, argv := range foreground {
		if len(argv) >= 2 && filepath.Base(argv[0]) == "herdr-memo" && slices.Contains(argv[1:], "ui") {
			return Open
		}
	}
	return Leftover
}
