package ui

import (
	"strings"
	"testing"
)

func TestAnOutsideChangeIsMergedWithTheTypedText(t *testing.T) {
	cases := []struct {
		name, base, ours, theirs string
		want                     string
		// told is a word the bottom-row notice must hold; "" means no notice.
		told string
	}{
		{"a line appended outside goes after the typed text", "a\n", "a\ntyped", "a\nfrom the agent\n", "a\ntyped\nfrom the agent\n", ""},
		{"an append to a memo without a final newline", "a", "a typed", "a\nfrom the agent\n", "a typed\nfrom the agent\n", ""},
		{"nothing typed takes the outside version", "a\n", "a\n", "rewritten\n", "rewritten\n", ""},
		{"nothing typed takes an outside clear", "a\n", "a\n", "", "", ""},
		{"both sides made the same change", "a\n", "a\nb\n", "a\nb\n", "a\nb\n", ""},
		{"a clear keeps the typed text", "a\n", "a\ntyped", "", "a\ntyped", "Cleared"},
		{"a clear that left blank lines keeps the typed text", "a\n", "a\ntyped", " \n\n", "a\ntyped", "Cleared"},
		{"a rewrite keeps both versions", "a\n", "a\ntyped", "rewritten\n", "a\ntyped\n\n" + outsideHeading + "rewritten\n", "both"},
		{"text added to the last line is not an appended line", "foo", "foo typed", "foobar", "foo typed\n\n" + outsideHeading + "foobar", "both"},
		{"an end line appended outside is made plain, so the typed text does not become the area", "a\n", "a\ntyped", "a\n<!-- end of pin -->\n", "a\ntyped\n <!-- end of pin -->\n", ""},
		{"a pinned area put outside goes above the typed text", "note\n", "note!\n", "task\n<!-- end of pin -->\nnote\n", "task\n<!-- end of pin -->\nnote!\n", ""},
		{"a pinned area changed outside replaces the old one", "p1\n<!-- end of pin -->\nnote\n", "p1\n<!-- end of pin -->\nnote!\n", "p2\n<!-- end of pin -->\nnote\n", "p2\n<!-- end of pin -->\nnote!\n", ""},
		{"a pinned area put outside on an empty memo goes above the typed text", "", "x", "task\n<!-- end of pin -->\n", "task\n<!-- end of pin -->\nx", ""},
		{"a memo of only a pinned area cleared outside keeps the typed text without it", "p\n<!-- end of pin -->\n", "p\n<!-- end of pin -->\ntyped", "", "typed", ""},
		{"a pinned area removed outside goes", "p1\n<!-- end of pin -->\nnote\n", "p1\n<!-- end of pin -->\nnote!\n", "note\n", "note!\n", ""},
		{"a pinned area changed on both sides keeps both, the outside end line made plain", "p1\n<!-- end of pin -->\nnote\n", "p1 typed\n<!-- end of pin -->\nnote\n", "p2\n<!-- end of pin -->\nnote\n",
			"p1 typed\n<!-- end of pin -->\nnote\n\n" + outsideHeading + "p2\n <!-- end of pin -->\nnote\n", "both"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, notice := merge(c.base, c.ours, c.theirs)
			if got != c.want {
				t.Errorf("merged %q, want %q", got, c.want)
			}
			if c.told == "" && notice != "" || c.told != "" && !strings.Contains(notice, c.told) {
				t.Errorf("notice %q, want one about %q", notice, c.told)
			}
		})
	}
}
