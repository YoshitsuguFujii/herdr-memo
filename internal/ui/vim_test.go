package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/gdamore/tcell/v2"

	"herdr-memo/internal/editor"
	"herdr-memo/internal/herdr"
	"herdr-memo/internal/memo"
)

// shapeScreen keeps the cursor shape, which the simulation screen drops.
type shapeScreen struct {
	tcell.SimulationScreen
	shape tcell.CursorStyle
}

func (s *shapeScreen) SetCursorStyle(cs tcell.CursorStyle, _ ...tcell.Color) { s.shape = cs }

func openVimScreen(t *testing.T, store memo.Store, k memo.Key, width, height int) (*Screen, *shapeScreen) {
	t.Helper()
	s := &Screen{Placement: Popup, Key: k, Store: store, Vim: editor.NewVim()}
	if err := s.load(); err != nil {
		t.Fatal(err)
	}
	sim := &shapeScreen{SimulationScreen: tcell.NewSimulationScreen("UTF-8")}
	if err := s.attach(sim); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(sim.Fini)
	sim.SetSize(width, height)
	return s, sim
}

func TestWithVimKeysThePopupOpensInNormalModeAndEscClosesItOnlyFromNormalMode(t *testing.T) {
	store, k := savedMemo(t, "memo")
	s, _ := openVimScreen(t, store, k, 40, 10)
	typeInto(s, "x")
	settle(s)
	if got := onDisk(t, store, k); got != "emo" {
		t.Fatalf("x in normal mode left %q", got)
	}
	typeInto(s, "ityped")
	press(s, tcell.KeyEscape)
	if s.quitting {
		t.Fatal("Esc in insert mode closed the popup")
	}
	settle(s)
	if got := onDisk(t, store, k); got != "typedemo" {
		t.Fatalf("memo = %q", got)
	}
	press(s, tcell.KeyEscape)
	if !s.quitting {
		t.Fatal("Esc in normal mode did not close the popup")
	}
}

func TestWithVimKeysEscInTheMemoPaneTriesToLeaveItOnlyFromNormalMode(t *testing.T) {
	store, k := savedMemo(t, "memo")
	s, sim := openVimScreen(t, store, k, 40, 10)
	s.Placement, s.PaneID = Docked, "w1:p2"
	s.Client = herdr.Client{SocketPath: "/absent-herdr.sock"}
	typeInto(s, "i")
	press(s, tcell.KeyEscape)
	if got := lastRow(s, sim); got != "" {
		t.Fatalf("Esc in insert mode tried to leave: %q", got)
	}
	press(s, tcell.KeyEscape)
	if got := lastRow(s, sim); !strings.HasPrefix(got, syscall.ENOENT.Error()) {
		t.Fatalf("Esc in normal mode did not try to leave: %q", got)
	}
}

func TestWithVimKeysCtrlCGoesToNormalModeAndNeverClosesThePopup(t *testing.T) {
	store, k := savedMemo(t, "memo")
	s, _ := openVimScreen(t, store, k, 40, 10)
	typeInto(s, "iAB")
	press(s, tcell.KeyCtrlC)
	typeInto(s, "x")
	press(s, tcell.KeyCtrlC)
	if s.quitting {
		t.Fatal("Ctrl+C closed the popup")
	}
	settle(s)
	if got := onDisk(t, store, k); got != "Amemo" {
		t.Fatalf("memo = %q, want the x to delete the B the cursor went back to", got)
	}
}

func TestWithVimKeysAPopupThatCannotSaveStaysOpenUntilClosedAgain(t *testing.T) {
	store, k := savedMemo(t, "a\n")
	s, sim := openVimScreen(t, store, k, 80, 10)
	unsavable(t, store, k)
	typeInto(s, "ityped")
	press(s, tcell.KeyEscape, tcell.KeyEscape)
	if s.quitting {
		t.Fatal("the popup closed with the memo unsaved")
	}
	if bottom := lastRow(s, sim); !strings.Contains(bottom, "again") {
		t.Fatalf("bottom row = %q", bottom)
	}
	press(s, tcell.KeyEscape)
	if !s.quitting {
		t.Fatal("closing again did not close the popup")
	}
}

func TestComingIntoTheMemoStartsNormalMode(t *testing.T) {
	store, k := savedMemo(t, "memo")
	s, _ := openVimScreen(t, store, k, 40, 10)
	typeInto(s, "Atyped")
	s.handle(tcell.NewEventFocus(false))
	s.handle(tcell.NewEventFocus(true))
	typeInto(s, "x")
	settle(s)
	if got := onDisk(t, store, k); got != "memotype" {
		t.Fatalf("memo = %q, want the x to delete the last typed character", got)
	}
}

