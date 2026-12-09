package editor

import (
	"testing"
	"unicode"

	"golang.org/x/text/width"
)

// Text that reaches the terminal must not hold anything a terminal acts on or reorders.
func TestControlAndDirectionCharactersBecomeVisibleSymbols(t *testing.T) {
	cases := map[string]string{
		"escape and bell":     "\x1b[31mred\a",
		"C1 control":          "\u009b2J",
		"delete":              "\x7f",
		"right-to-left marks": "a‮b‏c؜",
		"direction isolates":  "⁦x⁩",
		"embedding and pop":   "‪x‬",
	}
	for name, text := range cases {
		got := Printable(text)
		for _, r := range got {
			if unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r) {
				t.Errorf("%s: %q still holds %U", name, got, r)
			}
		}
	}
}

// The buffer gives a control character one cell. A symbol that East Asian terminals draw two cells
// wide would push the rest of the row right.
func TestEverySymbolForAControlCharacterIsOneCellWideInEastAsianTerminals(t *testing.T) {
	for _, r := range []rune{0x00, 0x1b, 0x1f, 0x7f, 0x85, 0x9b, 0x202e, 0x2066} {
		for _, sym := range Printable(string(r)) {
			if k := width.LookupRune(sym).Kind(); k == width.EastAsianAmbiguous || k == width.EastAsianWide || k == width.EastAsianFullwidth {
				t.Errorf("%U is drawn as %c, which is %v", r, sym, k)
			}
		}
	}
}
