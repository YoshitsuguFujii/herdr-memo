package editor

import "testing"

func typeText(b *Buffer, s string) {
	for _, r := range s {
		b.Insert(string(r))
	}
}

func TestTypingFullWidthCharactersOneByOneKeepsTheText(t *testing.T) {
	b := NewBuffer("")
	typeText(b, "日本語を続けて入力する")
	b.Left()
	b.Left()
	typeText(b, "と")
	if got := b.String(); got != "日本語を続けて入力とする" {
		t.Fatalf("got %q", got)
	}
	if c := b.Cursor(); c.Col != 10 {
		t.Fatalf("cursor %+v", c)
	}
}

func TestEnterSplitsTheLineAndBackspaceJoinsItAgain(t *testing.T) {
	b := NewBuffer("前半後半")
	b.Right()
	b.Right()
	b.Insert("\n")
	if b.String() != "前半\n後半" || b.Cursor() != (Cursor{Line: 1, Col: 0}) {
		t.Fatalf("after enter: %q %+v", b.String(), b.Cursor())
	}
	b.Backspace()
	if b.String() != "前半後半" || b.Cursor() != (Cursor{Line: 0, Col: 2}) {
		t.Fatalf("after backspace: %q %+v", b.String(), b.Cursor())
	}
}

func TestPastedLinesLandAtTheCursor(t *testing.T) {
	b := NewBuffer("ac")
	b.Right()
	b.Insert("1\r\n2\n3")
	if b.String() != "a1\n2\n3c" || b.Cursor() != (Cursor{Line: 2, Col: 1}) {
		t.Fatalf("got %q %+v", b.String(), b.Cursor())
	}
}

func TestBackspaceRemovesAWholeCharacterIncludingCombiningMarks(t *testing.T) {
	b := NewBuffer("")
	typeText(b, "が") // か + combining voiced mark = が
	if len(b.Line(0)) != 1 {
		t.Fatalf("clusters %+v", b.Line(0))
	}
	b.Backspace()
	if b.String() != "" {
		t.Fatalf("got %q", b.String())
	}
}

func TestDeleteAtLineEndJoinsTheNextLine(t *testing.T) {
	b := NewBuffer("a\nb")
	b.LineEnd()
	b.Delete()
	if b.String() != "ab" {
		t.Fatalf("got %q", b.String())
	}
}

func TestCursorStaysOnTheScreenRowItIsShownOn(t *testing.T) {
	// Width 6: "あいう" fills the first row exactly, "えお" goes to the second.
	b := NewBuffer("あいうえお")
	for i := 0; i < 3; i++ {
		b.Right()
	}
	if row, x := b.Screen(6); row != 1 || x != 0 {
		t.Fatalf("after the third character: row %d x %d", row, x)
	}
	b.LineEnd()
	if row, x := b.Screen(6); row != 1 || x != 4 {
		t.Fatalf("at line end: row %d x %d", row, x)
	}
}

func TestUpAndDownMoveByScreenRowsAndKeepTheColumn(t *testing.T) {
	b := NewBuffer("abcdefgh\nxy\nabcdefgh")
	b.LineEnd() // line 0, x 8 on a width-5 screen: row 1, x 3
	b.Up(5)
	if row, x := b.Screen(5); row != 0 || x != 3 {
		t.Fatalf("up within a wrapped line: row %d x %d", row, x)
	}
	b.Down(5)
	b.Down(5)
	if b.Cursor() != (Cursor{Line: 1, Col: 2}) {
		t.Fatalf("down to a short line: %+v", b.Cursor())
	}
	b.Down(5)
	if row, x := b.Screen(5); row != 3 || x != 3 {
		t.Fatalf("down keeps the first column: row %d x %d", row, x)
	}
}

func TestReplacingTheTextKeepsTheCursorInside(t *testing.T) {
	b := NewBuffer("long line\nsecond")
	b.Down(80)
	b.LineEnd()
	b.SetText("x")
	if b.Cursor() != (Cursor{Line: 0, Col: 1}) {
		t.Fatalf("cursor %+v", b.Cursor())
	}
	b.Insert("y")
	if b.String() != "xy" {
		t.Fatalf("got %q", b.String())
	}
}

// The terminal cursor must stay inside the screen, or the input method's window has nowhere to appear.
func TestTheCursorAfterARowThatFillsTheWidthMovesToTheNextRow(t *testing.T) {
	b := NewBuffer("あいう\nx")
	if rows := len(b.Rows(6)); rows != 2 {
		t.Fatalf("before the cursor gets there: %d rows", rows)
	}
	b.LineEnd()
	if row, x := b.Screen(6); row != 1 || x != 0 {
		t.Fatalf("at the end of a full row: row %d x %d", row, x)
	}
	if rows := b.Rows(6); len(rows) != 3 || rows[2].Line != 1 {
		t.Fatalf("the next line moves down a row: %+v", rows)
	}
	b.Insert("え")
	if row, x := b.Screen(6); row != 1 || x != 2 {
		t.Fatalf("typing continues on that row: row %d x %d", row, x)
	}
}