func TestWhatAnInsertWithACountTypesAgainIsSavedHoweverTheInsertEnds(t *testing.T) {
	cases := map[string]func(s *Screen){
		"Esc":    func(s *Screen) { press(s, tcell.KeyEscape) },
		"Ctrl+C": func(s *Screen) { press(s, tcell.KeyCtrlC) },
		"coming into the memo": func(s *Screen) {
			s.handle(tcell.NewEventFocus(false))
			s.handle(tcell.NewEventFocus(true))
		},
	}
	for name, end := range cases {
		t.Run(name, func(t *testing.T) {
			store, k := savedMemo(t, "memo")
			s, _ := openVimScreen(t, store, k, 40, 10)
			typeInto(s, "3ifoo")
			end(s)
			settle(s)
			if got := onDisk(t, store, k); got != "foofoofoomemo" {
				t.Fatalf("memo = %q", got)
			}
		})
	}
}

func TestTheBottomRowShowsInsertModeBeforeTheWarningAndIsEmptyInNormalMode(t *testing.T) {
	store, k := savedMemo(t, "1\n2\n3\n4\n5")
	s, sim := openVimScreen(t, store, k, 60, 5)
	if got := lastRow(s, sim); got != "" {
		t.Fatalf("normal mode bottom row = %q, want it empty and not the memo's last line", got)
	}
	typeInto(s, "i")
	if got := lastRow(s, sim); got != "-- INSERT --" {
		t.Fatalf("insert mode bottom row = %q", got)
	}
	unsavable(t, store, k)
	typeInto(s, "x")
	settle(s)
	if got := lastRow(s, sim); !strings.HasPrefix(got, "-- INSERT -- Not saved") {
		t.Fatalf("bottom row with a warning = %q", got)
	}
}

func TestTheBottomRowShowsVisualMode(t *testing.T) {
	store, k := savedMemo(t, "memo")
	s, sim := openVimScreen(t, store, k, 60, 5)
	typeInto(s, "v")
	if got := lastRow(s, sim); got != "-- VISUAL --" {
		t.Fatalf("visual mode bottom row = %q", got)
	}
	typeInto(s, "V")
	if got := lastRow(s, sim); got != "-- VISUAL LINE --" {
		t.Fatalf("visual line mode bottom row = %q", got)
	}
	press(s, tcell.KeyCtrlV)
	if got := lastRow(s, sim); got != "-- VISUAL BLOCK --" {
		t.Fatalf("visual block mode bottom row = %q", got)
	}
}

// reversed is which characters of a row are drawn reversed, as R and ., up to the last reversed one.
func reversed(sim tcell.SimulationScreen, y int) string {
	cells, w, _ := sim.GetContents()
	var sb strings.Builder
	for _, c := range cells[y*w : (y+1)*w] {
		_, _, attrs := c.Style.Decompose()
		switch {
		case len(c.Runes) == 0: // the right half of a wide character
		case attrs&tcell.AttrReverse != 0:
			sb.WriteByte('R')
		default:
			sb.WriteByte('.')
		}
	}
	return strings.TrimRight(sb.String(), ".")
}

func TestTheSelectionIsDrawnReversed(t *testing.T) {
	store, k := savedMemo(t, "abcd\n\nefgh\nメモ")
	s, sim := openVimScreen(t, store, k, 40, 10)
	typeInto(s, "lvjjl")
	s.draw()
	for y, want := range []string{".RRR", "R", "RRR", ""} {
		if got := reversed(sim, y); got != want {
			t.Fatalf("row %d reversed %q, want %q", y, got, want)
		}
	}
	typeInto(s, "Vj")
	s.draw()
	if got := reversed(sim, 3); got != "RR" {
		t.Fatalf("a wide line in the line selection reversed %q", got)
	}
	press(s, tcell.KeyEscape)
	s.draw()
	if got := reversed(sim, 0); got != "" {
		t.Fatalf("after Esc row 0 reversed %q", got)
	}
	if s.quitting {
		t.Fatal("Esc in visual mode closed the popup")
	}
}

func TestARectangleIsDrawnReversedWithTheWideCharactersItsEdgeCuts(t *testing.T) {
	store, k := savedMemo(t, "abcd\n\naメb\nabcd")
	s, sim := openVimScreen(t, store, k, 40, 10)
	typeInto(s, "ll")
	press(s, tcell.KeyCtrlV)
	typeInto(s, "jjj")
	s.draw()
	for y, want := range []string{"..R", "", ".R", "..R"} {
		if got := reversed(sim, y); got != want {
			t.Fatalf("row %d reversed %q, want %q", y, got, want)
		}
	}
}

