package editor

import "testing"

const esc = '\x1b'

// vimKeys types keys the way the memo screen passes them: Esc to Escape, other keys to Normal in normal
// mode and into the text in insert mode. It reports whether the last Esc would leave the memo.
func vimKeys(v *Vim, b *Buffer, keys string) (leave bool) {
	for _, r := range keys {
		switch {
		case r == esc:
			leave = v.Escape(b)
		case v.Mode() == Insert:
			b.Insert(string(r))
		default:
			v.Normal(b, r, 80)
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
		"x deletes the character":            {"abc", "lx", "ac", Cursor{0, 1}},
		"x on the last character steps back": {"abc", "$x", "ab", Cursor{0, 1}},
		"x on an empty line does nothing":    {"", "x", "", Cursor{0, 0}},
		"dd deletes the line":                {"a\nb\nc", "jdd", "a\nc", Cursor{1, 0}},
		"dd on the last line goes up":        {"a\nb\nc", "Gdd", "a\nb", Cursor{1, 0}},
		"dd on the only line empties it":     {"abc", "dd", "", Cursor{0, 0}},
		"D deletes to the line end":          {"abc def", "wD", "abc ", Cursor{0, 3}},
		"dw deletes the word and its blanks": {"foo bar", "dw", "bar", Cursor{0, 0}},
		"dw on the last word keeps the line": {"foo bar\nbaz", "wdw", "foo \nbaz", Cursor{0, 3}},
		"cw changes only the word":           {"foo bar", "cwX\x1b", "X bar", Cursor{0, 0}},
		"cc changes the whole line":          {"  foo\nbar", "ccX\x1b", "X\nbar", Cursor{0, 0}},
		"C changes to the line end":          {"foo bar", "wCX\x1b", "foo X", Cursor{0, 4}},
		"a d and an Esc delete nothing":      {"abc", "d\x1bx", "bc", Cursor{0, 0}},
	})
}

func TestYankAndPutUseOneRegister(t *testing.T) {
	checkVim(t, map[string]vimCase{
		"yy p puts the line below":           {"a\nb", "yyp", "a\na\nb", Cursor{1, 0}},
		"yy P puts the line above":           {"a\nb", "jyykP", "b\na\nb", Cursor{0, 0}},
		"dd p moves the line down":           {"a\nb\nc", "ddp", "b\na\nc", Cursor{1, 0}},
		"x p swaps two characters":           {"abc", "xp", "bac", Cursor{0, 1}},
		"x P puts the character back":        {"abc", "lxP", "abc", Cursor{0, 1}},
		"p with nothing yanked does nothing": {"abc", "p", "abc", Cursor{0, 0}},
	})
}

func TestKeysThatEnterInsertModeAndEscThatLeavesIt(t *testing.T) {
	checkVim(t, map[string]vimCase{
		"i inserts before the cursor":            {"abc", "liX\x1b", "aXbc", Cursor{0, 1}},
		"a inserts after the cursor":             {"abc", "laX\x1b", "abXc", Cursor{0, 2}},
		"I inserts before the first non-blank":   {"  abc", "$IX\x1b", "  Xabc", Cursor{0, 2}},
		"A inserts at the line end":              {"abc", "AX\x1b", "abcX", Cursor{0, 3}},
		"o opens a line below":                   {"a\nb", "oX\x1b", "a\nX\nb", Cursor{1, 0}},
		"O opens a line above":                   {"a\nb", "jOX\x1b", "a\nX\nb", Cursor{1, 0}},
		"typed vim keys are text in insert mode": {"", "ihjkl\x1b", "hjkl", Cursor{0, 3}},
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
	b.SetText("b\nfrom outside")
	v.Forget(b)
	vimKeys(v, b, "u")
	if b.String() != "b\nfrom outside" {
		t.Fatalf("after u %q", b.String())
	}
}

func TestAnInsertGoingOnWhenTextIsReplacedFromOutsideTakesBackOnlyWhatIsTypedAfter(t *testing.T) {
	b, v := NewBuffer("a"), NewVim()
	vimKeys(v, b, "AX")
	b.SetText("aX\nfrom outside")
	v.Forget(b)
	vimKeys(v, b, "Y\x1bu")
	if b.String() != "aX\nfrom outside" {
		t.Fatalf("after u %q", b.String())
	}
}
