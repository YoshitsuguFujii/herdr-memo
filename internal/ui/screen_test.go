package ui

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/gdamore/tcell/v2"
	"github.com/gdamore/tcell/v2/terminfo"

	"herdr-memo/internal/dock"
	"herdr-memo/internal/editor"
	"herdr-memo/internal/herdr"
	"herdr-memo/internal/memo"
)

func openScreen(t *testing.T, store memo.Store, k memo.Key, width, height int) (*Screen, tcell.SimulationScreen) {
	t.Helper()
	s := &Screen{Placement: Popup, Key: k, Store: store}
	if err := s.load(); err != nil {
		t.Fatal(err)
	}
	sim := tcell.NewSimulationScreen("UTF-8")
	if err := s.attach(sim); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(sim.Fini)
	sim.SetSize(width, height)
	return s, sim
}

func press(s *Screen, keys ...tcell.Key) {
	for _, k := range keys {
		s.handle(tcell.NewEventKey(k, 0, 0))
	}
}

func typeInto(s *Screen, text string) {
	for _, r := range text {
		s.handle(tcell.NewEventKey(tcell.KeyRune, r, 0))
	}
}

// settle does what the screen's loop does between keys: the background write, then taking in what it reported.
func settle(s *Screen) {
	s.saver.Flush()
	s.sync()
}

func row(sim tcell.SimulationScreen, y int) string {
	cells, w, _ := sim.GetContents()
	var sb strings.Builder
	for _, c := range cells[y*w : (y+1)*w] {
		sb.WriteString(string(c.Runes))
	}
	return strings.TrimRight(sb.String(), " ")
}

func lastRow(s *Screen, sim tcell.SimulationScreen) string {
	s.draw()
	_, h := sim.Size()
	return row(sim, h-1)
}

func TestALineAppendedFromOutsideWhileTypingLandsAfterTheTypedText(t *testing.T) {
	store, k := savedMemo(t, "a\n")
	s, sim := openScreen(t, store, k, 40, 10)
	press(s, tcell.KeyDown)
	if err := store.Append(k, "from the agent"); err != nil {
		t.Fatal(err)
	}
	typeInto(s, "typed")
	settle(s)
	want := "a\ntyped\nfrom the agent\n"
	if got := onDisk(t, store, k); got != want {
		t.Fatalf("memo = %q, want %q", got, want)
	}
	if s.buf.String() != want {
		t.Fatalf("screen shows %q", s.buf.String())
	}
	if got := lastRow(s, sim); got != "" {
		t.Fatalf("a clean merge needs no warning, got %q", got)
	}
}

func TestAnOutsideChangeWhileTypingKeepsTheTypedTextAndSaysSo(t *testing.T) {
	cases := map[string]struct{ theirs, want, told string }{
		"cleared":   {"", "a\ntyped", "Cleared"},
		"rewritten": {"rewritten elsewhere\n", "a\ntyped\n\n" + outsideHeading + "rewritten elsewhere\n", "both"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			store, k := savedMemo(t, "a\n")
			s, sim := openScreen(t, store, k, 60, 10)
			press(s, tcell.KeyDown)
			if err := store.Save(k, c.theirs); err != nil {
				t.Fatal(err)
			}
			typeInto(s, "typed")
			settle(s)
			if got := onDisk(t, store, k); got != c.want {
				t.Fatalf("memo = %q, want %q", got, c.want)
			}
			if warning := lastRow(s, sim); !strings.Contains(warning, c.told) {
				t.Fatalf("bottom row = %q", warning)
			}
		})
	}
}

func TestAFailedSaveIsShownUntilASaveSucceeds(t *testing.T) {
	root := filepath.Join(t.TempDir(), "state")
	store := memo.Store{Root: root}
	k, _ := memo.KeyFor("default", "w1:t1")
	s, sim := openScreen(t, store, k, 60, 10)
	if err := os.WriteFile(root, nil, 0o600); err != nil { // a file where the folder should be
		t.Fatal(err)
	}
	typeInto(s, "typed")
	settle(s)
	if warning := lastRow(s, sim); !strings.Contains(warning, "Not saved") {
		t.Fatalf("bottom row = %q", warning)
	}
	if err := os.Remove(root); err != nil {
		t.Fatal(err)
	}
	settle(s)
	if warning := lastRow(s, sim); warning != "" {
		t.Fatalf("bottom row after the save = %q", warning)
	}
	if got := onDisk(t, store, k); got != "typed" {
		t.Fatalf("memo = %q", got)
	}
}

func TestEscInTheMemoPaneShowsWhyTheKeyboardCannotGoBackAtTheDefaultWidth(t *testing.T) {
	store, k := savedMemo(t, "memo")
	s, sim := openScreen(t, store, k, dock.DefaultCols, 10)
	s.Placement, s.PaneID = Docked, "w1:p2"
	// A short path: one longer than a socket address holds fails with another reason.
	s.Client = herdr.Client{SocketPath: "/absent-herdr.sock"}
	press(s, tcell.KeyEscape)
	if got := lastRow(s, sim); !strings.HasPrefix(got, syscall.ENOENT.Error()) {
		t.Fatalf("bottom row = %q, want it to start with why Herdr could not be reached", got)
	}
}