func TestARectangleOverAWrappedLineIsDrawnReversedOnTheSameColumnsOfEachLine(t *testing.T) {
	store, k := savedMemo(t, "abcdefghijklmno\nxyz")
	s, sim := openVimScreen(t, store, k, 10, 10)
	typeInto(s, "l")
	press(s, tcell.KeyCtrlV)
	typeInto(s, "j")
	s.draw()
	for y, want := range []string{".R", "", ".R"} {
		if got := reversed(sim, y); got != want {
			t.Fatalf("row %d reversed %q, want %q", y, got, want)
		}
	}
}

// lit is which characters of a row are drawn as search matches, as H and ., up to the last match.
func lit(sim tcell.SimulationScreen, y int) string {
	cells, w, _ := sim.GetContents()
	var sb strings.Builder
	for _, c := range cells[y*w : (y+1)*w] {
		fg, bg, _ := c.Style.Decompose()
		switch {
		case len(c.Runes) == 0: // the right half of a wide character
		case bg == tcell.PaletteColor(3) && fg == tcell.ColorBlack:
			sb.WriteByte('H')
		default:
			sb.WriteByte('.')
		}
	}
	return strings.TrimRight(sb.String(), ".")
}

func TestTheSearchMatchesAreLitWhereTheyAreDrawn(t *testing.T) {
	cases := map[string]struct {
		text, keys string
		width      int
		want       []string
	}{
		"as the search is typed": {"ab\ncab", "/ab", 40, []string{"HH", ".HH"}},
		"after Enter":            {"ab\ncab", "/ab\r", 40, []string{"HH", ".HH"}},
		"past a wide character":  {"あab\ncdab", "/ab\r", 40, []string{".HH", "..HH"}},
		"on a line that wraps":   {"abXXab", "/ab\r", 4, []string{"HH", "HH"}},
		"a wide match":           {"xメモ", "/メモ\r", 40, []string{".HH"}},
		"nothing after a change": {"ab\ncab", "/ab\rx", 40, []string{"", ""}},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			store, k := savedMemo(t, c.text)
			s, sim := openVimScreen(t, store, k, c.width, 10)
			for _, r := range c.keys {
				if r == '\r' {
					press(s, tcell.KeyEnter)
					continue
				}
				typeInto(s, string(r))
			}
			s.draw()
			for y, want := range c.want {
				if got := lit(sim, y); got != want {
					t.Errorf("row %d lit %q, want %q", y, got, want)
				}
			}
		})
	}
}

func TestASelectedSearchMatchIsStillDrawnReversed(t *testing.T) {
	store, k := savedMemo(t, "ab ab")
	s, sim := openVimScreen(t, store, k, 40, 10)
	typeInto(s, "/ab")
	press(s, tcell.KeyEnter)
	typeInto(s, "vl")
	s.draw()
	if got := reversed(sim, 0); got != "...RR" {
		t.Fatalf("row 0 reversed %q, want the selection on the second match", got)
	}
	if got := lit(sim, 0); got != "HH" {
		t.Fatalf("row 0 lit %q, want only the match outside the selection", got)
	}
}

func attrsAt(sim tcell.SimulationScreen, x, y int) tcell.AttrMask {
	cells, w, _ := sim.GetContents()
	_, _, attrs := cells[y*w+x].Style.Decompose()
	return attrs
}

func TestASearchMatchIsLitWithoutLosingHowItsLineIsDrawn(t *testing.T) {
	store, k := savedMemo(t, "# ab\n- [x] ab")
	s, sim := openVimScreen(t, store, k, 40, 10)
	typeInto(s, "/ab")
	press(s, tcell.KeyEnter)
	s.draw()
	cases := []struct {
		what string
		x, y int
		attr tcell.AttrMask
		lit  string
	}{
		{"in a heading", 2, 0, tcell.AttrBold, "..HH"},
		{"in a checked item", 6, 1, tcell.AttrDim, "......HH"},
	}
	for _, c := range cases {
		if got := lit(sim, c.y); got != c.lit {
			t.Errorf("row %d lit %q, want %q", c.y, got, c.lit)
		}
		if got := attrsAt(sim, c.x, c.y); got&c.attr == 0 {
			t.Errorf("the match %s is drawn with %v, want %v kept", c.what, got, c.attr)
		}
	}
}

