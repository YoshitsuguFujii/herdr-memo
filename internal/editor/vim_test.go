package editor

import (
	"slices"
	"strings"
	"testing"
)

const esc = '\x1b'

// vimKeys types keys the way the memo screen passes them: Esc to Escape, other keys to Key. It reports
// whether the last Esc would leave the memo.
func vimKeys(v *Vim, b *Buffer, keys string) (leave bool) {
	for _, r := range keys {
		if r == esc {
			leave = v.Escape(b)
		} else {
			v.Key(b, r, 80)
		}
	}
	return leave
}

type vimCase struct {
	text, keys, want string
	cur              Cursor
}

func checkVim(t *testing.T, cases map[string]vimCase) {
	t.Helper()
	for name, c := range cases {
		b, v := NewBuffer(c.text), NewVim()
		vimKeys(v, b, c.keys)
		if b.String() != c.want || b.Cursor() != c.cur {
			t.Errorf("%s: %q after %q = %q %+v, want %q %+v", name, c.text, c.keys, b.String(), b.Cursor(), c.want, c.cur)
		}
	}
}

func TestNormalModeMotionsMoveTheCursorWithoutChangingTheText(t *testing.T) {
	checkVim(t, map[string]vimCase{
		"h stops at the line start":            {"ab\ncd", "jhh", "ab\ncd", Cursor{1, 0}},
		"l stops on the last character":        {"ab\ncd", "lll", "ab\ncd", Cursor{0, 1}},
		"j keeps the column":                   {"abc\nd\nefg", "lljj", "abc\nd\nefg", Cursor{2, 2}},
		"k keeps the column h moved to":        {"abc\nabc", "lljhk", "abc\nabc", Cursor{0, 1}},
		"k moves up":                           {"abc\nd", "jk", "abc\nd", Cursor{0, 0}},
		"$ stops on the last character":        {"  ab cd", "$", "  ab cd", Cursor{0, 6}},
		"0 goes to the line start":             {"  ab cd", "$0", "  ab cd", Cursor{0, 0}},
		"^ goes to the first non-blank":        {"  ab cd", "$^", "  ab cd", Cursor{0, 2}},
		"^ goes past a tab":                    {"\tab", "$^", "\tab", Cursor{0, 1}},
		"^ stops on an ideographic space":      {"　ab", "$^", "　ab", Cursor{0, 0}},
		"w goes to the next word":              {"foo bar.baz", "w", "foo bar.baz", Cursor{0, 4}},
		"w stops at punctuation":               {"foo bar.baz", "ww", "foo bar.baz", Cursor{0, 7}},
		"w stops on an empty line":             {"foo\n\nbar", "w", "foo\n\nbar", Cursor{1, 0}},
		"w goes on to the next line":           {"foo\n  bar", "w", "foo\n  bar", Cursor{1, 2}},
		"w stops where the script changes":     {"abc日本語のメモ", "ww", "abc日本語のメモ", Cursor{0, 6}},
		"w stays on the last word at the end":  {"foo bar", "www", "foo bar", Cursor{0, 6}},
		"b goes back to the previous word":     {"foo bar\nbaz", "Gb", "foo bar\nbaz", Cursor{0, 4}},
		"b goes to the start of the word":      {"foo bar", "$b", "foo bar", Cursor{0, 4}},
		"e goes to the end of the word":        {"foo bar", "e", "foo bar", Cursor{0, 2}},
		"e goes on to the next word's end":     {"foo bar", "ee", "foo bar", Cursor{0, 6}},
		"G goes to the last line":              {"a\nb\n  c", "G", "a\nb\n  c", Cursor{2, 2}},
		"gg goes to the first line":            {"  a\nb", "jgg", "  a\nb", Cursor{0, 2}},
		"a key vim keys do not use is ignored": {"abc", "zあ", "abc", Cursor{0, 0}},
	})
}

func TestNormalModeDeletesAndChanges(t *testing.T) {
	checkVim(t, map[string]vimCase{
		"x deletes the character":                                 {"abc", "lx", "ac", Cursor{0, 1}},
		"x on the last character steps back":                      {"abc", "$x", "ab", Cursor{0, 1}},
		"x on an empty line does nothing":                         {"", "x", "", Cursor{0, 0}},
		"dd deletes the line":                                     {"a\nb\nc", "jdd", "a\nc", Cursor{1, 0}},
		"dd on the last line goes up":                             {"a\nb\nc", "Gdd", "a\nb", Cursor{1, 0}},
		"dd on the only line empties it":                          {"abc", "dd", "", Cursor{0, 0}},
		"D deletes to the line end":                               {"abc def", "wD", "abc ", Cursor{0, 3}},
		"dw deletes the word and its blanks":                      {"foo bar", "dw", "bar", Cursor{0, 0}},
		"dw on the last word keeps the line":                      {"foo bar\nbaz", "wdw", "foo \nbaz", Cursor{0, 3}},
		"cw changes only the word":                                {"foo bar", "cwX\x1b", "X bar", Cursor{0, 0}},
		"cw on an ideographic space changes it and the next word": {"foo　bar baz", "3lcwX\x1b", "fooX baz", Cursor{0, 3}},
		"cc changes the whole line":                               {"  foo\nbar", "ccX\x1b", "X\nbar", Cursor{0, 0}},
		"C changes to the line end":                               {"foo bar", "wCX\x1b", "foo X", Cursor{0, 4}},
		"a d and an Esc delete nothing":                           {"abc", "d\x1bx", "bc", Cursor{0, 0}},
		"s on an empty line inserts":                              {"a\n\nb", "jsX\x1b", "a\nX\nb", Cursor{1, 0}},
		"cw on the last line, empty, inserts":                     {"a\n", "jcwX\x1b", "a\nX", Cursor{1, 0}},
		"ciw on an empty line inserts":                            {"a\n\nb", "jciwX\x1b", "a\nX\nb", Cursor{1, 0}},
		"ch at the line start inserts":                            {"abc", "chX\x1b", "Xabc", Cursor{0, 0}},
		"cj on the last line does nothing":                        {"a", "cjiX\x1b", "Xa", Cursor{0, 0}},
	})
}

func TestACountRepeatsAMotionOrACommand(t *testing.T) {
	checkVim(t, map[string]vimCase{
		"3j goes three lines down":                     {"a\nb\nc\nd", "3j", "a\nb\nc\nd", Cursor{3, 0}},
		"3w goes three words on":                       {"foo bar baz qux", "3w", "foo bar baz qux", Cursor{0, 12}},
		"3G goes to the third line":                    {"a\nb\n  c\nd", "3G", "a\nb\n  c\nd", Cursor{2, 2}},
		"2gg goes to the second line":                  {"a\nb\nc", "G2gg", "a\nb\nc", Cursor{1, 0}},
		"2dd deletes two lines":                        {"a\nb\nc\nd", "j2dd", "a\nd", Cursor{1, 0}},
		"dd with a count past the end stops there":     {"a\nb\nc", "j5dd", "a", Cursor{0, 0}},
		"d2w deletes two words":                        {"foo bar baz qux", "d2w", "baz qux", Cursor{0, 0}},
		"counts before and after an operator multiply": {"a b c d e", "2d2w", "e", Cursor{0, 0}},
		"3x deletes three characters":                  {"abcdef", "3x", "def", Cursor{0, 0}},
		"x with a count stops at the line end":         {"abc", "l5x", "a", Cursor{0, 0}},
		"2yy yanks two lines":                          {"a\nb\nc", "2yyGp", "a\nb\nc\na\nb", Cursor{3, 0}},
		"3p puts three times":                          {"ab", "x3p", "baaa", Cursor{0, 3}},
		"10 is a count, not 1 and the motion 0":        {"abcdefghijkl", "10l", "abcdefghijkl", Cursor{0, 10}},
		"counts that multiply past the largest stop":   {"a b c d e", "$99999d99999b", "e", Cursor{0, 0}},
		"99999n over many matches goes round them":     {strings.Repeat("x ", 30000), "/x\r99999n", strings.Repeat("x ", 30000), Cursor{0, 20000}},
		"9999J joins that many lines":                  {strings.Repeat("a\n", 10000), "9999J", strings.Repeat("a ", 9998) + "a\na\n", Cursor{0, 19995}},
		"99999j over many lines stops on the last":     {strings.Repeat("a\n", 20000), "99999j", strings.Repeat("a\n", 20000), Cursor{20000, 0}},
		"99999k over many lines stops on the first":    {strings.Repeat("a\n", 20000), "G99999k", strings.Repeat("a\n", 20000), Cursor{0, 0}},
	})
}

