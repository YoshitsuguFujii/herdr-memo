package ui

import "strings"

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
	case appendedLines(base, theirs):
		return addLines(ours, strings.TrimPrefix(theirs[len(base):], "\n")), ""
	case strings.TrimSpace(theirs) == "":
		return ours, "Cleared outside while you typed; your text is kept"
	}
	return addLines(ours, "\n"+outsideHeading+theirs), "Changed outside while you typed; both versions are kept"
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