func TestGvSelectsTheSelectionAgainAfterAClickLeftVisualMode(t *testing.T) {
	store, k := savedMemo(t, "abcdef")
	s, _ := openVimScreen(t, store, k, 40, 10)
	s.draw()
	typeInto(s, "lvll")
	click(s, 5, 0)
	typeInto(s, "gvd")
	settle(s)
	if got := onDisk(t, store, k); got != "aef" {
		t.Fatalf("memo = %q, want the three characters the selection had gone", got)
	}
}

func TestGvBringsTheEndsOfASelectionLeftByTextFromOutsideInsideIt(t *testing.T) {
	store, k := savedMemo(t, "ab\ncd\nef")
	s, _ := openVimScreen(t, store, k, 40, 10)
	typeInto(s, "jjvl")
	if err := store.Save(k, "xyz"); err != nil {
		t.Fatal(err)
	}
	settle(s)
	typeInto(s, "gvd")
	settle(s)
	if got := onDisk(t, store, k); got != "z" {
		t.Fatalf("memo = %q, want the two characters the ends were brought onto gone", got)
	}
}

func TestTheCursorIsABlockInNormalModeAndABarInInsertMode(t *testing.T) {
	store, k := savedMemo(t, "memo")
	s, sim := openVimScreen(t, store, k, 40, 10)
	s.draw()
	if sim.shape != tcell.CursorStyleSteadyBlock {
		t.Fatalf("normal mode cursor %v", sim.shape)
	}
	typeInto(s, "i")
	s.draw()
	if sim.shape != tcell.CursorStyleSteadyBar {
		t.Fatalf("insert mode cursor %v", sim.shape)
	}
}

func TestUndoInTheMemoIsSaved(t *testing.T) {
	store, k := savedMemo(t, "a\nb")
	s, _ := openVimScreen(t, store, k, 40, 10)
	typeInto(s, "dd")
	settle(s)
	if got := onDisk(t, store, k); got != "b" {
		t.Fatalf("after dd: %q", got)
	}
	typeInto(s, "u")
	settle(s)
	if got := onDisk(t, store, k); got != "a\nb" {
		t.Fatalf("after u: %q", got)
	}
}

func TestWithVimKeysAYankGoesToTheTerminalClipboardAndADeleteDoesNot(t *testing.T) {
	store, k := savedMemo(t, "first line\nsecond")
	s, sim := openVimScreen(t, store, k, 40, 10)
	typeInto(s, "yy")
	if got := string(sim.GetClipboardData()); got != "first line" {
		t.Fatalf("clipboard %q", got)
	}
	typeInto(s, "jdd")
	if got := string(sim.GetClipboardData()); got != "first line" {
		t.Fatalf("dd changed the clipboard to %q", got)
	}
}

func TestCtrlRInTheMemoMakesAgainWhatUndoTookBackAndIsSaved(t *testing.T) {
	store, k := savedMemo(t, "a\nb")
	s, _ := openVimScreen(t, store, k, 40, 10)
	typeInto(s, "ddu")
	press(s, tcell.KeyCtrlR)
	settle(s)
	if got := onDisk(t, store, k); got != "b" {
		t.Fatalf("after Ctrl+R: %q", got)
	}
}

func TestAChangeFromOutsideCannotBeTakenBackWithUndo(t *testing.T) {
	store, k := savedMemo(t, "ab")
	s, _ := openVimScreen(t, store, k, 40, 10)
	typeInto(s, "x")
	settle(s)
	if err := store.Append(k, "from outside"); err != nil {
		t.Fatal(err)
	}
	s.saver.Poll()
	settle(s)
	typeInto(s, "u")
	settle(s)
	if got := onDisk(t, store, k); got != "b\nfrom outside\n" {
		t.Fatalf("memo = %q", got)
	}
}

func TestInNormalModeMoveKeysWorkAndKeepTheCursorOnACharacter(t *testing.T) {
	store, k := savedMemo(t, "abc\ndef")
	s, _ := openVimScreen(t, store, k, 40, 10)
	press(s, tcell.KeyCtrlN, tcell.KeyCtrlE)
	typeInto(s, "x")
	settle(s)
	if got := onDisk(t, store, k); got != "abc\nde" {
		t.Fatalf("memo = %q", got)
	}
}

func TestInNormalModeKeysThatChangeTextWithoutVimLeaveTheTextAsItIs(t *testing.T) {
	store, k := savedMemo(t, "abc")
	s, _ := openVimScreen(t, store, k, 40, 10)
	press(s, tcell.KeyEnter, tcell.KeyTab, tcell.KeyBackspace2, tcell.KeyCtrlD)
	settle(s)
	if shown, saved := s.buf.String(), onDisk(t, store, k); shown != "abc" || saved != "abc" {
		t.Fatalf("memo shown %q, saved %q", shown, saved)
	}
}