func TestACommandRepeatedByAHugeCountStopsShortOfFillingTheMemory(t *testing.T) {
	cases := map[string]struct{ text, keys, pasted string }{
		"p of characters":                {strings.Repeat("x", 100), "y$99999p", ""},
		"p of lines":                     {strings.Repeat("x", 100), "yy99999p", ""},
		"> in visual mode":               {strings.Repeat("x\n", 100), "VG99999>", ""},
		"an insert of text pasted in it": {strings.Repeat("x", 100), "99999i", strings.Repeat("y", 100)},
	}
	const mebibyte = 1 << 20
	for name, c := range cases {
		b, v := NewBuffer(c.text), NewVim()
		vimKeys(v, b, c.keys)
		if c.pasted != "" {
			v.Paste(b, c.pasted)
			vimKeys(v, b, "\x1b")
		}
		if repeated := len(b.String()) - len(c.text) - len(c.pasted); repeated <= 0 || repeated > mebibyte {
			t.Errorf("%s: the count made %d bytes, want some and no more than a mebibyte", name, repeated)
		}
	}
}

func TestAShiftInVisualModeIndentsAsManyTimesAsALargeCount(t *testing.T) {
	b, v := NewBuffer("a"), NewVim()
	vimKeys(v, b, "V99999>")
	if want := strings.Repeat("  ", 99999) + "a"; b.String() != want {
		t.Fatalf("indented by %d blanks", len(b.String())-1)
	}
}

func TestEachOperatorTakesTheTextAMotionMovesOver(t *testing.T) {
	checkVim(t, map[string]vimCase{
		"de deletes to the end of the word":              {"foo bar", "lde", "f bar", Cursor{0, 1}},
		"db deletes back to the start of the word":       {"foo bar", "$db", "foo r", Cursor{0, 4}},
		"d$ deletes to the end of the line":              {"foo bar", "wd$", "foo ", Cursor{0, 3}},
		"d0 deletes back to the start of the line":       {"foo bar", "wd0", "bar", Cursor{0, 0}},
		"d^ deletes back to the first non-blank":         {"  foo bar", "wwd^", "  bar", Cursor{0, 2}},
		"dh deletes the character before":                {"abc", "ldh", "bc", Cursor{0, 0}},
		"dj deletes the line and the one below":          {"a\nb\nc", "dj", "c", Cursor{0, 0}},
		"dk deletes the line and the one above":          {"a\nb\nc", "jdk", "c", Cursor{0, 0}},
		"dG deletes to the last line":                    {"a\nb\nc", "jdG", "a", Cursor{0, 0}},
		"dgg deletes to the first line":                  {"a\nb\nc", "jdgg", "c", Cursor{0, 0}},
		"cb changes back to the start of the word":       {"foo bar", "$cbX\x1b", "foo Xr", Cursor{0, 4}},
		"yw yanks the word and its blanks":               {"foo bar", "ywP", "foo foo bar", Cursor{0, 3}},
		"ye yanks up to the end of the word":             {"foo bar", "ye$p", "foo barfoo", Cursor{0, 9}},
		"db at the start of a line keeps the line break": {"foo bar\nbaz", "jdb", "foo \nbaz", Cursor{0, 3}},
		"dw that ends on a later line takes whole lines": {"foo\n\nbar", "d2w", "bar", Cursor{0, 0}},
		"dw on the last word deletes to the end":         {"foo bar", "wdw", "foo ", Cursor{0, 3}},
		"a motion that cannot move deletes nothing":      {"abc", "dh", "abc", Cursor{0, 0}},
		"a key that is no motion ends the operator":      {"abc", "dあx", "bc", Cursor{0, 0}},
	})
}

func TestFindingACharacterInTheLine(t *testing.T) {
	checkVim(t, map[string]vimCase{
		"f goes to the character":                       {"a,b,c", "f,", "a,b,c", Cursor{0, 1}},
		"2f goes to the second one":                     {"a,b,c", "2f,", "a,b,c", Cursor{0, 3}},
		"t stops before the character":                  {"a,b,c", "lt,", "a,b,c", Cursor{0, 2}},
		"F goes back to the character":                  {"a,b,c", "$F,", "a,b,c", Cursor{0, 3}},
		"T stops after the character":                   {"a,b,c", "$T,", "a,b,c", Cursor{0, 4}},
		"f finds a wide character":                      {"メモの中身", "fの", "メモの中身", Cursor{0, 2}},
		"f that finds nothing stays":                    {"abc", "fz", "abc", Cursor{0, 0}},
		"; finds the same character again":              {"a,b,c,d", "f,;", "a,b,c,d", Cursor{0, 3}},
		", finds it again the other way":                {"a,b,c,d", "f,;,", "a,b,c,d", Cursor{0, 1}},
		"; after t does not stay next to it":            {"a,b,c", "t,;", "a,b,c", Cursor{0, 2}},
		"; with nothing found before does nothing":      {"a,b", ";", "a,b", Cursor{0, 0}},
		"df deletes through the character":              {"f(a, b) x", "df)", " x", Cursor{0, 0}},
		"dt deletes up to the character":                {"f(a, b) x", "f(ldt)", "f() x", Cursor{0, 2}},
		"dF deletes back to the character":              {"f(a, b) x", "f)dF(", "f) x", Cursor{0, 1}},
		"c; changes through the character found before": {"a.b.c", "f.0c;X\x1b", "Xb.c", Cursor{0, 0}},
		"a key after f that is no character ends it":    {"a,b", "f\x03x", ",b", Cursor{0, 0}},
	})
}

func TestTextObjectsTakeTheTextAroundTheCursor(t *testing.T) {
	checkVim(t, map[string]vimCase{
		"diw deletes the word":                            {"foo.bar baz", "diw", ".bar baz", Cursor{0, 0}},
		"diw on blanks deletes the blanks":                {"a  b", "ldiw", "ab", Cursor{0, 1}},
		"diw deletes a run of one script":                 {"abc日本語のメモ", "fのdiw", "abc日本語メモ", Cursor{0, 6}},
		"daw deletes the word and the blanks after it":    {"foo bar  baz", "wdaw", "foo baz", Cursor{0, 4}},
		"daw on the last word takes the blanks before it": {"foo bar", "$daw", "foo", Cursor{0, 2}},
		"daw on blanks takes the word after them":         {"a  b", "ldaw", "a", Cursor{0, 0}},
		"diW deletes up to the blanks":                    {"foo.bar baz", "diW", " baz", Cursor{0, 0}},
		"daW deletes up to the next WORD":                 {"foo.bar baz", "daW", "baz", Cursor{0, 0}},
		"yiw yanks the word under the cursor":             {"foo bar", "lyiw$p", "foo barfoo", Cursor{0, 9}},
		`di" deletes inside the quotes`:                   {`say "hi" now`, `fhdi"`, `say "" now`, Cursor{0, 5}},
		`da" takes the quotes and the blanks after them`:  {`say "hi" now`, `da"`, "say now", Cursor{0, 4}},
		`da" takes the blanks before when none follow`:    {`say "hi"`, `fhda"`, "say", Cursor{0, 2}},
		`da" leaves an ideographic space after it`:        {`x "a"　b`, `fada"`, "x　b", Cursor{0, 1}},
		`di" between two pairs takes the text between`:    {`a "b" c "d"`, `fcdi"`, `a "b""d"`, Cursor{0, 5}},
		`di" on a closing quote takes its pair`:           {`a "b" c "d"`, `$di"`, `a "b" c ""`, Cursor{0, 9}},
		`ci" before the quotes changes the first pair`:    {`x = "a"`, `ci"b` + "\x1b", `x = "b"`, Cursor{0, 5}},
		"di' deletes inside single quotes":                {"say 'hi'", "fhdi'", "say ''", Cursor{0, 5}},
		"di' with one quote does nothing":                 {"it's", "di'", "it's", Cursor{0, 0}},
		"di( deletes inside the parentheses":              {"f(a, b) x", "fadi(", "f() x", Cursor{0, 2}},
		"da( takes the parentheses":                       {"f(a, b) x", "fada(", "f x", Cursor{0, 1}},
		"di) is di(":                                      {"f(a, b) x", "fadi)", "f() x", Cursor{0, 2}},
		"di( takes the innermost pair":                    {"(a (b) c)", "fbda(", "(a  c)", Cursor{0, 3}},
		"di( on a closing parenthesis takes its pair":     {"(a (b) c)", "$di(", "()", Cursor{0, 1}},
		"di( across lines":                                {"f(a,\n b) x", "jdi(", "f() x", Cursor{0, 2}},
		"di( outside parentheses takes the next pair":     {"a (b) c", "di(", "a () c", Cursor{0, 3}},
		"di[ deletes inside the brackets":                 {"a [b] c", "fbdi[", "a [] c", Cursor{0, 3}},
		"di{ deletes the lines of a block":                {"if {\n  a\n  b\n}", "jdi{", "if {\n}", Cursor{1, 0}},
		"ci{ changes the lines of a block to one":         {"if {\n  a\n  b\n}", "jci{X\x1b", "if {\nX\n}", Cursor{1, 0}},
		"di{ on an empty block does nothing":              {"x {}", "f{di{", "x {}", Cursor{0, 3}},
		"di( with no parentheses does nothing":            {"abc", "di(", "abc", Cursor{0, 0}},
		"diw on an empty line does nothing":               {"a\n\nb", "jdiw", "a\n\nb", Cursor{1, 0}},
		"d2iw takes the word and the blanks after it":     {"foo bar baz", "d2iw", "bar baz", Cursor{0, 0}},
		"d3iw takes the next word too":                    {"foo bar baz", "d3iw", " baz", Cursor{0, 0}},
		"d2aw takes two words and their blanks":           {"foo bar baz qux", "d2aw", "baz qux", Cursor{0, 0}},
		"2daw is d2aw":                                    {"foo bar baz qux", "2daw", "baz qux", Cursor{0, 0}},
		"d2aw on blanks takes the next two words":         {"a  b c d", "ld2aw", "a d", Cursor{0, 1}},
		"a count past the line end stops there":           {"foo bar", "d5aw", "", Cursor{0, 0}},
		`d2i" takes the quotes but not the blanks`:        {`say "hi" now`, `fhd2i"`, "say  now", Cursor{0, 4}},
		"c2i( changes inside the pair around the inner":   {"(a (b) c)", "fbc2i(X\x1b", "(X)", Cursor{0, 1}},
		"d2a( takes the outer parentheses":                {"x(a (b) c)y", "fbd2a(", "xy", Cursor{0, 1}},
		"d2i( with no outer pair does nothing":            {"a (b) c", "fbd2i(", "a (b) c", Cursor{0, 3}},
		"d2i( counts a pair closed before the cursor out": {"((a) (b))", "fbd2i(", "()", Cursor{0, 1}},
	})
}

