package ui

import (
	"fmt"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"

	"herdr-memo/internal/editor"
)

func click(s *Screen, x, y int) {
	s.handle(tcell.NewEventMouse(x, y, tcell.Button1, tcell.ModNone))
	s.handle(tcell.NewEventMouse(x, y, tcell.ButtonNone, tcell.ModNone))
}

func wheel(s *Screen, button tcell.ButtonMask) {
	s.handle(tcell.NewEventMouse(0, 0, button, tcell.ModNone))
}

func TestAClickMovesTheCursorToTheCharacterUnderIt(t *testing.T) {
	cases := map[string]struct {
		x, y int
		want editor.Cursor
	}{
		"a narrow character":                 {1, 0, editor.Cursor{Line: 0, Col: 1}},
		"the left half of a wide character":  {2, 1, editor.Cursor{Line: 1, Col: 1}},
		"the right half of a wide character": {3, 1, editor.Cursor{Line: 1, Col: 1}},
		"a wrapped row":                      {2, 4, editor.Cursor{Line: 2, Col: 7}},
		"past the end of a wrapped row":      {9, 3, editor.Cursor{Line: 2, Col: 4}},
		"past the end of a line":             {9, 0, editor.Cursor{Line: 0, Col: 3}},
		"below the text":                     {1, 8, editor.Cursor{Line: 2, Col: 11}},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			store, k := savedMemo(t, "abc\nメモ帳\nabcdefghijkl")
			s, sim := openScreen(t, store, k, 5, 10)
			s.draw()
			click(s, c.x, c.y)
			if got := s.buf.Cursor(); got != c.want {
				t.Fatalf("cursor %+v, want %+v; rows %q %q %q %q", got, c.want, row(sim, 0), row(sim, 1), row(sim, 2), row(sim, 3))
			}
		})
	}
}

func numberedLines(n int) string {
	var lines []string
	for i := 1; i <= n; i++ {
		lines = append(lines, fmt.Sprint(i))
	}
	return strings.Join(lines, "\n")
}

func TestAClickGoesToTheLineDrawnThereWhenTheTextIsScrolled(t *testing.T) {
	store, k := savedMemo(t, numberedLines(30))
	s, sim := openScreen(t, store, k, 40, 10)
	press(s, tcell.KeyPgDn, tcell.KeyPgDn)
	s.draw()
	top := row(sim, 0)
	click(s, 0, 0)
	if got := s.buf.Cursor().Line + 1; fmt.Sprint(got) != top {
		t.Fatalf("clicked on line %q, cursor on line %d", top, got)
	}
}

func TestWithVimKeysAClickPastTheEndOfALineStaysOnItsLastCharacter(t *testing.T) {
	store, k := savedMemo(t, "abc\nd")
	s, _ := openVimScreen(t, store, k, 40, 10)
	s.draw()
	click(s, 20, 0)
	typeInto(s, "x")
	settle(s)
	if got := onDisk(t, store, k); got != "ab\nd" {
		t.Fatalf("memo = %q", got)
	}
}

func TestWithVimKeysAClickEndsVisualModeAndKeepsInsertMode(t *testing.T) {
	store, k := savedMemo(t, "abc\ndef")
	s, _ := openVimScreen(t, store, k, 40, 10)
	s.draw()
	typeInto(s, "vl")
	click(s, 1, 1)
	if s.Vim.Mode() != editor.Normal {
		t.Fatalf("mode after a click in visual mode: %v", s.Vim.Mode())
	}
	typeInto(s, "i")
	click(s, 0, 0)
	typeInto(s, "X")
	settle(s)
	if got := onDisk(t, store, k); got != "Xabc\ndef" {
		t.Fatalf("memo = %q", got)
	}
}

func TestWithVimKeysAClickOnTheBottomRowDoesNotMoveTheCursor(t *testing.T) {
	store, k := savedMemo(t, numberedLines(30))
	s, _ := openVimScreen(t, store, k, 40, 10)
	s.draw()
	click(s, 0, 9)
	if got := s.buf.Cursor(); got != (editor.Cursor{}) {
		t.Fatalf("cursor %+v", got)
	}
}

func TestTheWheelScrollsTheTextAndKeepsTheCursorOnTheScreen(t *testing.T) {
	store, k := savedMemo(t, numberedLines(30))
	s, sim := openScreen(t, store, k, 40, 10)
	s.draw()
	wheel(s, tcell.WheelDown)
	s.draw()
	if top, line := row(sim, 0), s.buf.Cursor().Line; top != "4" || line != 3 {
		t.Fatalf("after the wheel down the top row is %q and the cursor on line %d, want 4 and 3", top, line)
	}
	wheel(s, tcell.WheelUp)
	s.draw()
	if top, line := row(sim, 0), s.buf.Cursor().Line; top != "1" || line != 3 {
		t.Fatalf("after the wheel up the top row is %q and the cursor on line %d, want 1 and 3", top, line)
	}
	for range 20 {
		wheel(s, tcell.WheelDown)
	}
	s.draw()
	if top := row(sim, 0); top != "21" {
		t.Fatalf("the wheel scrolled past the end: top row %q", top)
	}
}

func TestTheWheelScrollsInThePopupWithVimKeysToo(t *testing.T) {
	store, k := savedMemo(t, numberedLines(30))
	s, sim := openVimScreen(t, store, k, 40, 10)
	s.draw()
	wheel(s, tcell.WheelDown)
	s.draw()
	if top := row(sim, 0); top != "4" {
		t.Fatalf("top row %q", top)
	}
}

func TestTheWheelOnAScreenWithNoRowsForTheTextDoesNothing(t *testing.T) {
	store, k := savedMemo(t, numberedLines(30))
	s, _ := openScreen(t, store, k, 40, 0)
	wheel(s, tcell.WheelDown)
	if got := s.buf.Cursor(); got != (editor.Cursor{}) {
		t.Fatalf("cursor %+v", got)
	}
}