func TestWithVimKeysCtrlDAndCtrlUScrollHalfAScreenWithTheCursor(t *testing.T) {
	var lines []string
	for i := 1; i <= 30; i++ {
		lines = append(lines, fmt.Sprint(i))
	}
	store, k := savedMemo(t, strings.Join(lines, "\n"))
	s, sim := openVimScreen(t, store, k, 40, 11)
	press(s, tcell.KeyCtrlD)
	s.draw()
	if top, cursor := row(sim, 0), s.buf.Cursor().Line; top != "6" || cursor != 5 {
		t.Fatalf("after Ctrl+D the top row is %q and the cursor on line %d, want 6 and 5", top, cursor)
	}
	press(s, tcell.KeyCtrlD, tcell.KeyCtrlD, tcell.KeyCtrlD, tcell.KeyCtrlD, tcell.KeyCtrlD)
	s.draw()
	if top, cursor := row(sim, 0), s.buf.Cursor().Line; top != "21" || cursor != 29 {
		t.Fatalf("at the end the top row is %q and the cursor on line %d, want 21 and 29", top, cursor)
	}
	press(s, tcell.KeyCtrlU)
	s.draw()
	if top, cursor := row(sim, 0), s.buf.Cursor().Line; top != "16" || cursor != 24 {
		t.Fatalf("after Ctrl+U the top row is %q and the cursor on line %d, want 16 and 24", top, cursor)
	}
	if got := onDisk(t, store, k); got != strings.Join(lines, "\n") {
		t.Fatalf("scrolling changed the memo: %q", got)
	}
}

func TestWithVimKeysCtrlDInInsertModeDeletes(t *testing.T) {
	store, k := savedMemo(t, "abc")
	s, _ := openVimScreen(t, store, k, 40, 10)
	typeInto(s, "i")
	press(s, tcell.KeyCtrlD)
	settle(s)
	if got := onDisk(t, store, k); got != "bc" {
		t.Fatalf("memo = %q", got)
	}
}

func TestWithVimKeysCtrlAAndCtrlXInNormalModeAddToTheNumberAndAreSaved(t *testing.T) {
	store, k := savedMemo(t, "item 9")
	s, _ := openVimScreen(t, store, k, 40, 10)
	press(s, tcell.KeyCtrlA)
	settle(s)
	if got := onDisk(t, store, k); got != "item 10" {
		t.Fatalf("after Ctrl+A memo = %q", got)
	}
	press(s, tcell.KeyCtrlX, tcell.KeyCtrlX)
	settle(s)
	if got := onDisk(t, store, k); got != "item 8" {
		t.Fatalf("after Ctrl+X twice memo = %q", got)
	}
}

func TestCtrlAGoesToTheLineStartWithoutVimKeysAndInInsertMode(t *testing.T) {
	cases := map[string]struct {
		vim  bool
		keys string
	}{
		"without vim keys":         {false, ""},
		"in insert mode with them": {true, "A"},
	}
	for name, c := range cases {
		store, k := savedMemo(t, "item 9")
		var s *Screen
		if c.vim {
			s, _ = openVimScreen(t, store, k, 40, 10)
		} else {
			s, _ = openScreen(t, store, k, 40, 10)
		}
		typeInto(s, c.keys)
		press(s, tcell.KeyEnd, tcell.KeyCtrlA)
		typeInto(s, "X")
		settle(s)
		if got := onDisk(t, store, k); got != "Xitem 9" {
			t.Errorf("%s: memo = %q, want the X typed at the line start", name, got)
		}
	}
}

func TestWithVimKeysTheSearchIsTypedOnTheBottomRowWithTheCursorThere(t *testing.T) {
	store, k := savedMemo(t, "abc\nxyz abc")
	s, sim := openVimScreen(t, store, k, 40, 10)
	typeInto(s, "/ab")
	press(s, tcell.KeyDown)
	if got := lastRow(s, sim); got != "/ab" {
		t.Fatalf("bottom row = %q", got)
	}
	if x, y, visible := sim.GetCursor(); !visible || x != 3 || y != 9 {
		t.Fatalf("cursor at %d,%d (visible %v), want after the search on the bottom row", x, y, visible)
	}
	press(s, tcell.KeyEnter)
	if got := s.buf.Cursor(); got != (editor.Cursor{Line: 1, Col: 4}) {
		t.Fatalf("Enter went to %+v", got)
	}
	if got := lastRow(s, sim); got != "" {
		t.Fatalf("bottom row after Enter = %q", got)
	}
}