// unsavable makes the memo file impossible to write while its folder stays writable.
func unsavable(t *testing.T, store memo.Store, k memo.Key) {
	t.Helper()
	if err := os.Remove(store.MemoPath(k)); err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	if err := os.MkdirAll(store.MemoPath(k), 0o700); err != nil {
		t.Fatal(err)
	}
}

func TestAPopupStaysOpenWhileItsMemoCannotBeSavedUntilClosedAgain(t *testing.T) {
	store, k := savedMemo(t, "a\n")
	s, sim := openScreen(t, store, k, 80, 10)
	unsavable(t, store, k)
	typeInto(s, "typed")
	press(s, tcell.KeyEscape)
	if s.quitting {
		t.Fatal("the popup closed with the memo unsaved")
	}
	if warning := lastRow(s, sim); !strings.Contains(warning, "Not saved") || !strings.Contains(warning, "again") {
		t.Fatalf("bottom row = %q", warning)
	}
	press(s, tcell.KeyEscape)
	if !s.quitting {
		t.Fatal("closing again did not close the popup")
	}
}

func TestAMemoThatCannotBeSavedOnExitIsKeptInACopyBesideIt(t *testing.T) {
	store, k := savedMemo(t, "a\n")
	s, _ := openScreen(t, store, k, 40, 10)
	unsavable(t, store, k)
	typeInto(s, "typed")
	err := s.saveBeforeExit()
	if err == nil {
		t.Fatal("the lost save was not reported")
	}
	copies, listErr := store.UnsavedCopies(k)
	if listErr != nil || len(copies) != 1 || !strings.Contains(err.Error(), copies[0]) {
		t.Fatalf("copies %v (%v), error %v", copies, listErr, err)
	}
	if got, _ := os.ReadFile(copies[0]); string(got) != "typeda\n" {
		t.Fatalf("copy holds %q", got)
	}
}

func TestASavedMemoLeavesNoCopyOnExit(t *testing.T) {
	store, k := savedMemo(t, "a\n")
	s, _ := openScreen(t, store, k, 40, 10)
	typeInto(s, "typed")
	if err := s.saveBeforeExit(); err != nil {
		t.Fatal(err)
	}
	if got := onDisk(t, store, k); got != "typeda\n" {
		t.Fatalf("memo = %q", got)
	}
	if copies, err := store.UnsavedCopies(k); err != nil || len(copies) != 0 {
		t.Fatalf("copies %v, %v", copies, err)
	}
}

