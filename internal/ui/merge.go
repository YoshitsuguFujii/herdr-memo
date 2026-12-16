package ui

import (
	"strings"

	"herdr-memo/internal/memo"
)

// outsideHeading starts the outside version when both versions of the memo are kept.
const outsideHeading = "## Changed outside herdr-memo\n"

// merge combines the text being edited (ours) with a change made outside (theirs) to the memo both
// started from (base). Nothing typed is lost. notice is set when the user should look.
func merge(base, ours, theirs string) (merged, notice string) {
	switch {
	case theirs == ours:
		return ours, ""
	case ours == base:
		return theirs, ""
	}
	// Before the append and the clear: a pinned area put on an empty memo looks like lines appended to it,
	// and an area removed from a memo of only the area looks like a clear.
	if merged, ok := pinChangedOutside(base, ours, theirs); ok {
		return merged, ""
	}
	switch {
	case appendedLines(base, theirs):
		return addLines(ours, strings.TrimPrefix(theirs[len(base):], "\n")), ""
	case strings.TrimSpace(theirs) == "":
		return ours, "Cleared outside while you typed; your text is kept"
	}
	// The end line of the outside pinned area would otherwise end the area early, and what was typed above
	// it would be replaced with the next pin.
	return addLines(ours, "\n"+outsideHeading+memo.EscapePinEnd(theirs)), "Changed outside while you typed; both versions are kept"
}

// pinChangedOutside takes the pinned area from theirs and the rest from ours, when the change outside was
// to the area alone and the typing was not.
func pinChangedOutside(base, ours, theirs string) (string, bool) {
	basePin, baseRest, baseFound := memo.SplitPin(base)
	ourPin, ourRest, ourFound := memo.SplitPin(ours)
	theirPin, theirRest, _ := memo.SplitPin(theirs)
	if ourPin != basePin || ourFound != baseFound || theirRest != baseRest {
		return "", false
	}
	return memo.JoinPin(theirPin, ourRest), true
}

// appendedLines reports whether theirs is base with whole lines added at the end, as append writes them.
func appendedLines(base, theirs string) bool {
	if !strings.HasPrefix(theirs, base) {
		return false
	}
	return base == "" || strings.HasSuffix(base, "\n") || strings.HasPrefix(theirs[len(base):], "\n")
}

func addLines(text, lines string) string {
	if text == "" || lines == "" || strings.HasSuffix(text, "\n") {
		return text + lines
	}
	return text + "\n" + lines
}