func TestWithVimKeysEscEndsTheSearchWithoutClosingThePopup(t *testing.T) {
	store, k := savedMemo(t, "abc")
	s, _ := openVimScreen(t, store, k, 40, 10)
	typeInto(s, "/b")
	press(s, tcell.KeyEscape)
	if s.quitting {
		t.Fatal("Esc in the search closed the popup")
	}
	typeInto(s, "x")
	settle(s)
	if got := onDisk(t, store, k); got != "bc" {
		t.Fatalf("memo = %q, want the x to run in normal mode where the cursor was", got)
	}
}

func TestWithVimKeysASearchThatFindsNothingSaysSoOnTheBottomRow(t *testing.T) {
	store, k := savedMemo(t, "abc")
	s, sim := openVimScreen(t, store, k, 40, 10)
	typeInto(s, "/zz")
	press(s, tcell.KeyEnter)
	if got := lastRow(s, sim); got != "Not found: zz" {
		t.Fatalf("bottom row = %q", got)
	}
}

func TestTextPastedInNormalModeIsInsertedAsText(t *testing.T) {
	store, k := savedMemo(t, "abc")
	s, _ := openVimScreen(t, store, k, 40, 10)
	s.handle(tcell.NewEventPaste(true))
	typeInto(s, "dd")
	s.handle(tcell.NewEventPaste(false))
	settle(s)
	if got := onDisk(t, store, k); got != "ddabc" {
		t.Fatalf("memo = %q", got)
	}
}

func TestWithoutVimKeysTheKeysAreTextAndEscClosesThePopup(t *testing.T) {
	store, k := savedMemo(t, "memo")
	s, sim := openScreen(t, store, k, 40, 10)
	typeInto(s, "ddxu")
	settle(s)
	if got := onDisk(t, store, k); got != "ddxumemo" {
		t.Fatalf("memo = %q", got)
	}
	if got := lastRow(s, sim); got != "" {
		t.Fatalf("bottom row = %q", got)
	}
	press(s, tcell.KeyEscape)
	if !s.quitting {
		t.Fatal("Esc did not close the popup")
	}
}

// escThen types r right after Esc, fast enough that the terminal reports the two as r with Alt.
func escThen(s *Screen, r rune) {
	s.handle(tcell.NewEventKey(tcell.KeyRune, r, tcell.ModAlt))
}

func TestWithVimKeysAKeyTypedRightAfterEscInInsertModeRunsInNormalMode(t *testing.T) {
	store, k := savedMemo(t, "memo")
	s, _ := openVimScreen(t, store, k, 40, 10)
	typeInto(s, "iAB")
	escThen(s, 'x')
	settle(s)
	if got := onDisk(t, store, k); got != "Amemo" {
		t.Fatalf("memo = %q, want the x to delete the B the cursor went back to", got)
	}
	if s.Vim.Mode() != editor.Normal {
		t.Fatal("still in insert mode")
	}
}

// typeFast sends bytes as the terminal does for keys typed faster than tcell waits after an Esc.
func typeFast(s *Screen, bytes string) {
	events := make(chan tcell.Event, len(bytes))
	tcell.NewInputProcessor(events).ScanUTF8([]byte(bytes))
	for len(events) > 0 {
		s.handle(<-events)
	}
}

func TestWithVimKeysAnArrowTypedRightAfterEscInInsertModeMovesInNormalMode(t *testing.T) {
	store, k := savedMemo(t, "ab\ncd")
	s, _ := openVimScreen(t, store, k, 40, 10)
	typeInto(s, "jAX")
	typeFast(s, "\x1b\x1b[A")
	typeInto(s, "x")
	settle(s)
	if got := onDisk(t, store, k); got != "a\ncdX" {
		t.Fatalf("memo = %q, want the x to delete the b above the X", got)
	}
}

func TestWithVimKeysEnterTypedRightAfterEscInInsertModeTypesNothing(t *testing.T) {
	store, k := savedMemo(t, "memo")
	s, _ := openVimScreen(t, store, k, 40, 10)
	typeInto(s, "iab")
	typeFast(s, "\x1b\r")
	settle(s)
	if got := onDisk(t, store, k); got != "abmemo" {
		t.Fatalf("memo = %q", got)
	}
	if s.Vim.Mode() != editor.Normal {
		t.Fatal("still in insert mode")
	}
}