// Closing a tab deletes its memo and hangs up the memo pane; the pane's last save must not bring it back.
func TestAMemoDeletedWhileOpenIsNotWrittenBackWhenThePaneCloses(t *testing.T) {
	store, k := savedMemo(t, "a\n")
	s, _ := openScreen(t, store, k, 40, 10)
	typeInto(s, "typed")
	if err := store.Delete(k); err != nil {
		t.Fatal(err)
	}
	if err := s.saveBeforeExit(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(store.MemoPath(k)); !os.IsNotExist(err) {
		t.Fatalf("memo file came back: %v", err)
	}
}

func TestControlCharactersInTheMemoAreDrawnAsVisibleSymbols(t *testing.T) {
	text := "\x1b[31mred\a\r\n\u009b2J\x7f\n\u202eabc"
	store, k := savedMemo(t, text)
	s, sim := openScreen(t, store, k, 40, 10)
	s.draw()
	if got := row(sim, 0); got != "␛[31mred␇␍" {
		t.Errorf("first row = %q", got)
	}
	if got := row(sim, 1); got != "␦2J␡" {
		t.Errorf("second row = %q", got)
	}
	if got := row(sim, 2); got != "␦abc" {
		t.Errorf("third row = %q", got)
	}
	if got := onDisk(t, store, k); got != text {
		t.Errorf("memo changed to %q", got)
	}
}

func TestPastedTextLandsAtTheCursorWithItsTabsAndLineBreaks(t *testing.T) {
	store, k := savedMemo(t, "[]")
	s, _ := openScreen(t, store, k, 40, 10)
	press(s, tcell.KeyRight)
	s.handle(tcell.NewEventPaste(true))
	typeInto(s, "a")
	press(s, tcell.KeyTab, tcell.KeyEnter)
	typeInto(s, "b")
	press(s, tcell.KeyEscape) // dropped during a paste, not a key that ends editing
	s.handle(tcell.NewEventPaste(false))
	settle(s)
	if got := onDisk(t, store, k); got != "[a\t\nb]" {
		t.Fatalf("memo = %q", got)
	}
}

func TestHeadingsAreBoldInThePalettesBlueAndCheckedItemsDimAtAnyIndent(t *testing.T) {
	text := "# Next\n  ## sub\n- [x] done\n    - [X] done deeper\n        - [x] done deepest\n- [ ] open\nnot # a heading"
	store, k := savedMemo(t, text)
	s, sim := openScreen(t, store, k, 40, 10)
	s.draw()
	cells, w, _ := sim.GetContents()
	blueBold := tcell.StyleDefault.Foreground(tcell.PaletteColor(4)).Bold(true)
	dim := tcell.StyleDefault.Dim(true)
	want := []tcell.Style{blueBold, blueBold, dim, dim, dim, tcell.StyleDefault, tcell.StyleDefault}
	for y, style := range want {
		got := tcell.StyleDefault
		for _, c := range cells[y*w : (y+1)*w] {
			if len(c.Runes) > 0 && c.Runes[0] != ' ' {
				got = c.Style
				break
			}
		}
		if got != style {
			t.Errorf("row %d %q: style %v, want %v", y, row(sim, y), got, style)
		}
	}
}

func TestAPasteWhoseEndNeverArrivesEndsOnceItsInputStops(t *testing.T) {
	store, k := savedMemo(t, "memo")
	s, _ := openScreen(t, store, k, 40, 10)
	start := time.Now()
	s.handle(tcell.NewEventPaste(true))
	typeInto(s, "pasted ")
	s.tick(start.Add(time.Second - time.Millisecond))
	press(s, tcell.KeyEscape) // still during the paste, so dropped
	last := time.Now()
	if s.quitting {
		t.Fatal("the paste ended while it was still arriving")
	}
	s.tick(last.Add(time.Second))
	press(s, tcell.KeyEscape)
	if !s.quitting {
		t.Fatal("Esc after the cut-off paste did not close the popup")
	}
	if got := onDisk(t, store, k); got != "pasted memo" {
		t.Fatalf("memo = %q", got)
	}
}

// The terminal is gone, for example when Herdr closes the pane without a hangup.
func TestTheScreenEndsWhenTheTerminalFails(t *testing.T) {
	store, k := savedMemo(t, "memo")
	s, _ := openScreen(t, store, k, 40, 10)
	s.handle(tcell.NewEventError(errors.New("read /dev/tty: input/output error")))
	if !s.quitting {
		t.Fatal("the screen kept running without its terminal")
	}
}

// teardownWatch is a terminal that receives the given input once set up, and reads the memo file
// when its teardown starts.
type teardownWatch struct {
	tcell.SimulationScreen
	input      []tcell.Event
	read       func() string
	atTeardown string
}

func (w *teardownWatch) Init() error {
	if err := w.SimulationScreen.Init(); err != nil {
		return err
	}
	for _, ev := range w.input {
		if err := w.PostEvent(ev); err != nil {
			return err
		}
	}
	return nil
}

func (w *teardownWatch) Fini() {
	w.atTeardown = w.read()
	w.SimulationScreen.Fini()
}

// Restoring the terminal can fail or hang when the terminal is gone, so the last input, here a paste
// whose end never arrived, is saved before the teardown starts.
func TestTheLastInputIsSavedBeforeTheTerminalIsTornDown(t *testing.T) {
	store, k := savedMemo(t, "memo")
	s := &Screen{Placement: Popup, Key: k, Store: store}
	if err := s.load(); err != nil {
		t.Fatal(err)
	}
	input := []tcell.Event{tcell.NewEventPaste(true)}
	for _, r := range "pasted " {
		input = append(input, tcell.NewEventKey(tcell.KeyRune, r, 0))
	}
	input = append(input, tcell.NewEventError(errors.New("read /dev/tty: input/output error")))
	term := &teardownWatch{SimulationScreen: tcell.NewSimulationScreen("UTF-8"), input: input,
		read: func() string { return onDisk(t, store, k) }}
	if err := s.show(term); err != nil {
		t.Fatal(err)
	}
	if term.atTeardown != "pasted memo" {
		t.Fatalf("memo on disk when the teardown started = %q", term.atTeardown)
	}
}

// popupWithKeys opens the memo in a popup that knows Herdr's bindings of prefix+m to toggle and
// prefix+s to show.
func popupWithKeys(t *testing.T, body string) (*Screen, memo.Store, memo.Key) {
	t.Helper()
	store, k := savedMemo(t, body)
	s, _ := openScreen(t, store, k, 40, 10)
	cfg := filepath.Join(t.TempDir(), "config.toml")
	bindings := `
[[keys.command]]
key = "prefix+m"
type = "plugin_action"
command = "herdr-memo.toggle"

[[keys.command]]
key = "prefix+s"
type = "plugin_action"
command = "herdr-memo.show"
`
	if err := os.WriteFile(cfg, []byte(bindings), 0o600); err != nil {
		t.Fatal(err)
	}
	s.PopupKeys = NewPopupKeys(cfg)
	return s, store, k
}

var ctrlB = tcell.NewEventKey(tcell.KeyCtrlB, 0, tcell.ModCtrl)

func TestTheShowKeyInsideThePopupNeitherClosesItNorTypesAndTheToggleKeyStillClosesIt(t *testing.T) {
	s, store, k := popupWithKeys(t, "memo")
	s.handle(ctrlB)
	typeInto(s, "s")
	settle(s)
	if s.quitting {
		t.Fatal("the show key closed the popup")
	}
	if got := onDisk(t, store, k); got != "memo" {
		t.Fatalf("memo = %q", got)
	}
	s.handle(ctrlB)
	typeInto(s, "m")
	if !s.quitting {
		t.Fatal("the toggle key did not close the popup")
	}
}

// ctrl+b moves the cursor left in the editor; held as a possible prefix, it still does when no binding follows.
func TestKeysHeldAsAPrefixGoToTheEditorWhenNoBindingFollows(t *testing.T) {
	s, store, k := popupWithKeys(t, "ab")
	press(s, tcell.KeyEnd)
	s.handle(ctrlB)
	typeInto(s, "x")
	settle(s)
	if got := onDisk(t, store, k); got != "axb" {
		t.Fatalf("memo = %q", got)
	}
}

func TestAPopupThatCannotSaveClosesOnTheSecondPressOfTheToggleKey(t *testing.T) {
	s, store, k := popupWithKeys(t, "memo")
	unsavable(t, store, k)
	typeInto(s, "typed")
	s.handle(ctrlB)
	typeInto(s, "m")
	if s.quitting {
		t.Fatal("the popup closed with the memo unsaved")
	}
	s.handle(ctrlB)
	typeInto(s, "m")
	if !s.quitting {
		t.Fatal("pressing the toggle key again did not close the popup")
	}
}

func TestAPopupThatCannotSaveRefusesToCloseAgainAfterMoreTyping(t *testing.T) {
	store, k := savedMemo(t, "a\n")
	s, _ := openScreen(t, store, k, 80, 10)
	unsavable(t, store, k)
	typeInto(s, "typed")
	press(s, tcell.KeyEscape, tcell.KeyLeft)
	typeInto(s, "more")
	press(s, tcell.KeyEscape)
	if s.quitting {
		t.Fatal("the popup closed without telling that the new text is not saved either")
	}
}

// The screen ends on a hangup or a terminal error, possibly in the middle of a paste.
func TestAPasteWhoseEndNeverArrivedIsSavedWhenTheScreenEnds(t *testing.T) {
	store, k := savedMemo(t, "memo")
	s, _ := openScreen(t, store, k, 40, 10)
	s.handle(tcell.NewEventPaste(true))
	typeInto(s, "pasted ")
	if err := s.saveBeforeExit(); err != nil {
		t.Fatal(err)
	}
	if got := onDisk(t, store, k); got != "pasted memo" {
		t.Fatalf("memo = %q", got)
	}
}

func TestEachLineBreakOfAPasteBecomesOneLineBreakWhateverItsKind(t *testing.T) {
	cases := map[string]string{
		"CR LF":            "\r\n",
		"CR":               "\r",
		"LF":               "\n",
		"LF as a key code": "\x1b[10u",
	}
	for name, lineBreak := range cases {
		t.Run(name, func(t *testing.T) {
			store, k := savedMemo(t, "")
			s, _ := openScreen(t, store, k, 40, 10)
			pasteFromTerminal(t, s, "a"+lineBreak+"b"+lineBreak+lineBreak)
			settle(s)
			if got := onDisk(t, store, k); got != "a\nb\n\n" {
				t.Fatalf("memo = %q", got)
			}
		})
	}
}

func pasteFromTerminal(t *testing.T, s *Screen, text string) {
	t.Helper()
	term, tty := newTerminal(t, "xterm-256color")
	if err := term.Init(); err != nil {
		t.Fatal(err)
	}
	defer term.Fini()
	term.EnablePaste()
	events, quit := make(chan tcell.Event), make(chan struct{})
	defer close(quit)
	go term.ChannelEvents(events, quit)
	tty.in <- []byte("\x1b[200~" + text + "\x1b[201~")
	for {
		select {
		case ev := <-events:
			s.handle(ev)
			if paste, ok := ev.(*tcell.EventPaste); ok && paste.End() {
				return
			}
		case <-time.After(time.Second):
			t.Fatal("the end of the paste never came")
		}
	}
}

func newTerminal(t *testing.T, name string) (tcell.Screen, *recordingTty) {
	t.Helper()
	tty := &recordingTty{in: make(chan []byte, 1), done: make(chan struct{})}
	ti, err := terminfo.LookupTerminfo(name)
	if err != nil {
		t.Fatal(err)
	}
	term, err := newLinkClosingScreen(tty, ti)
	if err != nil {
		t.Fatal(err)
	}
	return term, tty
}

func TestTheEndOfThePinnedAreaIsDrawnAsARuleAcrossTheWholeWidthAndTheMemoIsKeptAsWritten(t *testing.T) {
	text := "## Task\nfix the login bug\n<!-- end of pin -->\n- [ ] note\n---"
	store, k := savedMemo(t, text)
	s, sim := openScreen(t, store, k, 18, 10)
	s.draw()
	if got := row(sim, 2); got != strings.Repeat("─", 18) {
		t.Errorf("rule row = %q", got)
	}
	if got := row(sim, 3); got != "" {
		t.Errorf("the rest of the wrapped end line = %q", got)
	}
	if got := row(sim, 5); got != "---" {
		t.Errorf("a rule of the memo's own = %q", got)
	}
	if got := onDisk(t, store, k); got != text {
		t.Errorf("memo changed to %q", got)
	}
}

func TestAChecklistLineInThePinnedAreaIsCutWithAnEllipsisAtTheWidthAndShowsMoreWhenTheScreenIsWider(t *testing.T) {
	text := "## Task\n- [ ] 2-2 Herdr reads it and the user tries Ctrl+click\n<!-- end of pin -->\nnote"
	store, k := savedMemo(t, text)
	s, sim := openScreen(t, store, k, 20, 10)
	s.draw()
	if got := row(sim, 1); got != "- [ ] 2-2 Herdr rea…" {
		t.Errorf("narrow row = %q", got)
	}
	if got := row(sim, 2); got != strings.Repeat("─", 20) {
		t.Errorf("the cut line took more than one row: %q", got)
	}
	sim.SetSize(80, 10)
	s.draw()
	if got := row(sim, 1); got != "- [ ] 2-2 Herdr reads it and the user tries Ctrl+click" {
		t.Errorf("wide row = %q", got)
	}
}

func TestTheChecklistLineTheCursorIsOnWrapsSoEditingShowsAllOfIt(t *testing.T) {
	text := "## Task\n- [ ] 2-2 Herdr reads it and the user tries Ctrl+click\n<!-- end of pin -->\nnote"
	store, k := savedMemo(t, text)
	s, sim := openScreen(t, store, k, 20, 10)
	press(s, tcell.KeyDown)
	s.draw()
	if got := row(sim, 1); got != "- [ ] 2-2 Herdr read" {
		t.Errorf("first row = %q", got)
	}
	if got := row(sim, 2); got != "s it and the user tr" {
		t.Errorf("second row = %q", got)
	}
}

func TestAChecklistLineBelowThePinnedAreaStillWraps(t *testing.T) {
	text := "<!-- end of pin -->\n- [ ] 2-2 Herdr reads it and the user tries Ctrl+click\nnote"
	store, k := savedMemo(t, text)
	s, sim := openScreen(t, store, k, 20, 10)
	s.draw()
	if got := row(sim, 1); got != "- [ ] 2-2 Herdr read" {
		t.Errorf("first row = %q", got)
	}
	if got := row(sim, 2); got != "s it and the user tr" {
		t.Errorf("second row = %q", got)
	}
}

// The pinned area goes above the memo, and the cursor stays on the line it was on, so what is typed next
// is not put in the area and lost when the area is replaced.
func TestTextTypedAfterThePinnedAreaIsPutAboveTheMemoLandsWhereTheCursorWas(t *testing.T) {
	store, k := savedMemo(t, "note one\nnote two\n")
	s, _ := openScreen(t, store, k, 40, 10)
	press(s, tcell.KeyDown, tcell.KeyEnd)
	if err := store.SetPin(k, "fix the login bug"); err != nil {
		t.Fatal(err)
	}
	s.saver.Poll()
	settle(s)
	typeInto(s, "!")
	settle(s)
	if err := store.SetPin(k, "login bug: retry the token refresh"); err != nil {
		t.Fatal(err)
	}
	want := "login bug: retry the token refresh\n<!-- end of pin -->\nnote one\nnote two!\n"
	if got := onDisk(t, store, k); got != want {
		t.Fatalf("memo = %q, want %q", got, want)
	}
}

func TestAPinnedAreaWrittenWhileTextIsTypedKeepsTheTypedTextBelowItAndShowsTheAreaInGreen(t *testing.T) {
	store, k := savedMemo(t, "note one\n")
	s, sim := openScreen(t, store, k, 40, 10)
	press(s, tcell.KeyEnd)
	typeInto(s, "!")
	if err := store.SetPin(k, "fix the login bug"); err != nil {
		t.Fatal(err)
	}
	s.saver.Poll()
	settle(s)
	want := "fix the login bug\n<!-- end of pin -->\nnote one!\n"
	if got := onDisk(t, store, k); got != want {
		t.Fatalf("memo = %q, want %q", got, want)
	}
	s.draw()
	cells, w, _ := sim.GetContents()
	green := func(y int) bool {
		_, background, _ := cells[y*w].Style.Decompose()
		return background == tcell.ColorGreen
	}
	if !green(0) || green(2) {
		t.Fatalf("green: the area %v, the typed line %v", green(0), green(2))
	}
}

func TestTheLinesAChangeFromOutsideWroteAreThoseBetweenTheLinesItKeptAtTheStartAndTheEnd(t *testing.T) {
	cases := map[string]struct {
		from, to   string
		start, end int
	}{
		"one line checked":         {"a\n- [ ] x\n- [ ] y\nb", "a\n- [x] x\n- [ ] y\nb", 1, 2},
		"a line added at the end":  {"a\nb", "a\nb\nc", 2, 3},
		"a line added in between":  {"a\nc", "a\nb\nc", 1, 2},
		"a line removed":           {"a\nb\nc", "a\nc", 1, 1},
		"the same line twice over": {"a\na", "a\na\na", 2, 3},
		"two lines apart":          {"a\nb\nc", "A\nb\nC", 0, 3},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			if start, end := changedLines(c.from, c.to); start != c.start || end != c.end {
				t.Fatalf("changed lines = %d to %d, want %d to %d", start, end, c.start, c.end)
			}
		})
	}
}