func TestReplaceToggleCaseAndJoin(t *testing.T) {
	checkVim(t, map[string]vimCase{
		"r replaces the character":                                   {"abc", "lrx", "axc", Cursor{0, 1}},
		"3r replaces three characters":                               {"abcd", "3rx", "xxxd", Cursor{0, 2}},
		"r with a count past the line end does nothing":              {"abc", "4rx", "abc", Cursor{0, 0}},
		"r replaces with a wide character":                           {"abc", "rあ", "あbc", Cursor{0, 0}},
		"r and Ctrl+C replace nothing":                               {"abc", "r\x03x", "bc", Cursor{0, 0}},
		"~ switches the case and moves on":                           {"abC", "~", "AbC", Cursor{0, 1}},
		"~ with a count stops at the line end":                       {"abC", "5~", "ABc", Cursor{0, 2}},
		"J joins the next line with a space":                         {"a\n  b\nc", "J", "a b\nc", Cursor{0, 1}},
		"J adds no space after a blank":                              {"a \nb", "J", "a b", Cursor{0, 2}},
		"J adds no space before a )":                                 {"a\n)b", "J", "a)b", Cursor{0, 1}},
		"3J joins three lines":                                       {"a\nb\nc\nd", "3J", "a b c\nd", Cursor{0, 3}},
		"J adds no space for an empty line":                          {"a\n\nb", "3J", "a b", Cursor{0, 1}},
		"J on the last line does nothing":                            {"a\nb", "jJ", "a\nb", Cursor{1, 0}},
		"J keeps an ideographic space at the start of the next line": {"a\n\t　b", "J", "a 　b", Cursor{0, 1}},
	})
}

func TestCtrlAAndCtrlXAddToTheNumberAtOrAfterTheCursor(t *testing.T) {
	checkVim(t, map[string]vimCase{
		"Ctrl+A adds one to the number under the cursor":                            {"x 41 y", "2l\x01", "x 42 y", Cursor{0, 3}},
		"Ctrl+A takes the whole number from its last digit":                         {"x 199", "$\x01", "x 200", Cursor{0, 4}},
		"Ctrl+A goes on to the first number after the cursor":                       {"a 9 b 5", "\x01", "a 10 b 5", Cursor{0, 3}},
		"Ctrl+X takes one off":                                                      {"10", "\x18", "9", Cursor{0, 0}},
		"a count adds that many":                                                    {"7", "5\x01", "12", Cursor{0, 1}},
		"a count takes that many off":                                               {"7", "9\x18", "-2", Cursor{0, 1}},
		"a minus right before the number makes it negative":                         {"x-3", "\x01", "x-2", Cursor{0, 2}},
		"a minus between numbers is taken as negative, as in vim":                   {"2026-01-09", "$\x01", "2026-01-08", Cursor{0, 9}},
		"from the minus it takes the number after it":                               {"a -5", "ll\x01", "a -4", Cursor{0, 3}},
		"Ctrl+X below zero puts a minus in front":                                   {"0", "\x18", "-1", Cursor{0, 1}},
		"Ctrl+A up to zero takes the minus away":                                    {"-1", "\x01", "0", Cursor{0, 0}},
		"leading zeros keep the number as wide":                                     {"007", "\x01", "008", Cursor{0, 2}},
		"a number that grows past its zeros takes their place":                      {"099", "\x01", "100", Cursor{0, 2}},
		"a number of any length":                                                    {"99999999999999999999", "\x01", "100000000000000000000", Cursor{0, 20}},
		"a number before the cursor is left as it is":                               {"5 a", "ll\x01", "5 a", Cursor{0, 2}},
		"a number on another line is left as it is":                                 {"a\n5", "\x01", "a\n5", Cursor{0, 0}},
		"the digits after 0x are left as they are":                                  {"0x10", "3l\x01", "0x10", Cursor{0, 3}},
		"the digits after 0X are left as they are":                                  {"0X10", "3l\x01", "0X10", Cursor{0, 3}},
		"the digits after 0b are left as they are":                                  {"0b10", "3l\x01", "0b10", Cursor{0, 3}},
		"the digits after 0B are left as they are":                                  {"0B10", "3l\x01", "0B10", Cursor{0, 3}},
		"the 0 of 0x is left as it is":                                              {"0x1F", "\x01", "0x1F", Cursor{0, 0}},
		"the 0 of 0X is left as it is":                                              {"0X1F", "\x01", "0X1F", Cursor{0, 0}},
		"the 0 of 0b is left as it is":                                              {"0b1", "\x01", "0b1", Cursor{0, 0}},
		"the 0 of 0B is left as it is":                                              {"0B1", "\x01", "0B1", Cursor{0, 0}},
		"digits after an x with no 0 before it are a number":                        {"x10", "\x01", "x11", Cursor{0, 2}},
		"a number other than 0 before an x is a number":                             {"10x", "\x01", "11x", Cursor{0, 1}},
		"the digits after a letter of a hexadecimal number are left as they are":    {"0xA5", "3l\x01", "0xA5", Cursor{0, 3}},
		"from the x of 0x it does not go on to the digits of the same number":       {"0xA5", "l\x01", "0xA5", Cursor{0, 1}},
		"from a letter of a hexadecimal number it does not go on to its digits":     {"0xA5", "2l\x01", "0xA5", Cursor{0, 2}},
		"from the last letter of a hexadecimal number it does not go on":            {"0xFF10", "3l\x01", "0xFF10", Cursor{0, 3}},
		"from a letter between the digits of a hexadecimal number is left as it is": {"0x1F9", "3l\x01", "0x1F9", Cursor{0, 3}},
		"a number after a hexadecimal number the cursor is on is left as it is":     {"0xA 5", "l\x01", "0xA 5", Cursor{0, 1}},
		"a number after a hexadecimal number the cursor is before is left as it is": {"a 0x10 5", "\x01", "a 0x10 5", Cursor{0, 0}},
		"a 0 at the end of another number does not start a hexadecimal number":      {"800x600", "$\x01", "800x601", Cursor{0, 6}},
		"a 0 at the end of a word does not start a binary number":                   {"a0b5", "$\x01", "a0b6", Cursor{0, 3}},
		"digits other than 0 and 1 after 0b are a number":                           {"0b2", "$\x01", "0b3", Cursor{0, 2}},
		". adds again":                                       {"1", "\x01.", "3", Cursor{0, 0}},
		". adds the count again":                             {"1", "2\x01.", "5", Cursor{0, 0}},
		"a count for . replaces the count":                   {"1", "\x013.", "5", Cursor{0, 0}},
		". takes off again":                                  {"5", "\x18.", "3", Cursor{0, 0}},
		"u takes the change back":                            {"x 41", "\x01u", "x 41", Cursor{0, 0}},
		"Ctrl+A on a line with no number is no change for .": {"5\na", "\x18j\x01k.", "3\na", Cursor{0, 0}},
		"Ctrl+A in visual mode does nothing":                 {"5", "v\x01\x1b", "5", Cursor{0, 0}},
	})
}

