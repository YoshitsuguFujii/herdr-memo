package dock

import (
	"path/filepath"
	"slices"

	"herdr-memo/internal/herdr"
)

type Command string

const (
	Toggle  Command = "toggle"
	Show    Command = "show"
	Hide    Command = "hide"
	Edit    Command = "edit"
	Popup   Command = "popup"
	Restore Command = "restore"
)

type Observed int

const (
	Closed Observed = iota
	Open
	// A memo pane comes back from a restart as a plain shell; Herdr does not rerun pane commands.
	Leftover
	// OpenFocused is Open with the command run from the memo pane, which has the keyboard.
	OpenFocused
	// KeptLeftover is a Leftover that is the last pane of its tab, or that runs a program the user started
	// in it. Closing it would close the tab, and the memo with it, or the user's program, so it stays as one
	// of the user's panes: it loses the memo's label and the state no longer names it.
	KeptLeftover
)

type Step int

const (
	CloseLeftover Step = iota
	CloseMemo
	// Opens a popup instead when there is no room.
	OpenMemo
	OpenMemoFocused
	FocusMemo
	// LeaveMemo moves the keyboard back to where it came from, as Esc in the memo pane does.
	LeaveMemo
	OpenPopup
	// ReopenMemo opens the memo pane even when the tab looks too narrow: before a client attaches,
	// Herdr lays tabs out at a default size, and a popup must not cover a session nobody sees yet.
	ReopenMemo
)

var plans = map[Command]map[Observed][]Step{
	Toggle:  {Closed: {OpenMemo}, Open: {CloseMemo}, OpenFocused: {CloseMemo}, Leftover: {CloseLeftover, OpenMemo}, KeptLeftover: {OpenMemo}},
	Show:    {Closed: {OpenMemo}, Open: {}, OpenFocused: {}, Leftover: {CloseLeftover, OpenMemo}, KeptLeftover: {OpenMemo}},
	Hide:    {Closed: {}, Open: {CloseMemo}, OpenFocused: {CloseMemo}, Leftover: {CloseLeftover}, KeptLeftover: {}},
	Edit:    {Closed: {OpenMemoFocused}, Open: {FocusMemo}, OpenFocused: {LeaveMemo}, Leftover: {CloseLeftover, OpenMemoFocused}, KeptLeftover: {OpenMemoFocused}},
	Popup:   {Closed: {OpenPopup}, Open: {OpenPopup}, OpenFocused: {OpenPopup}, Leftover: {OpenPopup}, KeptLeftover: {OpenPopup}},
	Restore: {Closed: {}, Open: {}, OpenFocused: {}, Leftover: {CloseLeftover, ReopenMemo}, KeptLeftover: {ReopenMemo}},
}

func Plan(cmd Command, now Observed) []Step { return plans[cmd][now] }

// PaneTitle is the label Herdr gives the memo pane (the manifest's pane title).
const PaneTitle = "herdr-memo"

const binaryName = "herdr-memo"

// A pane id that Herdr gave to another pane after a restart, or that moved to another tab,
// is not ours and must not be closed.
func Classify(found bool, paneTab, tab, label string, foreground herdr.Foreground) Observed {
	if !found || paneTab != tab || label != PaneTitle {
		return Closed
	}
	if slices.ContainsFunc(foreground.Argvs, runsMemo) {
		return Open
	}
	if !foreground.Own {
		return KeptLeftover
	}
	return Leftover
}

func runsMemo(argv []string) bool {
	return len(argv) >= 2 && filepath.Base(argv[0]) == binaryName && argv[1] == "ui"
}