func outsideChangeTest(t *testing.T) (*Screen, memo.Store, memo.Key, func(x, y int) bool) {
	t.Helper()
	store, k := savedMemo(t, "- [ ] one\n- [ ] two\n")
	s, sim := openScreen(t, store, k, 20, 10)
	if err := store.Save(k, "- [ ] one\n- [x] two\n"); err != nil {
		t.Fatal(err)
	}
	s.saver.Poll()
	settle(s)
	return s, store, k, func(x, y int) bool {
		t.Helper()
		s.draw()
		cells, w, _ := sim.GetContents()
		_, background, _ := cells[y*w+x].Style.Decompose()
		return background == tcell.ColorGreen
	}
}

func TestALineChangedFromOutsideIsDrawnApartAcrossTheRowUntilItsTimeIsUp(t *testing.T) {
	s, _, _, green := outsideChangeTest(t)
	if !green(0, 1) || !green(19, 1) || green(0, 0) {
		t.Fatalf("green: changed line %v, end of its row %v, untouched line %v", green(0, 1), green(19, 1), green(0, 0))
	}
	s.outsideChangeShownUntil = time.Now().Add(-time.Millisecond)
	if green(0, 1) {
		t.Fatal("still drawn apart after its time")
	}
}

// The lines may have moved, so green on them would point at other lines.
func TestALineChangedFromOutsideIsNoLongerDrawnApartOnceTheMemoIsEdited(t *testing.T) {
	s, _, _, green := outsideChangeTest(t)
	press(s, tcell.KeyEnter)
	if green(0, 1) || green(0, 2) {
		t.Fatal("still drawn apart after an edit")
	}
}