func TestShiftingLinesByTwoSpaces(t *testing.T) {
	checkVim(t, map[string]vimCase{
		">> indents the line":                        {"a\nb", ">>", "  a\nb", Cursor{0, 2}},
		"3>> indents three lines but not empty ones": {"a\n\nb\nc", "3>>", "  a\n\n  b\nc", Cursor{0, 2}},
		">j indents the line and the one below":      {"a\nb\nc", ">j", "  a\n  b\nc", Cursor{0, 2}},
		"<< takes two blanks off":                    {"   a", "<<", " a", Cursor{0, 1}},
		"<< takes the one blank there is":            {" a", "<<", "a", Cursor{0, 0}},
		"<< on a line with no indent does nothing":   {"a", "<<", "a", Cursor{0, 0}},
		"<< that does nothing is no step for u":      {"ab", "x<<u", "ab", Cursor{0, 0}},
		"<< keeps an ideographic space":              {"　a", "<<", "　a", Cursor{0, 0}},
		"<k takes blanks off the line above too":     {"  a\n  b", "j<k", "a\nb", Cursor{0, 0}},
		". indents again":                            {"a", ">>.", "    a", Cursor{0, 4}},
	})
}

func TestKeysThatStandForAnOperatorWithAMotion(t *testing.T) {
	checkVim(t, map[string]vimCase{
		"X deletes the character before":         {"abc", "lX", "bc", Cursor{0, 0}},
		"s changes the character":                {"abc", "lsX\x1b", "aXc", Cursor{0, 1}},
		"S changes the whole line":               {"  ab\ncd", "SX\x1b", "X\ncd", Cursor{0, 0}},
		"Y yanks the line":                       {"ab\ncd", "Yjp", "ab\ncd\nab", Cursor{2, 0}},
		"2D deletes to the end of the next line": {"abc\ndef\ng", "l2D", "a\ng", Cursor{0, 0}},
	})
}

func TestYankAndPutUseOneRegister(t *testing.T) {
	checkVim(t, map[string]vimCase{
		"yy p puts the line below":                               {"a\nb", "yyp", "a\na\nb", Cursor{1, 0}},
		"yy P puts the line above":                               {"a\nb", "jyykP", "b\na\nb", Cursor{0, 0}},
		"dd p moves the line down":                               {"a\nb\nc", "ddp", "b\na\nc", Cursor{1, 0}},
		"x p swaps two characters":                               {"abc", "xp", "bac", Cursor{0, 1}},
		"x P puts the character back":                            {"abc", "lxP", "abc", Cursor{0, 1}},
		"p with nothing yanked does nothing":                     {"abc", "p", "abc", Cursor{0, 0}},
		"p of more than one line leaves the cursor at its start": {"ab\ncd", "lvjy$p", "abb\ncd\ncd", Cursor{0, 2}},
		"a yank that takes nothing keeps the register":           {"ab\n", "yljy$p", "ab\na", Cursor{1, 0}},
		"a selection that takes nothing keeps the register":      {"ab\n", "yljvyp", "ab\na", Cursor{1, 0}},
		"yy on an empty line yanks the empty line":               {"\nb", "yyjp", "\nb\n", Cursor{2, 0}},
	})
}

func TestOnlyYanksThatTakeTextGoToTheClipboard(t *testing.T) {
	cases := map[string]struct {
		text, keys string
		copied     []string
	}{
		"yw":                   {"foo bar", "yw", []string{"foo "}},
		"yy":                   {"a\nb", "yy", []string{"a"}},
		"2yy":                  {"a\nb\nc", "2yy", []string{"a\nb"}},
		"Y":                    {"a\nb", "Y", []string{"a"}},
		"y in visual mode":     {"abc", "vly", []string{"ab"}},
		"y in line selection":  {"a\nb", "Vjy", []string{"a\nb"}},
		"y in block selection": {"abc\ndef", "l\x16jly", []string{"bc\nef"}},
		"d in block selection": {"abc\ndef", "l\x16jld", nil},
		"x":                    {"abc", "x", nil},
		"dd":                   {"a\nb", "dd", nil},
		"dw":                   {"a b", "dw", nil},
		"cw":                   {"a b", "cwX\x1b", nil},
		"d in visual mode":     {"abc", "vld", nil},
		"yy on an empty line":  {"\nb", "yy", nil},
		"y0 at the line start": {"abc", "y0", nil},
		"y$ on an empty line":  {"a\n", "jy$", nil},
		"y in visual mode on the last line, empty": {"a\n", "jvy", nil},
	}
	for name, c := range cases {
		var copied []string
		b, v := NewBuffer(c.text), NewVim()
		v.Copy = func(text string) { copied = append(copied, text) }
		vimKeys(v, b, c.keys)
		if !slices.Equal(copied, c.copied) {
			t.Errorf("%s: copied %q, want %q", name, copied, c.copied)
		}
	}
}

func TestKeysThatEnterInsertModeAndEscThatLeavesIt(t *testing.T) {
	checkVim(t, map[string]vimCase{
		"i inserts before the cursor":            {"abc", "liX\x1b", "aXbc", Cursor{0, 1}},
		"a inserts after the cursor":             {"abc", "laX\x1b", "abXc", Cursor{0, 2}},
		"I inserts before the first non-blank":   {"  abc", "$IX\x1b", "  Xabc", Cursor{0, 2}},
		"I inserts before an ideographic space":  {"　abc", "$IX\x1b", "X　abc", Cursor{0, 0}},
		"A inserts at the line end":              {"abc", "AX\x1b", "abcX", Cursor{0, 3}},
		"o opens a line below":                   {"a\nb", "oX\x1b", "a\nX\nb", Cursor{1, 0}},
		"O opens a line above":                   {"a\nb", "jOX\x1b", "a\nX\nb", Cursor{1, 0}},
		"typed vim keys are text in insert mode": {"", "ihjkl\x1b", "hjkl", Cursor{0, 3}},
	})
}

func TestACountTypesTheInsertedTextThatManyTimes(t *testing.T) {
	checkVim(t, map[string]vimCase{
		"3i":                         {"ab", "l3iX\x1b", "aXXXb", Cursor{0, 3}},
		"3a":                         {"ab", "3aX\x1b", "aXXXb", Cursor{0, 3}},
		"3A":                         {"a", "3AXY\x1b", "aXYXYXY", Cursor{0, 6}},
		"3o opens three lines":       {"a\nb", "3ofoo\x1b", "a\nfoo\nfoo\nfoo\nb", Cursor{3, 2}},
		"3O opens three lines above": {"a", "3OX\x1b", "X\nX\nX\na", Cursor{2, 0}},
		"line breaks typed":          {"", "2ia\rb\x1b", "a\nba\nb", Cursor{2, 0}},
		"the insert is one step":     {"ab", "3iX\x1bu", "ab", Cursor{0, 0}},
		". types it as many times":   {"a\nb", "2AX\x1bj.", "aXX\nbXX", Cursor{1, 2}},
		"a count for . replaces it":  {"a\nb", "AX\x1bj3.", "aX\nbXXX", Cursor{1, 3}},
	})
}

func TestUndoTakesBackOneCommandOrOneInsertAtATime(t *testing.T) {
	checkVim(t, map[string]vimCase{
		"each command is a step":                   {"abc", "xxu", "bc", Cursor{0, 0}},
		"every step can be taken back":             {"abc", "xxuu", "abc", Cursor{0, 0}},
		"an insert up to Esc is one step":          {"a", "AXYZ\x1bu", "a", Cursor{0, 0}},
		"a change and its typed text are one step": {"foo bar", "wcwX\x1bu", "foo bar", Cursor{0, 4}},
		"an insert with nothing typed is no step":  {"ab", "xi\x1bu", "ab", Cursor{0, 0}},
		"motions are no step":                      {"ab\ncd", "xjlu", "ab\ncd", Cursor{0, 0}},
		"u with nothing to take back does nothing": {"ab", "u", "ab", Cursor{0, 0}},
	})
}

func TestCtrlRMakesAgainWhatUndoTookBack(t *testing.T) {
	checkVim(t, map[string]vimCase{
		"Ctrl+R makes the step again":                          {"abc", "xu\x12", "bc", Cursor{0, 0}},
		"Ctrl+R goes where the change started":                 {"a\nb\nc", "jddggu\x12", "a\nc", Cursor{1, 0}},
		"a count takes that many steps":                        {"abcd", "xxxuuu2\x12", "cd", Cursor{0, 0}},
		"u with a count takes that many steps back":            {"abcd", "xxx2u", "bcd", Cursor{0, 0}},
		"u with a count past the first step stops there":       {"abcd", "xx5u", "abcd", Cursor{0, 0}},
		"an insert is one step":                                {"a", "AXY\x1bu\x12", "aXY", Cursor{0, 0}},
		"Ctrl+R with nothing taken back does nothing":          {"abc", "x\x12", "bc", Cursor{0, 0}},
		"a new change leaves nothing for Ctrl+R":               {"abc", "xux\x12", "bc", Cursor{0, 0}},
		"Ctrl+R after it brought back everything does nothing": {"abc", "xu\x12\x12", "bc", Cursor{0, 0}},
	})
}

