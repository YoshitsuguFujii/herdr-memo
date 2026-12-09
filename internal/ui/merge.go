package ui

import "strings"

// outsideHeading starts the outside version when both versions of the memo are kept.
const outsideHeading = "## Changed outside herdr-memo\n"

// merge combines the text being edited (ours) with a change made outside (theirs) to the memo both
// started from (base). Nothing either side wrote is lost. clean is false when the user should look.
func merge(base, ours, theirs string) (merged string, clean bool) {
	switch {
	case theirs == ours:
		return ours, true
	case strings.HasPrefix(theirs, base):
		// Lines added at the end, as append does.
		return addLines(ours, strings.TrimPrefix(theirs[len(base):], "\n")), true
	case strings.TrimSpace(theirs) == "":
		return ours, false
	}
	return addLines(ours, "\n"+outsideHeading+theirs), false
}

func addLines(text, lines string) string {
	if text == "" || lines == "" || strings.HasSuffix(text, "\n") {
		return text + lines
	}
	return text + "\n" + lines
}