func TestAURLWrappedOverRowsLinksEveryRowToTheWholeURL(t *testing.T) {
	url := "https://github.com/shiki-lab/skg04/pull/10308"
	store, k := savedMemo(t, "## PR\nsee "+url)
	s, sim := openScreen(t, store, k, 20, 10)
	s.draw()
	cells, w, _ := sim.GetContents()
	linked := tcell.StyleDefault.Url(url)
	var got strings.Builder
	for _, c := range cells[1*w : 5*w] {
		if c.Style == linked {
			got.WriteString(string(c.Runes))
		}
	}
	if got.String() != url {
		t.Errorf("linked text = %q, want %q", got.String(), url)
	}
}

func TestAURLStartsAtASchemeOfAnyCaseNotRightAfterALetterOrDigitAndNeedsOneAfterTheSlashes(t *testing.T) {
	assertLinkedRuns(t, map[string][]string{
		"見るhttps://a.com":              {"https://a.com"},
		"HTTPS://A.COM/X":              {"HTTPS://A.COM/X"},
		"_https://example.com_":        {"https://example.com"},
		"xhttps://a.com":               nil,
		"xhttps://a.com,https://b.com": {"https://b.com"},
		"httpſ://a.com":                nil,
		"see https://...":              nil,
		"see https://#":                nil,
	})
}