func TestDotMakesTheLastChangeAgain(t *testing.T) {
	checkVim(t, map[string]vimCase{
		". deletes again":                                             {"a b c d", "dw.", "c d", Cursor{0, 0}},
		"a count replaces the change's count":                         {"a b c d e f", "d2w3.", "f", Cursor{0, 0}},
		". changes again with the text typed":                         {"foo bar baz", "cwX\x1bw.", "X X baz", Cursor{0, 2}},
		". inserts the text again":                                    {"a\nb", "AXY\x1bj.", "aXY\nbXY", Cursor{1, 2}},
		". types Backspace again":                                     {"ab\ncd", "AX\x7fY\x1bj.", "abY\ncdY", Cursor{1, 2}},
		". opens a line again":                                        {"a", "oX\x1b.", "a\nX\nX", Cursor{2, 0}},
		". after a motion still makes the change":                     {"abc", "x$.", "b", Cursor{0, 0}},
		"a yank is no change for .":                                   {"abc", "xyl.", "c", Cursor{0, 0}},
		". puts again":                                                {"a", "yyp.", "a\na\na", Cursor{2, 0}},
		". replaces again":                                            {"abcd", "rxl.", "xxcd", Cursor{0, 1}},
		". finds the same character again":                            {"f(a) g(b)", "dt)w.", ") )", Cursor{0, 2}},
		". is one step for u":                                         {"a b c", "dw.u", "b c", Cursor{0, 0}},
		". with no change before it does nothing":                     {"abc", "l.", "abc", Cursor{0, 1}},
		"a change that changed nothing is no change for .":            {"abc", "xdh.", "c", Cursor{0, 0}},
		"an insert that typed nothing is the change for ., as in vim": {"abc", "xi\x1b.", "bc", Cursor{0, 0}},
	})
}

func TestDotTypesWhatWasPastedInTheInsert(t *testing.T) {
	b, v := NewBuffer("a\nb"), NewVim()
	vimKeys(v, b, "A")
	v.Paste(b, "\tX")
	vimKeys(v, b, "\x1bj.")
	if want := "a\tX\nb\tX"; b.String() != want {
		t.Fatalf("%q, want %q", b.String(), want)
	}
}

func TestDotTypesOnlyWhatWasTypedAfterAMoveInTheInsert(t *testing.T) {
	b, v := NewBuffer("ab\ncd"), NewVim()
	vimKeys(v, b, "AX")
	from := b.Cursor()
	b.Left()
	v.Moved(b, from)
	vimKeys(v, b, "Y\x1bj.")
	if want := "abYX\ncYd"; b.String() != want {
		t.Fatalf("%q, want %q", b.String(), want)
	}
}

func TestSearchingForText(t *testing.T) {
	checkVim(t, map[string]vimCase{
		"/ goes to the text after the cursor":             {"foo bar foo", "/foo\r", "foo bar foo", Cursor{0, 8}},
		"/ goes round to the top":                         {"foo\nbar", "j/foo\r", "foo\nbar", Cursor{0, 0}},
		"/ finds text, not a pattern":                     {"axb a.b", "/.\r", "axb a.b", Cursor{0, 5}},
		"/ finds a wide character":                        {"メモのメモ", "l/メモ\r", "メモのメモ", Cursor{0, 3}},
		"/ with a count finds the nth":                    {"a x x x", "2/x\r", "a x x x", Cursor{0, 4}},
		"Backspace takes back a typed character":          {"ab ac", "/ab\x7fc\r", "ab ac", Cursor{0, 3}},
		"Backspace with nothing typed ends the search":    {"ab", "/\x7fx", "b", Cursor{0, 0}},
		"Esc ends the search where the cursor was":        {"ab ab", "/ab\x1bx", "b ab", Cursor{0, 0}},
		"Ctrl+C ends the search too":                      {"ab ab", "/ab\x03x", "b ab", Cursor{0, 0}},
		"/ with nothing typed finds the last again":       {"a x x", "/x\r/\r", "a x x", Cursor{0, 4}},
		"n finds the next":                                {"x a x a x", "/x\rn", "x a x a x", Cursor{0, 8}},
		"N finds the one before":                          {"x a x a x", "/x\rnN", "x a x a x", Cursor{0, 4}},
		"N goes round to the bottom":                      {"x a x", "/x\rNN", "x a x", Cursor{0, 4}},
		"2n finds the second next":                        {"x x x x", "/x\r2n", "x x x x", Cursor{0, 6}},
		"n with a count past the matches goes round":      {"x a x a x", "/x\r4n", "x a x a x", Cursor{0, 8}},
		"N with a count past the matches goes round":      {"x a x a x", "/x\r4N", "x a x a x", Cursor{0, 0}},
		"n with nothing searched does nothing":            {"ab", "n", "ab", Cursor{0, 0}},
		"dn deletes up to the next match":                 {"a foo b foo", "/foo\r0dn", "foo b foo", Cursor{0, 0}},
		"* finds the word under the cursor whole":         {"foo foobar foo", "*", "foo foobar foo", Cursor{0, 11}},
		"* on blanks takes the word after them":           {"  foo x foo", "*", "  foo x foo", Cursor{0, 8}},
		"* finds the word itself when it is the only one": {"x foo", "w*", "x foo", Cursor{0, 2}},
		"n after * finds the word whole":                  {"ab abc ab", "*n", "ab abc ab", Cursor{0, 0}},
		"* finds a run of one script":                     {"日本語のメモと日本語", "*", "日本語のメモと日本語", Cursor{0, 7}},
		"d* deletes from the cursor to the next match":    {"foo bar foo", "ld*", "ffoo", Cursor{0, 1}},
		"c* changes from the cursor to the next match":    {"foo bar foo", "lc*X\x1b", "fXfoo", Cursor{0, 1}},
	})
}

func TestASearchThatFindsNothingSaysSo(t *testing.T) {
	b, v := NewBuffer("abc"), NewVim()
	vimKeys(v, b, "l/zz\r")
	if v.Message() != "Not found: zz" || b.Cursor() != (Cursor{0, 1}) {
		t.Fatalf("message %q, cursor %+v", v.Message(), b.Cursor())
	}
	vimKeys(v, b, "x")
	if v.Message() != "" {
		t.Fatalf("the next key kept the message %q", v.Message())
	}
}

func TestTheSearchBeingTypedIsShownAfterASlash(t *testing.T) {
	b, v := NewBuffer("abc"), NewVim()
	vimKeys(v, b, "/ab")
	if prompt, ok := v.Prompt(); !ok || prompt != "/ab" {
		t.Fatalf("prompt %q %v", prompt, ok)
	}
	vimKeys(v, b, "\r")
	if _, ok := v.Prompt(); ok {
		t.Fatal("Enter left the prompt open")
	}
}

func TestTextPastedIntoTheSearchGoesOnOneLine(t *testing.T) {
	b, v := NewBuffer("a\nbc"), NewVim()
	vimKeys(v, b, "/")
	v.Paste(b, "b\n\tc\x7f\u0085")
	if prompt, _ := v.Prompt(); prompt != "/bc" || b.String() != "a\nbc" {
		t.Fatalf("prompt %q, text %q", prompt, b.String())
	}
}