func TestWithVimKeysAKeyTypedRightAfterTheEscThatLeavesTheMemoIsDropped(t *testing.T) {
	store, k := savedMemo(t, "memo")
	s, _ := openVimScreen(t, store, k, 40, 10)
	escThen(s, 'x')
	settle(s)
	if !s.quitting {
		t.Fatal("Esc in normal mode did not close the popup")
	}
	if got := onDisk(t, store, k); got != "memo" {
		t.Fatalf("memo = %q, want the x dropped", got)
	}
}

func TestWithoutVimKeysAKeyWithAltIsTyped(t *testing.T) {
	store, k := savedMemo(t, "memo")
	s, _ := openScreen(t, store, k, 40, 10)
	escThen(s, 'x')
	settle(s)
	if got := onDisk(t, store, k); got != "xmemo" || s.quitting {
		t.Fatalf("memo = %q, closed = %v", got, s.quitting)
	}
}

func TestAHalfTypedCommandEndsWithInputThatIsNoCommandOrAChangeFromOutside(t *testing.T) {
	pressing := func(key tcell.Key) func(*testing.T, *Screen, memo.Store, memo.Key) {
		return func(_ *testing.T, s *Screen, _ memo.Store, _ memo.Key) { press(s, key) }
	}
	cases := map[string]struct {
		between func(t *testing.T, s *Screen, store memo.Store, k memo.Key)
		want    string
	}{
		"an arrow":                         {pressing(tcell.KeyDown), "a\nb\nc"},
		"Ctrl+N":                           {pressing(tcell.KeyCtrlN), "a\nb\nc"},
		"Left at the start of the line":    {pressing(tcell.KeyLeft), "a\nb\nc"},
		"Home at the start of the line":    {pressing(tcell.KeyHome), "a\nb\nc"},
		"Up on the first line":             {pressing(tcell.KeyUp), "a\nb\nc"},
		"Ctrl+U at the top":                {pressing(tcell.KeyCtrlU), "a\nb\nc"},
		"a key that moves nothing":         {pressing(tcell.KeyF1), "a\nb\nc"},
		"the wheel with nothing to scroll": {func(_ *testing.T, s *Screen, _ memo.Store, _ memo.Key) { wheel(s, tcell.WheelUp) }, "a\nb\nc"},
		"a click on the cursor":            {func(_ *testing.T, s *Screen, _ memo.Store, _ memo.Key) { click(s, 0, 0) }, "a\nb\nc"},
		"a paste": {func(_ *testing.T, s *Screen, _ memo.Store, _ memo.Key) {
			s.handle(tcell.NewEventPaste(true))
			typeInto(s, "X")
			s.handle(tcell.NewEventPaste(false))
		}, "Xa\nb\nc"},
		"a change from outside": {func(t *testing.T, s *Screen, store memo.Store, k memo.Key) {
			if err := store.Append(k, "d"); err != nil {
				t.Fatal(err)
			}
			settle(s)
		}, "a\nb\nc\nd\n"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			store, k := savedMemo(t, "a\nb\nc")
			s, _ := openVimScreen(t, store, k, 40, 10)
			typeInto(s, "d")
			c.between(t, s, store, k)
			typeInto(s, "d")
			settle(s)
			if got := onDisk(t, store, k); got != c.want {
				t.Fatalf("memo = %q, want the second d to start a new command", got)
			}
		})
	}
}

func TestUndoStillWorksAfterAClearFromOutsideThatTheTypedTextOverwrote(t *testing.T) {
	store, k := savedMemo(t, "ab")
	s, sim := openVimScreen(t, store, k, 60, 10)
	typeInto(s, "x")
	if err := store.Save(k, ""); err != nil {
		t.Fatal(err)
	}
	settle(s)
	if bottom := lastRow(s, sim); !strings.Contains(bottom, "Cleared") {
		t.Fatalf("bottom row = %q", bottom)
	}
	typeInto(s, "u")
	settle(s)
	if got := onDisk(t, store, k); got != "ab" {
		t.Fatalf("memo = %q, want the x taken back", got)
	}
}

// Esc typed right before the toggle key arrives with it as one key with Alt; the popup still closes.
func TestWithVimKeysThePopupClosesOnTheToggleKeyTypedRightAfterEsc(t *testing.T) {
	s, store, k := popupWithKeys(t, "memo")
	s.Vim = editor.NewVim()
	typeInto(s, "ityped")
	typeFast(s, "\x1b\x02")
	typeInto(s, "m")
	if !s.quitting {
		t.Fatal("the toggle key typed right after Esc did not close the popup")
	}
	if got := onDisk(t, store, k); got != "typedmemo" {
		t.Fatalf("memo = %q", got)
	}
}