func TestAURLEndsBeforeTheTextAndPunctuationAroundIt(t *testing.T) {
	assertLinkedRuns(t, map[string][]string{
		"https://example.com/a. 次へ":                      {"https://example.com/a"},
		"https://example.com/aを見る":                       {"https://example.com/a"},
		"https://example.com/a\u212a":                    {"https://example.com/a"},
		"[PR](https://example.com/pull/1)":               {"https://example.com/pull/1"},
		"[PR](https://example.com/pull/1).Next":          {"https://example.com/pull/1"},
		"(https://a.com)(https://b.com)":                 {"https://a.com", "https://b.com"},
		"[https://a.com](https://a.com)":                 {"https://a.com", "https://a.com"},
		"[![CI](https://x.com/b.svg)](https://x.com/ci)": {"https://x.com/b.svg", "https://x.com/ci"},
		"[see https://a.com]":                            {"https://a.com"},
		"(see https://example.com/a_(b))":                {"https://example.com/a_(b)"},
		"[report](https://example.com/files/report_)":    {"https://example.com/files/report_"},
		"**https://example.com/a**":                      {"https://example.com/a"},
		"'https://example.com/a?q=1'":                    {"https://example.com/a?q=1"},
	})
}

func assertLinkedRuns(t *testing.T, cases map[string][]string) {
	t.Helper()
	for line, want := range cases {
		if got := linkedRuns(t, line); !slices.Equal(got, want) {
			t.Errorf("%q links %q, want %q", line, got, want)
		}
	}
}

// linkedRuns gives the URL of each run of linked characters in the line, after checking the run is the URL.
func linkedRuns(t *testing.T, line string) []string {
	t.Helper()
	texts, urls := linkedTexts(line)
	for i, text := range texts {
		if text != urls[i] {
			t.Errorf("%q links %q to %q", line, text, urls[i])
		}
	}
	return urls
}

func linkedTexts(line string) (texts, urls []string) {
	clusters := editor.NewBuffer(line).Line(0)
	linked := links(clusters)
	run, prev := "", ""
	endRun := func() {
		if run == "" {
			return
		}
		texts = append(texts, run)
		urls = append(urls, prev)
		run = ""
	}
	for i, c := range clusters {
		url := ""
		if i < len(linked) {
			url = linked[i]
		}
		if url != prev {
			endRun()
		}
		if url != "" {
			run += c.Text
		}
		prev = url
	}
	endRun()
	return texts, urls
}

func TestAPathLinksToItsFileURLOnlyWhenItNamesAFileOrADirectoryThatExists(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	file := filepath.Join(home, "notes.md")
	mustWrite(t, file)
	cases := map[string][2][]string{
		"see " + file:                   {{file}, {"file://" + file}},
		"Dir: ~/notes.md":               {{"~/notes.md"}, {"file://" + file}},
		file + "を開く":                    {{file}, {"file://" + file}},
		"(" + file + "), " + home + ".": {{file, home}, {"file://" + file, "file://" + home}},
		"`" + file + "`":                {{file}, {"file://" + file}},
		home + "/missing":               {nil, nil},
		"https://a.com " + file:         {{"https://a.com", file}, {"https://a.com", "file://" + file}},
	}
	assertLinkedTexts(t, cases)
}