func TestVisualModeSelectsTextForAnOperator(t *testing.T) {
	checkVim(t, map[string]vimCase{
		"v and motions select, d deletes":                                   {"abcdef", "lvlld", "aef", Cursor{0, 1}},
		"the selection can go back from where it started":                   {"abcdef", "$vhhd", "abc", Cursor{0, 2}},
		"x deletes the selection":                                           {"abc", "lvhx", "c", Cursor{0, 0}},
		"y yanks the selection and goes to its start":                       {"ab\ncd", "lvjyP", "ab\ncdb\ncd", Cursor{0, 1}},
		"c changes the selection":                                           {"abc def", "vecX\x1b", "X def", Cursor{0, 0}},
		"iw selects the word under the cursor":                              {"foo bar baz", "wviwd", "foo  baz", Cursor{0, 4}},
		"a( selects the brackets and the text in them":                      {"x(a, b) y", "llva(d", "x y", Cursor{0, 1}},
		"an object found nowhere leaves the selection":                      {"abc", "vi(d", "bc", Cursor{0, 0}},
		"i{ selects the lines of a block as di{ takes them":                 {"if {\n  a\n  b\n}", "jvi{d", "if {\n}", Cursor{1, 0}},
		"i{ of a block of empty lines keeps its brackets":                   {"if {\n\n}", "jvi{d", "if {\n}", Cursor{1, 0}},
		"i{ that ends at a line break leaves the brackets":                  {"x {a\n\n}", "lllvi{d", "x {}", Cursor{0, 3}},
		"V selects lines":                                                   {"a\nb\nc", "Vjd", "c", Cursor{0, 0}},
		"c on lines changes them to one":                                    {"ab\ncd\ne", "VjcX\x1b", "X\ne", Cursor{0, 0}},
		"> shifts the selected lines":                                       {"a\nb\nc", "Vj>", "  a\n  b\nc", Cursor{1, 0}},
		"2> shifts them twice":                                              {"a\nb\nc", "Vj2>", "    a\n    b\nc", Cursor{1, 0}},
		"< takes blanks off the selected lines":                             {"  a\n  b", "Vj<", "a\nb", Cursor{1, 0}},
		"V after v selects lines":                                           {"ab\ncd", "lvVd", "cd", Cursor{0, 0}},
		"v again leaves visual mode":                                        {"abc", "vlvx", "ac", Cursor{0, 1}},
		"Esc leaves visual mode":                                            {"abc", "vl\x1bx", "ac", Cursor{0, 1}},
		"Ctrl+C leaves visual mode":                                         {"abc", "vl\x03x", "ac", Cursor{0, 1}},
		"a selection ending on an empty line takes its break":               {"a\n\nb", "vjd", "b", Cursor{0, 0}},
		"> of a selection ending on an empty line leaves the next line":     {"a\n\nb", "vj>", "  a\n\nb", Cursor{1, 0}},
		"< of a selection ending on an empty line leaves the next line":     {"  a\n\n  b", "vj<", "a\n\n  b", Cursor{1, 0}},
		"a count moves further":                                             {"a b c d", "v2wd", " d", Cursor{0, 0}},
		"f moves the end of the selection":                                  {"abc,d", "vf,d", "d", Cursor{0, 0}},
		"/ moves the end of the selection":                                  {"ab cd", "v/c\rd", "d", Cursor{0, 0}},
		". deletes as many characters again":                                {"abcdef", "lvlld.", "a", Cursor{0, 0}},
		". deletes as many lines again":                                     {"a\nb\nc\nd\ne", "Vjd.", "e", Cursor{0, 0}},
		". with fewer lines left takes from the cursor back":                {"ab\ncd\nabcdefgh", "vjdG$.", "d\n", Cursor{1, 0}},
		". takes the line break an empty line's end took":                   {"a\n\nb\nc\n\nd", "vjdj.", "b\nd", Cursor{1, 0}},
		". after the break of an empty line takes one character":            {"\nabc\ndef", "vd.", "bc\ndef", Cursor{0, 0}},
		". takes no break where the selection did not end on an empty line": {"a\n\nb\nc\nX\nd", "vjdj.", "b\n\nd", Cursor{1, 0}},
		". after c on a selection types the text again":                     {"abcdef", "vlcX\x1bl.", "XXef", Cursor{0, 1}},
		"u takes back what the selection did":                               {"abc", "vldu", "abc", Cursor{0, 0}},
		"< that takes off nothing is no change for .":                       {"ab\ncd", "xjV<\x1b.", "b\nd", Cursor{1, 0}},
		"d of nothing on the last empty line is no change for .":            {"ab\n", "xjvdk.", "\n", Cursor{0, 0}},
	})
	if leave := vimKeys(NewVim(), NewBuffer("abc"), "v\x1b"); leave {
		t.Fatal("Esc in visual mode left the memo")
	}
}

func TestCtrlVSelectsARectangleForAnOperator(t *testing.T) {
	checkVim(t, map[string]vimCase{
		"d deletes the rectangle":                                  {"abcd\nefgh\nijkl", "l\x16jld", "ad\neh\nijkl", Cursor{0, 1}},
		"x deletes the rectangle":                                  {"abcd\nefgh", "l\x16jlx", "ad\neh", Cursor{0, 1}},
		"the rectangle can go up and left from where it started":   {"abcd\nefgh", "j$\x16khd", "ab\nef", Cursor{0, 1}},
		"a line shorter than the rectangle loses only what it has": {"abcd\na\nefgh", "ll\x16jjd", "abd\na\nefh", Cursor{0, 2}},
		"a wide character the edge cuts through is taken whole":    {"abcd\naメb\nabcd", "ll\x16jjd", "abd\nab\nabd", Cursor{0, 2}},
		"a wide character at a corner widens the rectangle":        {"abc\nメモ", "l\x16jd", "c\nモ", Cursor{0, 0}},
		"y leaves the text and goes to the top left":               {"abc\ndef", "l\x16jlyx", "ac\ndef", Cursor{0, 1}},
		"u takes the whole rectangle back at once":                 {"abcd\nefgh", "l\x16jldu", "abcd\nefgh", Cursor{0, 1}},
		". deletes a rectangle as large again from the cursor":     {"abcd\nefgh\nijkl\nmnop", "\x16jldjj.", "cd\ngh\nkl\nop", Cursor{2, 0}},
		"> shifts the lines and keeps the rectangle":               {"ab\ncd\nef", "l\x16j>d", " ab\n cd\nef", Cursor{0, 1}},
		"< takes blanks off the lines":                             {"  ab\n  cd", "\x16j<", "ab\ncd", Cursor{1, 0}},
		"c does nothing to a rectangle":                            {"abc\ndef", "\x16jcX\x1b", "abc\ndef", Cursor{1, 0}},
		"Ctrl+V again leaves it":                                   {"abc", "l\x16\x16x", "ac", Cursor{0, 1}},
		"Esc leaves it":                                            {"abc", "l\x16\x1bx", "ac", Cursor{0, 1}},
		"Ctrl+C leaves it":                                         {"abc", "l\x16\x03x", "ac", Cursor{0, 1}},
		"v after Ctrl+V selects characters":                        {"abc\ndef", "l\x16jvd", "af", Cursor{0, 1}},
		"V after Ctrl+V selects lines":                             {"abc\ndef\nghi", "\x16jVd", "ghi", Cursor{0, 0}},
		"Ctrl+V after v selects a rectangle":                       {"abc\ndef", "lvjl\x16d", "a\nd", Cursor{0, 0}},
		"Ctrl+V after V selects a rectangle":                       {"abc\ndef", "Vl\x16jd", "c\nf", Cursor{0, 0}},
		"gv selects the rectangle again":                           {"abcd\nefgh", "l\x16jl\x1bgvd", "ad\neh", Cursor{0, 1}},
	})
}

func TestAShiftStaysInVisualModeOnTheSameSelection(t *testing.T) {
	checkVim(t, map[string]vimCase{
		"> again shifts the same lines":                                  {"a\nb\nc", "Vj>>", "    a\n    b\nc", Cursor{1, 0}},
		"< after > takes the blanks off again":                           {"a\nb\nc", "Vj><", "a\nb\nc", Cursor{1, 0}},
		"a count on the next > shifts that many times":                   {"a\nb", "Vj>2>", "      a\n      b", Cursor{1, 0}},
		"the ends keep their lines and columns":                          {"abcd\nefgh", "lvj>>", "    abcd\n    efgh", Cursor{1, 1}},
		"the ends move onto the last character of a line < made shorter": {"  ab\n  cd", "lllvj<d", "a", Cursor{0, 0}},
		"d after > takes the selected lines":                             {"a\nb\nc", "Vj>d", "c", Cursor{0, 0}},
		"Esc after > goes to normal mode":                                {"a\nb\nc", "Vj>\x1bx", "  a\n b\nc", Cursor{1, 0}},
		"after Esc, . shifts as many lines again":                        {"a\nb\nc\nd", "Vj>\x1bj.", "  a\n  b\n  c\n  d", Cursor{2, 2}},
	})
}

// lit marks with H the clusters of each line the search lights, and with . the rest.
func lit(v *Vim, b *Buffer) []string {
	var out []string
	for line := range b.lines {
		marks := v.Matched(b, line)
		row := make([]byte, len(b.Line(line)))
		for col := range row {
			row[col] = '.'
			if col < len(marks) && marks[col] {
				row[col] = 'H'
			}
		}
		out = append(out, string(row))
	}
	return out
}

func litAnywhere(v *Vim, b *Buffer) bool {
	for _, row := range lit(v, b) {
		if strings.Contains(row, "H") {
			return true
		}
	}
	return false
}

func TestTheSearchLightsEveryMatchOfItInTheText(t *testing.T) {
	cases := map[string]struct {
		text, keys      string
		pastedAfterKeys string
		want            []string
	}{
		"as the search is typed":                      {text: "ab\ncab", keys: "/ab", want: []string{"HH", ".HH"}},
		"after Enter":                                 {text: "ab\ncab", keys: "/ab\r", want: []string{"HH", ".HH"}},
		"a search of nothing lights nothing":          {text: "ab", keys: "/", want: []string{".."}},
		"a pasted search is lit":                      {text: "ab\ncab", keys: "/", pastedAfterKeys: "ab", want: []string{"HH", ".HH"}},
		"n keeps the matches lit":                     {text: "ab\ncab", keys: "/ab\rn", want: []string{"HH", ".HH"}},
		"N keeps the matches lit":                     {text: "ab\ncab", keys: "/ab\rN", want: []string{"HH", ".HH"}},
		"* lights only whole words":                   {text: "ab abc", keys: "*", want: []string{"HH...."}},
		"a wide match is lit on each of its clusters": {text: "メモ帳\nメモ", keys: "/メモ\r", want: []string{"HH.", "HH"}},
		"Esc in the search goes back to the last one": {text: "ab x", keys: "/ab\r/x\x1b", want: []string{"HH.."}},
		"a search that finds nothing lights nothing":  {text: "ab", keys: "/zz\r", want: []string{".."}},
	}
	for name, c := range cases {
		b, v := NewBuffer(c.text), NewVim()
		vimKeys(v, b, c.keys)
		if c.pastedAfterKeys != "" {
			v.Paste(b, c.pastedAfterKeys)
		}
		if got := lit(v, b); !slices.Equal(got, c.want) {
			t.Errorf("%s: %q after %q is lit %q, want %q", name, c.text, c.keys, got, c.want)
		}
	}
}