func TestWithVimKeysABindingWithAltClosesThePopup(t *testing.T) {
	store, k := savedMemo(t, "memo")
	s, _ := openVimScreen(t, store, k, 40, 10)
	cfg := filepath.Join(t.TempDir(), "config.toml")
	bindings := "[[keys.command]]\nkey = \"alt+m\"\ntype = \"plugin_action\"\ncommand = \"herdr-memo.toggle\"\n"
	if err := os.WriteFile(cfg, []byte(bindings), 0o600); err != nil {
		t.Fatal(err)
	}
	s.PopupKeys = NewPopupKeys(cfg)
	typeInto(s, "ityped")
	escThen(s, 'm')
	if !s.quitting {
		t.Fatal("alt+m did not close the popup")
	}
	if got := onDisk(t, store, k); got != "typedmemo" {
		t.Fatalf("memo = %q", got)
	}
}

// A prefix key with Alt is held back in the popup. When no binding follows, it reads as Esc and its key, and
// an Esc that closes the popup leaves the key typed after the prefix nowhere to go.
func TestWithVimKeysAKeyAfterAnAltPrefixThatClosesThePopupDoesNotReachTheMemo(t *testing.T) {
	store, k := savedMemo(t, "memo")
	s, _ := openVimScreen(t, store, k, 40, 10)
	cfg := filepath.Join(t.TempDir(), "config.toml")
	bindings := "[keys]\nprefix = \"alt+b\"\n\n[[keys.command]]\nkey = \"prefix+m\"\ntype = \"plugin_action\"\ncommand = \"herdr-memo.toggle\"\n"
	if err := os.WriteFile(cfg, []byte(bindings), 0o600); err != nil {
		t.Fatal(err)
	}
	s.PopupKeys = NewPopupKeys(cfg)
	escThen(s, 'b')
	typeInto(s, "x")
	settle(s)
	if !s.quitting {
		t.Fatal("Esc in normal mode did not close the popup")
	}
	if got := onDisk(t, store, k); got != "memo" {
		t.Fatalf("memo = %q, want the x dropped", got)
	}
}

// The memo keeps the keyboard when Esc cannot leave it, so the key typed right after Esc is the memo's.
func TestWithVimKeysAKeyTypedRightAfterAnEscThatCouldNotLeaveTheMemoRunsInIt(t *testing.T) {
	store, k := savedMemo(t, "memo")
	s, _ := openVimScreen(t, store, k, 40, 10)
	s.Placement, s.PaneID = Docked, "w1:p2"
	s.Client = herdr.Client{SocketPath: "/absent-herdr.sock"}
	escThen(s, 'x')
	settle(s)
	if got := onDisk(t, store, k); got != "emo" {
		t.Fatalf("memo = %q, want the x to delete the m", got)
	}
}

func TestWithVimKeysAKeyThatDoesNotMoveTheCursorInInsertModeKeepsWhatDotTypes(t *testing.T) {
	cases := map[string]func(s *Screen){
		"the wheel":             func(s *Screen) { wheel(s, tcell.WheelDown) },
		"Ctrl+W":                func(s *Screen) { press(s, tcell.KeyCtrlW) },
		"F1":                    func(s *Screen) { press(s, tcell.KeyF1) },
		"a click on the cursor": func(s *Screen) { click(s, 2, 0) },
	}
	for name, between := range cases {
		t.Run(name, func(t *testing.T) {
			store, k := savedMemo(t, "a\nb")
			s, _ := openVimScreen(t, store, k, 40, 10)
			s.draw()
			typeInto(s, "AX")
			between(s)
			typeInto(s, "Y")
			press(s, tcell.KeyEscape)
			typeInto(s, "j.")
			settle(s)
			if got := onDisk(t, store, k); got != "aXY\nbXY" {
				t.Fatalf("memo = %q", got)
			}
		})
	}
}

func TestWithVimKeysWhatASearchSaysGoesAtTheNextKeyEvenOneThatIsNoVimCommand(t *testing.T) {
	for name, key := range map[string]tcell.Key{"an arrow": tcell.KeyDown, "Ctrl+D": tcell.KeyCtrlD, "Ctrl+U": tcell.KeyCtrlU} {
		t.Run(name, func(t *testing.T) {
			store, k := savedMemo(t, "abc\ndef")
			s, sim := openVimScreen(t, store, k, 40, 10)
			typeInto(s, "/zz")
			press(s, tcell.KeyEnter)
			if got := lastRow(s, sim); got != "Not found: zz" {
				t.Fatalf("bottom row = %q", got)
			}
			press(s, key)
			if got := lastRow(s, sim); got != "" {
				t.Fatalf("bottom row after the key = %q", got)
			}
		})
	}
}