func TestAPathGoingOnFromWhatIsRightBeforeItIsNotLinkedAsAPath(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	file := filepath.Join(home, "notes.md")
	mustWrite(t, file)
	assertLinkedTexts(t, map[string][2][]string{
		"and" + file:                    {nil, nil},
		"." + file:                      {nil, nil},
		".." + file:                     {nil, nil},
		"KEY=" + file:                   {nil, nil},
		"${HOME}" + file:                {nil, nil},
		"$(pwd)" + file:                 {nil, nil},
		"a[0]" + file:                   {nil, nil},
		"file://" + file:                {nil, nil},
		"https://example.com" + file:    {{"https://example.com" + file}, {"https://example.com" + file}},
		"https://a.com/x(" + file + ")": {{"https://a.com/x(" + file + ")"}, {"https://a.com/x(" + file + ")"}},
	})
}

// The path ends between e and its accent, so linking the e would open a file the line does not show.
func TestAPathEndingInsideACharacterIsNotLinked(t *testing.T) {
	file := filepath.Join(t.TempDir(), "e")
	mustWrite(t, file)
	assertLinkedTexts(t, map[string][2][]string{
		file + "\u0301": {nil, nil},
	})
}

// These name only the root or the home directory, which exist, but are not written to open them.
func TestAPathCutToTheRootOrTheHomeDirectoryIsNotLinked(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	assertLinkedTexts(t, map[string][2][]string{
		"// TODO":           {nil, nil},
		"see /. and /, too": {nil, nil},
		"put it in ~/...":   {nil, nil},
		"or in /...":        {nil, nil},
		"~/.":               {nil, nil},
	})
}

// The Japanese is part of the path, as in ~/docs/議事録.md, so the directory before it is not what was written.
func TestAPathCutToADirectoryRightBeforeJapaneseIsNotLinked(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	if err := os.Mkdir(filepath.Join(home, "docs"), 0o755); err != nil {
		t.Fatal(err)
	}
	assertLinkedTexts(t, map[string][2][]string{
		"~/docs/議事録.md": {nil, nil},
		"~/docs/.議事録":   {nil, nil},
		home + "/を開く":   {nil, nil},
	})
}

func TestAPathStartsAfterJapanesePunctuationOrASpaceButNotRightAfterAWord(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", t.TempDir())
	assertLinkedTexts(t, map[string][2][]string{
		"~/仕事" + dir:                   {nil, nil},
		"https://example.com/記事" + dir: {{"https://example.com/"}, {"https://example.com/"}},
		"「" + dir + "」、" + dir + "。":   {{dir, dir}, {"file://" + dir, "file://" + dir}},
		"見て　" + dir:                    {{dir}, {"file://" + dir}},
	})
}

func TestAPathEndingInASlashRightBeforeJapanesePunctuationIsLinkedWithTheSlash(t *testing.T) {
	dir := t.TempDir()
	assertLinkedTexts(t, map[string][2][]string{
		"「" + dir + "/」を見て": {{dir + "/"}, {"file://" + dir + "/"}},
		dir + "/、と":         {{dir + "/"}, {"file://" + dir + "/"}},
	})
}

func assertLinkedTexts(t *testing.T, cases map[string][2][]string) {
	t.Helper()
	for line, want := range cases {
		texts, urls := linkedTexts(line)
		if !slices.Equal(texts, want[0]) || !slices.Equal(urls, want[1]) {
			t.Errorf("%q links %q to %q, want %q to %q", line, texts, urls, want[0], want[1])
		}
	}
}

func TestAPathWithCharactersAURLEscapesLinksToTheEscapedFileURL(t *testing.T) {
	home := t.TempDir()
	file := filepath.Join(home, "a#b%c.md")
	mustWrite(t, file)
	_, urls := linkedTexts(file)
	if want := []string{"file://" + home + "/a%23b%25c.md"}; !slices.Equal(urls, want) {
		t.Errorf("links to %q, want %q", urls, want)
	}
}