func TestEveryChangeToTheTextPutsTheSearchMatchesOut(t *testing.T) {
	changing := map[string]func(v *Vim, b *Buffer){
		"a change in normal mode":        func(v *Vim, b *Buffer) { vimKeys(v, b, "x") },
		"typing in insert mode":          func(v *Vim, b *Buffer) { vimKeys(v, b, "iZ") },
		"a change that starts an insert": func(v *Vim, b *Buffer) { vimKeys(v, b, "cwZ") },
		"a paste":                        func(v *Vim, b *Buffer) { v.Paste(b, "Z") },
		"text replaced from outside":     func(v *Vim, b *Buffer) { v.ReplaceFromOutside(b, "zz ab") },
	}
	for name, change := range changing {
		b, v := NewBuffer("ab ab"), NewVim()
		vimKeys(v, b, "/ab\r")
		if got := lit(v, b); got[0] != "HH.HH" {
			t.Fatalf("%s: before the change the text is lit %q", name, got)
		}
		change(v, b)
		if litAnywhere(v, b) {
			t.Errorf("%s: still lit %q", name, lit(v, b))
		}
	}
}

func TestASearchThatAChangeUsesDoesNotLightTheMatches(t *testing.T) {
	for name, tc := range map[string]struct{ keys, want string }{
		"d with n":           {"/ab\rxdn", "ab ab ab"},
		". after d with n":   {"/ab\rxdn.", "ab ab"},
		"c with n, then Esc": {"/ab\rxcnZ\x1b", "ab Zab ab"},
	} {
		b, v := NewBuffer("ab ab ab ab"), NewVim()
		vimKeys(v, b, tc.keys)
		if b.String() != tc.want {
			t.Errorf("%s: the text is %q, want %q", name, b.String(), tc.want)
			continue
		}
		if litAnywhere(v, b) {
			t.Errorf("%s: %q is lit %q", name, b.String(), lit(v, b))
		}
	}
}

func TestComingIntoTheMemoPutsTheSearchMatchesOut(t *testing.T) {
	b, v := NewBuffer("ab ab"), NewVim()
	vimKeys(v, b, "/ab\r")
	v.Reset(b)
	if litAnywhere(v, b) {
		t.Fatalf("still lit %q", lit(v, b))
	}
}

func TestNLightsTheMatchesAgainAfterAChangePutThemOut(t *testing.T) {
	b, v := NewBuffer("ab ab"), NewVim()
	vimKeys(v, b, "/ab\rx")
	if got := lit(v, b); strings.Contains(got[0], "H") {
		t.Fatalf("the change left the text lit %q", got)
	}
	vimKeys(v, b, "n")
	if got := lit(v, b); got[0] != "HH.." {
		t.Fatalf("after n the text is lit %q, want the match that is left", got)
	}
}

func TestTakingAChangeBackAndMakingItAgainPutTheSearchMatchesOut(t *testing.T) {
	b, v := NewBuffer("ab ab"), NewVim()
	vimKeys(v, b, "/ab\rx")
	for _, keys := range []string{"u", string(CtrlR)} {
		vimKeys(v, b, "n")
		if !litAnywhere(v, b) {
			t.Fatalf("n before %q did not light the matches", keys)
		}
		vimKeys(v, b, keys)
		if litAnywhere(v, b) {
			t.Errorf("%q changed the text and left it lit %q", keys, lit(v, b))
		}
	}
}

func TestGivingUpASearchDoesNotLightTheMatchesAChangePutOut(t *testing.T) {
	for name, keys := range map[string]string{
		"Esc":                          "/\x1b",
		"Ctrl+C":                       "/\x03",
		"Backspace on an empty search": "/\x7f",
	} {
		b, v := NewBuffer("ab ab"), NewVim()
		vimKeys(v, b, "/ab\rx")
		vimKeys(v, b, keys)
		if litAnywhere(v, b) {
			t.Errorf("%s: lit %q, want the matches the change put out to stay out", name, lit(v, b))
		}
	}
}

func TestGvSelectsTheEndsOfTheLastVisualModeAgain(t *testing.T) {
	checkVim(t, map[string]vimCase{
		"gv selects the same characters":          {"abcdef", "lvll\x1bgvd", "aef", Cursor{0, 1}},
		"gv selects the same lines as lines":      {"a\nb\nc", "Vj\x1bgvd", "c", Cursor{0, 0}},
		"gv selects from the end it ended on":     {"abcdef", "$vhh\x1bgvhd", "ab", Cursor{0, 1}},
		"gv with no selection yet does nothing":   {"abc", "gvx", "bc", Cursor{0, 0}},
		"g waits for the key after it, as for gg": {"ab", "gxx", "b", Cursor{0, 0}},
	})
}

func TestGvAfterEveryWayOutOfVisualModeSelectsTheSameCharacters(t *testing.T) {
	leaving := map[string]func(v *Vim, b *Buffer){
		"Esc":                   func(v *Vim, b *Buffer) { v.Escape(b) },
		"Ctrl+C":                func(v *Vim, b *Buffer) { vimKeys(v, b, "\x03") },
		"v typed again":         func(v *Vim, b *Buffer) { vimKeys(v, b, "v") },
		"an operator":           func(v *Vim, b *Buffer) { vimKeys(v, b, "y") },
		"a click":               func(v *Vim, b *Buffer) { v.Clicked(b) },
		"a change from outside": func(v *Vim, b *Buffer) { v.ReplaceFromOutside(b, b.String()) },
		"coming into the memo":  func(v *Vim, b *Buffer) { v.Reset(b) },
	}
	for name, leave := range leaving {
		b, v := NewBuffer("abcdef"), NewVim()
		vimKeys(v, b, "lvll")
		leave(v, b)
		vimKeys(v, b, "gvd")
		if b.String() != "aef" {
			t.Errorf("%s: gv then d left %q, want the same three characters gone", name, b.String())
		}
	}
}

func TestGvBringsTheEndsOfTheLastSelectionInsideTextReplacedFromOutside(t *testing.T) {
	b, v := NewBuffer("abcd\nefgh\nij"), NewVim()
	vimKeys(v, b, "jvl\x1b")
	v.ReplaceFromOutside(b, "x")
	vimKeys(v, b, "gvd")
	if b.String() != "" {
		t.Fatalf("gv then d left %q, want the only character left gone", b.String())
	}
}

func TestTheSelectionHasTheTextBetweenItsEnds(t *testing.T) {
	b, v := NewBuffer("abc\ndef"), NewVim()
	vimKeys(v, b, "lvj")
	sel, ok := v.Selected(b)
	if !ok || sel.Has(0, 0) || !sel.Has(0, 1) || !sel.Has(0, 3) || !sel.Has(1, 1) || sel.Has(1, 2) {
		t.Fatalf("charwise selection %+v", sel)
	}
	vimKeys(v, b, "V")
	if sel, _ := v.Selected(b); !sel.Has(0, 0) || !sel.Has(1, 2) {
		t.Fatalf("linewise selection %+v", sel)
	}
	vimKeys(v, b, "\x1b")
	if _, ok := v.Selected(b); ok {
		t.Fatal("a selection in normal mode")
	}
}

func TestEscLeavesTheMemoOnlyFromNormalModeWithNoCommandHalfTyped(t *testing.T) {
	cases := map[string]struct {
		keys  string
		leave bool
	}{
		"Esc in normal mode":    {"\x1b", true},
		"Esc in insert mode":    {"i\x1b", false},
		"Esc twice from insert": {"i\x1b\x1b", true},
		"Esc after the d of dd": {"d\x1b", false},
	}
	for name, c := range cases {
		if got := vimKeys(NewVim(), NewBuffer("abc"), c.keys); got != c.leave {
			t.Errorf("%s: leave %v, want %v", name, got, c.leave)
		}
	}
}

func TestCtrlCGoesToNormalModeAsEscDoes(t *testing.T) {
	checkVim(t, map[string]vimCase{
		"Ctrl+C ends the insert":                         {"abc", "iXY\x03x", "Xabc", Cursor{0, 1}},
		"the insert it ends is one step":                 {"abc", "AXY\x03u", "abc", Cursor{0, 0}},
		"Ctrl+C ends a command half typed":               {"a\nb", "d\x03dd", "b", Cursor{0, 0}},
		"Ctrl+C in normal mode does nothing":             {"abc", "\x03x", "bc", Cursor{0, 0}},
		"Ctrl+C ends an insert with a count as Esc does": {"", "3ia\x03", "aaa", Cursor{0, 2}},
	})
}