func mustWrite(t *testing.T, file string) {
	t.Helper()
	if err := os.WriteFile(file, nil, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestTextTypedElsewhereAfterTypingInAURLIsNotLinkedOnTheTerminal(t *testing.T) {
	s, tty := openTerminal(t, "x\nhttps://example.com/report")
	s.draw()
	// Typing at the end of the URL redraws only its cells, so the frame ends inside the link.
	press(s, tcell.KeyDown, tcell.KeyEnd)
	typeInto(s, "Z")
	s.draw()
	press(s, tcell.KeyUp, tcell.KeyHome)
	typeInto(s, "b")
	s.draw()
	assertLinks(t, tty.printedWithLinks(), map[string]string{"Z": "https://example.com/reportZ", "b": ""})
}

var urlFillingTheLastRow = "https://example.com/" + strings.Repeat("a", 20)

func TestTextTypedAfterTheScreenIsResizedOnAURLFillingTheLastRowIsNotLinkedOnTheTerminal(t *testing.T) {
	s, tty := openTerminal(t, strings.Repeat("\n", 9)+urlFillingTheLastRow)
	s.draw()
	s.handle(tcell.NewEventResize(40, 10))
	typeInto(s, "b")
	s.draw()
	assertLinks(t, tty.printedWithLinks(), map[string]string{"/": urlFillingTheLastRow, "b": ""})
}

func TestTextAroundAURLFillingTheLastRowIsNotLinkedWhenTcellRedrawsByItselfTwice(t *testing.T) {
	s, tty := openTerminal(t, "Q"+strings.Repeat("\n", 9)+urlFillingTheLastRow)
	s.draw()
	// The terminal says its size changed without a change: tcell redraws the whole screen by itself, with no
	// event to the memo.
	tty.sayResized(t)
	tty.sayResized(t)
	typeInto(s, "b")
	s.draw()
	assertLinks(t, tty.printedWithLinks(), map[string]string{"Q": "", "/": urlFillingTheLastRow, "b": ""})
}

func TestAMemoWithoutAURLWritesNoLinkToTheTerminal(t *testing.T) {
	s, tty := openTerminal(t, "no link here")
	s.draw()
	typeInto(s, "b")
	s.draw()
	tty.mu.Lock()
	defer tty.mu.Unlock()
	if strings.Contains(tty.out.String(), "\x1b]8;") {
		t.Errorf("output has a link: %q", tty.out.String())
	}
}

func TestAURLWritesNoLinkToATerminalTcellWritesNoLinksTo(t *testing.T) {
	s, tty := openTerminalOf(t, "linux", "see https://example.com/report")
	s.draw()
	typeInto(s, "b")
	s.draw()
	tty.mu.Lock()
	defer tty.mu.Unlock()
	if strings.Contains(tty.out.String(), "\x1b]8;") {
		t.Errorf("output has a link: %q", tty.out.String())
	}
}

func openTerminal(t *testing.T, text string) (*Screen, *recordingTty) {
	t.Helper()
	return openTerminalOf(t, "xterm-256color", text)
}

func openTerminalOf(t *testing.T, name, text string) (*Screen, *recordingTty) {
	t.Helper()
	store, k := savedMemo(t, text)
	term, tty := newTerminal(t, name)
	s := &Screen{Placement: Popup, Key: k, Store: store}
	if err := s.load(); err != nil {
		t.Fatal(err)
	}
	if err := s.attach(term); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(term.Fini)
	return s, tty
}

// assertLinks checks that each character in want was printed, and every time under the link given for it.
func assertLinks(t *testing.T, chars []printed, want map[string]string) {
	t.Helper()
	seen := map[string]bool{}
	for _, c := range chars {
		url, ok := want[c.text]
		if !ok {
			continue
		}
		seen[c.text] = true
		if c.url != url {
			t.Errorf("%q is printed under the link %q, want %q", c.text, c.url, url)
		}
	}
	for text := range want {
		if !seen[text] {
			t.Errorf("%q is never printed", text)
		}
	}
}

// recordingTty gives the screen what is put on in as its input.
type recordingTty struct {
	mu      sync.Mutex
	out     bytes.Buffer
	in      chan []byte
	unread  []byte
	done    chan struct{}
	once    sync.Once
	resized func()
}

// After a frame's cells, the link closed for them and then the end of synchronized output come in writes of their
// own, so only the end of synchronized output says the frame is done: more output may be the rest of the one before.
func (r *recordingTty) sayResized(t *testing.T) {
	t.Helper()
	r.mu.Lock()
	before, resized := r.framesEnded(), r.resized
	r.mu.Unlock()
	resized()
	deadline := time.Now().Add(time.Second)
	for {
		r.mu.Lock()
		drawn := r.framesEnded() > before
		r.mu.Unlock()
		if drawn {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("tcell never drew the screen again")
		}
		time.Sleep(time.Millisecond)
	}
}

func (r *recordingTty) framesEnded() int {
	return bytes.Count(r.out.Bytes(), []byte("\x1b[?2026l"))
}

func (r *recordingTty) Start() error { return nil }
func (r *recordingTty) Stop() error  { return nil }
func (r *recordingTty) Drain() error {
	r.once.Do(func() { close(r.done) })
	return nil
}
func (r *recordingTty) NotifyResize(resized func()) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.resized = resized
}
func (r *recordingTty) WindowSize() (tcell.WindowSize, error) {
	return tcell.WindowSize{Width: 40, Height: 10}, nil
}

// tcell reads a little at a time, so what does not fit is kept for the next read.
func (r *recordingTty) Read(b []byte) (int, error) {
	if len(r.unread) == 0 {
		select {
		case r.unread = <-r.in:
		case <-r.done:
			return 0, io.EOF
		}
	}
	n := copy(b, r.unread)
	r.unread = r.unread[n:]
	return n, nil
}
func (r *recordingTty) Write(b []byte) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.out.Write(b)
}
func (r *recordingTty) Close() error { return r.Drain() }

type printed struct{ text, url string }

func (r *recordingTty) printedWithLinks() []printed {
	r.mu.Lock()
	out := r.out.String()
	r.mu.Unlock()
	var chars []printed
	url := ""
	for len(out) > 0 {
		switch {
		case strings.HasPrefix(out, "\x1b]"):
			end := strings.Index(out, "\x1b\\")
			if end < 0 {
				return chars
			}
			if osc := out[2:end]; strings.HasPrefix(osc, "8;") {
				url = osc[strings.Index(osc[2:], ";")+3:]
			}
			out = out[end+2:]
		case strings.HasPrefix(out, "\x1b["):
			end := strings.IndexFunc(out[2:], func(r rune) bool { return r >= '@' && r <= '~' })
			if end < 0 {
				return chars
			}
			out = out[2+end+1:]
		case strings.HasPrefix(out, "\x1b("), strings.HasPrefix(out, "\x1b)"):
			out = out[min(3, len(out)):]
		case out[0] == '\x1b':
			out = out[min(2, len(out)):]
		default:
			r, size := utf8.DecodeRuneInString(out)
			if r >= ' ' {
				chars = append(chars, printed{text: out[:size], url: url})
			}
			out = out[size:]
		}
	}
	return chars
}