func TestAChangeFromOutsideDuringAnInsertWithACountIsNotTypedIntoIt(t *testing.T) {
	b, v := NewBuffer("abc"), NewVim()
	vimKeys(v, b, "3ifoo")
	v.ReplaceFromOutside(b, "other text")
	vimKeys(v, b, string(esc))
	if b.String() != "other text" {
		t.Fatalf("the insert was typed again into the text from outside: %q", b.String())
	}
}

func TestAfterAChangeFromOutsideDotTypesOnlyWhatTheInsertTookAfterIt(t *testing.T) {
	b, v := NewBuffer("abc"), NewVim()
	vimKeys(v, b, "3ifoo")
	v.ReplaceFromOutside(b, "x")
	vimKeys(v, b, "bar"+string(esc)+"$.")
	if b.String() != "xbabarr" {
		t.Fatalf(". typed what came before the change from outside: %q", b.String())
	}
}

func TestResetEndsTheInsertAsEscDoes(t *testing.T) {
	b, v := NewBuffer("a"), NewVim()
	vimKeys(v, b, "AX")
	v.Reset(b)
	if v.Mode() != Normal || b.Cursor() != (Cursor{0, 1}) {
		t.Fatalf("mode %v cursor %+v", v.Mode(), b.Cursor())
	}
	vimKeys(v, b, "u")
	if b.String() != "a" {
		t.Fatalf("the insert was not a step: %q", b.String())
	}
}

func TestPasteInNormalModeIsAStep(t *testing.T) {
	b, v := NewBuffer("ab"), NewVim()
	v.Paste(b, "XY")
	if b.String() != "XYab" {
		t.Fatalf("pasted %q", b.String())
	}
	vimKeys(v, b, "u")
	if b.String() != "ab" {
		t.Fatalf("after u %q", b.String())
	}
}

// Taking back a step from before an outside change would throw that change away.
func TestTextReplacedFromOutsideCannotBeTakenBack(t *testing.T) {
	b, v := NewBuffer("ab"), NewVim()
	vimKeys(v, b, "x")
	v.ReplaceFromOutside(b, "b\nfrom outside")
	vimKeys(v, b, "u")
	if b.String() != "b\nfrom outside" {
		t.Fatalf("after u %q", b.String())
	}
}

func TestTextReplacedFromOutsideCannotBeRedoneOver(t *testing.T) {
	b, v := NewBuffer("ab"), NewVim()
	vimKeys(v, b, "xu")
	v.ReplaceFromOutside(b, "from outside")
	vimKeys(v, b, "\x12")
	if b.String() != "from outside" {
		t.Fatalf("after Ctrl+R %q", b.String())
	}
}

func TestAnInsertGoingOnWhenTextIsReplacedFromOutsideTakesBackOnlyWhatIsTypedAfter(t *testing.T) {
	b, v := NewBuffer("a"), NewVim()
	vimKeys(v, b, "AX")
	v.ReplaceFromOutside(b, "aX\nfrom outside")
	vimKeys(v, b, "Y\x1bu")
	if b.String() != "aX\nfrom outside" {
		t.Fatalf("after u %q", b.String())
	}
}

func TestMovingDownGoesByScreenRowsOnItsOwnAndByLinesForAnOperator(t *testing.T) {
	const width = 4
	keys := func(text, keys string) *Buffer {
		b, v := NewBuffer(text), NewVim()
		for _, r := range keys {
			v.Key(b, r, width)
		}
		return b
	}
	if b := keys("abcdefgh\nij", "j"); b.Cursor() != (Cursor{0, 4}) {
		t.Errorf("j went to %+v, want the second row of the wrapped line", b.Cursor())
	}
	if b := keys("abcdefgh\nij\nkl", "dj"); b.String() != "kl" {
		t.Errorf("dj left %q, want the wrapped line and the next one gone", b.String())
	}
}

func TestARectangleGoesUpAndDownByLinesOverAWrappedLine(t *testing.T) {
	const width = 10
	const wrapped = "abcdefghijklmno\nxyz\nabcdefghijklmno"
	cases := map[string]struct {
		keys, want string
		cur        Cursor
	}{
		"j goes to the same column of the next line":  {"l\x16jd", "acdefghijklmno\nxz\nabcdefghijklmno", Cursor{0, 1}},
		"k goes to the same column of the line above": {"Gl\x16kkd", "acdefghijklmno\nxz\nacdefghijklmno", Cursor{0, 1}},
		"j aims for a column past the screen width":   {"12l\x16jjd", "abcdefghijklno\nxyz\nabcdefghijklno", Cursor{0, 12}},
	}
	for name, c := range cases {
		b, v := NewBuffer(wrapped), NewVim()
		for _, r := range c.keys {
			v.Key(b, r, width)
		}
		if b.String() != c.want || b.Cursor() != c.cur {
			t.Errorf("%s: after %q = %q %+v, want %q %+v", name, c.keys, b.String(), b.Cursor(), c.want, c.cur)
		}
	}
}

func TestARectangleOverAWrappedLineSelectsTheSameColumnsOfEachLine(t *testing.T) {
	const width = 10
	b, v := NewBuffer("abcdefghijklmno\nxyz"), NewVim()
	for _, r := range "l\x16j" {
		v.Key(b, r, width)
	}
	sel, _ := v.Selected(b)
	if !sel.Has(0, 1) || sel.Has(0, 2) || sel.Has(0, 11) || !sel.Has(1, 1) || sel.Has(1, 2) {
		t.Fatalf("selection %+v, want b and y only", sel)
	}
}

func TestMovesByScreenRowsAndByLinesInARectangleEachCountTheColumnTheyAimForTheirOwnWay(t *testing.T) {
	const width = 10
	const wrapped = "abcdefghijklmno\nabcdefghijklmno\nabcdefghijklmno"
	keys := func(keys string) func(v *Vim, b *Buffer) {
		return func(v *Vim, b *Buffer) {
			for _, r := range keys {
				v.Key(b, r, width)
			}
		}
	}
	escape := func(v *Vim, b *Buffer) { v.Escape(b) }
	down := func(_ *Vim, b *Buffer) { b.Down(width) }
	cases := map[string]struct {
		steps []func(v *Vim, b *Buffer)
		cur   Cursor
	}{
		"kk after a rectangle left with Esc":    {[]func(*Vim, *Buffer){keys("12l\x16j"), escape, keys("kk")}, Cursor{0, 12}},
		"kk after a rectangle left with Ctrl+C": {[]func(*Vim, *Buffer){keys("12l\x16j\x03kk")}, Cursor{0, 12}},
		"the down arrow in a rectangle after j": {[]func(*Vim, *Buffer){keys("12l\x16j"), down}, Cursor{2, 2}},
		"j in a rectangle after the down arrow": {[]func(*Vim, *Buffer){keys("12l\x16"), down, down, keys("j")}, Cursor{2, 12}},
	}
	for name, c := range cases {
		b, v := NewBuffer(wrapped), NewVim()
		for _, step := range c.steps {
			step(v, b)
		}
		if b.Cursor() != c.cur {
			t.Errorf("%s: cursor %+v, want %+v", name, b.Cursor(), c.cur)
		}
	}
}

func TestTheColumnMovesDownAimForLastsOnlyWhileTheyFollowEachOther(t *testing.T) {
	const digits = "0123456789\n0123456789\n0123456789"
	checkVim(t, map[string]vimCase{
		"j after j keeps aiming for the column": {"0123456789\nab\n0123456789", "8ljj", "0123456789\nab\n0123456789", Cursor{2, 8}},
		"a yank that moves the cursor ends it":  {digits, "8ljybj", digits, Cursor{2, 0}},
		"a text object selected ends it":        {"0123456789\nab cd\n0123456789", "8ljviw\x1bj", "0123456789\nab cd\n0123456789", Cursor{2, 4}},
	})
}

func TestTheLineTypedAfterAColonIsGivenToTheCallerOnlyByEnterAndIsNotSearchedFor(t *testing.T) {
	b, v := NewBuffer("ab q\n"), NewVim()
	vimKeys(v, b, ":q")
	if got := v.Matched(b, 0); slices.Contains(got, true) {
		t.Errorf("the command line lit %v as a search", got)
	}
	vimKeys(v, b, "!")
	if got, ok := v.Prompt(); !ok || got != ":q!" {
		t.Fatalf("prompt %q %v, want :q!", got, ok)
	}
	vimKeys(v, b, "\r")
	if got := v.TakeCommandLine(); got != "q!" {
		t.Fatalf("command line %q, want q!", got)
	}
	if got := v.TakeCommandLine(); got != "" {
		t.Errorf("command line %q taken twice", got)
	}
	if _, ok := v.Prompt(); ok || b.String() != "ab q\n" {
		t.Errorf("prompt still shown %v, text %q", ok, b.String())
	}
	vimKeys(v, b, ":q"+string(esc))
	if got := v.TakeCommandLine(); got != "" {
		t.Errorf("command line %q after Esc gave it up", got)
	}
}
