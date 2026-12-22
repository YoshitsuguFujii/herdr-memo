// Package ui is the memo screen that runs inside the memo pane or the popup.
package ui

import (
	"errors"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/gdamore/tcell/v2"

	"herdr-memo/internal/dock"
	"herdr-memo/internal/editor"
	"herdr-memo/internal/herdr"
	"herdr-memo/internal/keys"
	"herdr-memo/internal/memo"
)

type Placement int

const (
	Docked Placement = iota
	Popup
)

type Screen struct {
	Placement Placement
	Key       memo.Key
	Store     memo.Store
	Client    herdr.Client
	HerdrBin  string
	// PaneID is the memo pane's own id; popups have none.
	PaneID string
	// PopupKeys recognizes the keys bound to herdr-memo; Herdr passes them to the popup instead of acting on them.
	PopupKeys *keys.Matcher
	// Vim reads keys as vim does; nil edits the memo without modes.
	Vim *editor.Vim
	// CloseTabWhenOnlyMemoLeft reads the setting that closes the tab, and deletes its memo, once the user's
	// last pane in it closes. nil is off.
	CloseTabWhenOnlyMemoLeft func() bool

	buf     *editor.Buffer
	saver   *saver
	screen  tcell.Screen
	top     int
	pasting bool
	// pasted collects a bracketed paste, inserted and saved once when it ends.
	pasted    strings.Builder
	pasteSeen time.Time
	areaW     int
	rectW     int
	// beside is the split between the memo and its left neighbor when the width was last read.
	beside herdr.Split
	// alone is whether the memo pane was the only pane of its tab when the panes were last read; before
	// closing the tab, also whether that tab is the memo's.
	alone bool
	// others are the other panes of the tab the memo pane was in when its panes were last read. A failed
	// read leaves none, so the tab closes only right after a read that saw the pane that went.
	others []string
	// held are keys held back as the start of a binding.
	held     []*tcell.EventKey
	quitting bool
	// notice is shown on the bottom row until the next key.
	notice string
	// The lines from outsideChangeFrom to before outsideChangeTo are drawn apart while the memo is still
	// outsideChangeText, until outsideChangeShownUntil.
	outsideChangeFrom, outsideChangeTo int
	outsideChangeText                  string
	outsideChangeShownUntil            time.Time
	// closeAgain is set by a close refused because the memo could not be saved, until the text changes.
	closeAgain bool
	// keptCopy is the last copy of an unsaved memo, so the same text is not copied twice.
	keptCopy struct{ text, path string }
	// closeButton is the columns of the top row the close button was last drawn on.
	closeButton span
	// closeClicked is when the close button was clicked once; zero while it waits for a first click.
	closeClicked time.Time
}

// span is the columns from and up to, not including, to.
type span struct{ from, to int }

const (
	// secondClickWait is how long the close button waits for the click that closes the tab.
	secondClickWait = 3 * time.Second
	// doubleClickTime is how long the close button ignores clicks after the first, so that a double click
	// does not close the tab before the button has asked.
	doubleClickTime = 500 * time.Millisecond
)

func (s *Screen) Run() error {
	if err := s.load(); err != nil {
		return err
	}
	if s.Placement == Docked {
		// Sizing before the first output makes Herdr draw the neighbor once, at its final width.
		// Drawing first would resize the neighbor twice: to half the width and then to the final width.
		s.fitFirstWidth(s.Store.LoadState(s.Key).Cols)
	}
	tty, err := tcell.NewDevTty()
	if err != nil {
		return err
	}
	screen, err := newLinkClosingScreen(tty, nil)
	if err != nil {
		return err
	}
	return s.show(screen)
}

// The save comes before the terminal is restored, which can fail or hang once the terminal is gone.
// The signals stay caught until the save is done, so another one cannot cut it short. One that came
// during the save ends the process right after it; one after the save ends a teardown that hangs.
func (s *Screen) show(screen tcell.Screen) (err error) {
	go s.saver.run()
	hangup := make(chan os.Signal, 1)
	signal.Notify(hangup, syscall.SIGHUP, syscall.SIGTERM)
	defer func() {
		err = errors.Join(err, s.saveBeforeExit())
		signal.Stop(hangup)
		select {
		case <-hangup:
			return
		default:
		}
		if s.screen != nil {
			s.screen.Fini()
		}
	}()
	if err := s.attach(screen); err != nil {
		return err
	}
	return s.loop(hangup)
}

func (s *Screen) load() error {
	body, err := s.Store.Load(s.Key)
	if err != nil {
		return err
	}
	s.buf = editor.NewBuffer(body)
	s.buf.ClipEnd = memo.PinEnd
	s.saver = newSaver(s.Store, s.Key, body)
	return nil
}

func (s *Screen) attach(screen tcell.Screen) error {
	if err := screen.Init(); err != nil {
		return err
	}
	s.screen = screen
	s.screen.EnablePaste()
	s.screen.EnableMouse(tcell.MouseButtonEvents)
	if s.Vim != nil {
		s.screen.EnableFocus()
		// OSC 52, which the terminal passes to the system clipboard.
		s.Vim.Copy = func(text string) { screen.SetClipboard([]byte(text)) }
	}
	return nil
}

func (s *Screen) loop(hangup <-chan os.Signal) error {
	events := make(chan tcell.Event, 16)
	go s.screen.ChannelEvents(events, nil)
	poll := time.NewTicker(time.Second)
	defer poll.Stop()

	s.draw()
	for !s.quitting {
		select {
		case <-hangup:
			return nil
		case ev, ok := <-events:
			if !ok {
				return nil
			}
			s.handle(ev)
		case <-s.saver.News():
			s.sync()
		case now := <-poll.C:
			s.tick(now)
		}
		if !s.quitting && !s.pasting {
			s.draw()
		}
	}
	return nil
}

func (s *Screen) handle(ev tcell.Event) {
	switch ev := ev.(type) {
	case *tcell.EventResize:
		s.screen.Sync()
		if s.Placement == Docked {
			s.followResize()
		}
	case *tcell.EventError:
		s.quitting = true
	case *tcell.EventFocus:
		// Herdr also reports a focus when the terminal window itself comes back, which starts normal mode
		// as well.
		if ev.Focused && s.Vim != nil {
			before := s.buf.String()
			s.Vim.Reset(s.buf)
			s.saveIfChanged(before)
		}
	case *tcell.EventMouse:
		if !s.pasting {
			s.mouse(ev)
		}
	case *tcell.EventPaste:
		s.endPaste()
		s.pasting, s.pasteSeen = ev.Start(), ev.When()
	case *tcell.EventKey:
		s.notice, s.closeClicked = "", time.Time{}
		if s.pasting {
			s.pasteSeen = ev.When()
			s.collect(ev)
			return
		}
		// Split before the popup's keys are matched, so that the toggle key typed right after Esc closes
		// the popup. A key with Alt that a binding takes is that binding's.
		if s.escTyped(ev) && (s.PopupKeys == nil || !s.PopupKeys.Takes(keys.FromEvent(ev))) {
			if s.pressKey(tcell.NewEventKey(tcell.KeyEscape, 0, tcell.ModNone)) {
				return
			}
			ev = withoutAlt(ev)
		}
		s.pressKey(ev)
	}
}

// pressKey reports whether the key left the memo.
func (s *Screen) pressKey(ev *tcell.EventKey) bool {
	if s.PopupKeys != nil {
		m := s.PopupKeys.Feed(keys.FromEvent(ev))
		if m.Release {
			held := s.held
			s.held = nil
			for _, k := range held {
				if s.editKey(k) {
					return true
				}
			}
		}
		switch m.Result {
		case keys.Partial:
			s.held = append(s.held, ev)
			return false
		case keys.Matched:
			s.held = nil
			// The memo is shown already.
			return m.Action != dock.ActionID(dock.Show) && s.finishEditing()
		}
	}
	return s.editKey(ev)
}

// The terminal reports Esc with a key typed right after it as that key with Alt; Enter comes as Ctrl+M,
// which, like Enter, does nothing in normal mode.
func (s *Screen) escTyped(ev *tcell.EventKey) bool {
	return s.Vim != nil && ev.Modifiers()&tcell.ModAlt != 0
}

func withoutAlt(ev *tcell.EventKey) *tcell.EventKey {
	return tcell.NewEventKey(ev.Key(), ev.Rune(), ev.Modifiers()&^tcell.ModAlt)
}

// editKey reports whether the key left the memo. A key after the Esc that leaves the memo has no pane to
// go to, and is dropped.
func (s *Screen) editKey(ev *tcell.EventKey) bool {
	defer s.saveIfChanged(s.buf.String())
	if s.escTyped(ev) {
		if s.escape() {
			return true
		}
		ev = withoutAlt(ev)
	}
	if ev.Key() == tcell.KeyEscape {
		return s.escape()
	}
	s.typeKey(ev)
	return s.runCommandLine()
}

// The memo is saved as it is typed, so the commands that write it only quit.
func (s *Screen) runCommandLine() (left bool) {
	if s.Vim == nil {
		return false
	}
	switch line := s.Vim.TakeCommandLine(); line {
	case "", "w", "w!":
	case "q", "quit", "wq", "x", "qa", "qall", "wqa", "wqall", "xa", "xall",
		"q!", "quit!", "wq!", "x!", "qa!", "qall!", "wqa!", "wqall!", "xa!", "xall!":
		if s.Placement != Docked {
			return s.finishEditing()
		}
		inMemoTab, err := s.readTab()
		if err != nil {
			s.notice = cause(err) + "; could not read the tab's panes"
			return false
		}
		bang := strings.HasSuffix(line, "!")
		if !s.alone {
			// Only in its own tab: a memo pane moved to another tab may be the last pane there, and closing it
			// would close that tab.
			if bang && inMemoTab {
				return s.hideMemo()
			}
			return s.finishEditing()
		}
		if bang {
			s.closeTab()
			return false
		}
		// Closing the tab deletes the memo, so :q only says how, as vim keeps a changed buffer open on :q.
		s.notice = "Closing this tab deletes the memo. :q! closes it"
	default:
		s.notice = "Not an editor command: " + line
	}
	return false
}

func (s *Screen) saveIfChanged(before string) {
	if text := s.buf.String(); text != before {
		s.closeAgain = false
		s.saver.Save(text)
	}
}

func (s *Screen) escape() (left bool) {
	if s.Vim != nil && !s.Vim.Escape(s.buf) {
		return false
	}
	return s.finishEditing()
}

func (s *Screen) typeKey(ev *tcell.EventKey) {
	k, ok := editorKey(ev)
	_, prompting := s.prompt()
	commands := s.Vim != nil && !prompting && s.Vim.Mode() != editor.Insert
	if commands && ev.Key() == tcell.KeyCtrlA {
		k, ok = editor.CtrlA, true
	}
	switch {
	case prompting && !ok:
	case commands && (ev.Key() == tcell.KeyCtrlD || ev.Key() == tcell.KeyCtrlU):
		s.moveCursor(func() { s.halfPage(ev.Key() == tcell.KeyCtrlD) })
	case ok && s.Vim != nil:
		w, _ := s.screen.Size()
		s.Vim.Key(s.buf, k, w)
		if m := s.Vim.Message(); m != "" {
			s.notice = m
		}
	case ok:
		s.buf.Type(k)
	default:
		s.moveCursor(func() { s.move(ev) })
	}
}

func (s *Screen) moveCursor(move func()) {
	was := s.buf.Cursor()
	move()
	if s.Vim != nil {
		s.Vim.Moved(s.buf, was)
	}
}

// editorKey is the key as the editor takes it: a character, or the control character of a key it acts on.
func editorKey(ev *tcell.EventKey) (rune, bool) {
	switch ev.Key() {
	case tcell.KeyRune:
		return ev.Rune(), true
	case tcell.KeyEnter:
		return editor.Enter, true
	case tcell.KeyTab:
		return editor.Tab, true
	case tcell.KeyBackspace, tcell.KeyBackspace2:
		return editor.Backspace, true
	case tcell.KeyDelete, tcell.KeyCtrlD:
		return editor.Delete, true
	case tcell.KeyCtrlR:
		return editor.CtrlR, true
	case tcell.KeyCtrlX:
		return editor.CtrlX, true
	case tcell.KeyCtrlV:
		return editor.CtrlV, true
	case tcell.KeyCtrlC:
		return editor.CtrlC, true
	}
	return 0, false
}

func NewPopupKeys(configPath string) *keys.Matcher {
	return keys.NewMatcher(keys.Bindings(configPath, dock.ActionID(dock.Toggle), dock.ActionID(dock.Popup),
		dock.ActionID(dock.Hide), dock.ActionID(dock.Edit), dock.ActionID(dock.Show)))
}

// tick retries a failed save, and ends a paste whose end never arrived once its input has stopped,
// so the screen does not keep collecting keys as pasted text.
func (s *Screen) tick(now time.Time) {
	s.saver.Poll()
	if !s.closeClicked.IsZero() && now.Sub(s.closeClicked) >= secondClickWait {
		s.closeClicked = time.Time{}
	}
	if s.pasting && now.Sub(s.pasteSeen) >= time.Second {
		s.endPaste()
	}
	if s.Placement == Docked && s.closingTabIsOn() {
		s.watchPanes()
	}
}

func (s *Screen) endPaste() {
	s.pasting = false
	if s.pasted.Len() > 0 {
		before := s.buf.String()
		text := strings.ReplaceAll(strings.ReplaceAll(s.pasted.String(), "\r\n", "\n"), "\r", "\n")
		if s.Vim != nil {
			s.Vim.Paste(s.buf, text)
		} else {
			s.buf.Insert(text)
		}
		s.saveIfChanged(before)
	}
	s.pasted.Reset()
}

func (s *Screen) collect(ev *tcell.EventKey) {
	switch ev.Key() {
	case tcell.KeyRune:
		s.pasted.WriteRune(ev.Rune())
	case tcell.KeyEnter:
		s.pasted.WriteByte('\r')
	// tcell gives a line feed sent as a byte as Ctrl-J, and only one sent as a key code as KeyLF.
	case tcell.KeyCtrlJ, tcell.KeyLF:
		s.pasted.WriteByte('\n')
	case tcell.KeyTab:
		s.pasted.WriteByte('\t')
	}
}

func (s *Screen) move(ev *tcell.EventKey) {
	w, h := s.screen.Size()
	switch ev.Key() {
	case tcell.KeyLeft, tcell.KeyCtrlB:
		s.buf.Left()
	case tcell.KeyRight, tcell.KeyCtrlF:
		s.buf.Right()
	case tcell.KeyUp, tcell.KeyCtrlP:
		s.buf.Up(w)
	case tcell.KeyDown, tcell.KeyCtrlN:
		s.buf.Down(w)
	case tcell.KeyHome, tcell.KeyCtrlA:
		s.buf.LineStart()
	case tcell.KeyEnd, tcell.KeyCtrlE:
		s.buf.LineEnd()
	case tcell.KeyPgUp:
		for i := 0; i < h-1; i++ {
			s.buf.Up(w)
		}
	case tcell.KeyPgDn:
		for i := 0; i < h-1; i++ {
			s.buf.Down(w)
		}
	}
}

func (s *Screen) mouse(ev *tcell.EventMouse) {
	if _, prompting := s.prompt(); prompting {
		return
	}
	x, y := ev.Position()
	switch b := ev.Buttons(); {
	case b&tcell.WheelUp != 0:
		s.moveCursor(func() { s.scroll(-wheelRows) })
	case b&tcell.WheelDown != 0:
		s.moveCursor(func() { s.scroll(wheelRows) })
	case b&tcell.Button1 != 0 && y == 0 && x >= s.closeButton.from && x < s.closeButton.to:
		s.clickClose(ev.When())
	case b&tcell.Button1 != 0 && y < s.textHeight():
		s.closeClicked = time.Time{}
		w, _ := s.screen.Size()
		// So that gv takes up the selection the click ended, not one stretched to the click.
		if s.Vim != nil {
			s.Vim.Clicked(s.buf)
		}
		s.moveCursor(func() { s.buf.MoveTo(w, s.top+y, x) })
	}
}

// Closing the tab deletes the memo, so the first click only asks for a second one.
func (s *Screen) clickClose(at time.Time) {
	switch {
	case s.closeClicked.IsZero():
		s.closeClicked = at
	case at.Sub(s.closeClicked) >= doubleClickTime:
		s.closeClicked = time.Time{}
		s.closeTab()
	}
}

func (s *Screen) closeTab() {
	s.saver.Flush()
	switch _, err := s.readTab(); {
	case err != nil:
		s.notice = cause(err) + "; could not close the tab"
	case !s.alone:
		s.notice = "Not closing the tab: another pane is in it, or the memo pane moved to another tab"
	default:
		s.closeTabNow()
	}
}

// Nobody asked for this close, so a tab with another pane in it, or one whose panes cannot be read, says
// nothing.
func (s *Screen) closeLoneTab() (closed bool) {
	s.saver.Flush()
	if _, err := s.readTab(); err != nil || !s.alone {
		return false
	}
	return s.closeTabNow()
}

func (s *Screen) closeTabNow() (closed bool) {
	if err := s.Client.CloseTab(s.Key.TabID); err != nil {
		s.notice = cause(err) + "; could not close the tab"
		return false
	}
	return true
}

func (s *Screen) hideMemo() (left bool) {
	s.saver.Flush()
	if s.refuseFirstCloseWhileUnsaved() {
		return false
	}
	var closed bool
	err := s.Store.OneAtATime(s.Key.Instance, func() (err error) {
		closed, err = s.closeOwnPane()
		return err
	})
	switch {
	case err != nil:
		s.notice = cause(err) + "; could not hide the memo"
	case !closed:
		s.notice = "Not hiding the memo: it is the last pane of its tab, or it moved to another tab"
	default:
		s.quitting = true
	}
	return s.quitting
}

// Herdr ends this program as it closes the pane, so all is done before the close. The panes are read last,
// right before the close: the user's last pane may close while :q! waits for herdr-memo to finish with a
// memo in another tab, since it works on one memo at a time, or while the copy and the state are written.
func (s *Screen) closeOwnPane() (closed bool, err error) {
	if s.saver.Failed() != nil {
		if _, err := s.keepCopy(); err != nil {
			return false, err
		}
	}
	saved := s.Store.LoadState(s.Key)
	named := saved.PaneID == s.PaneID
	if named {
		if err := s.Store.UpdateExistingState(s.Key, func(st *memo.TabState) { st.PaneID, st.ReturnPane = "", "" }); err != nil {
			return false, err
		}
	}
	inMemoTab, err := s.readTab()
	if err == nil && inMemoTab && !s.alone {
		if err = s.Client.ClosePluginPane(s.PaneID); err == nil {
			return true, nil
		}
	}
	if !named {
		return false, err
	}
	if restoreErr := s.Store.UpdateExistingState(s.Key, func(st *memo.TabState) {
		st.PaneID, st.ReturnPane = saved.PaneID, saved.ReturnPane
	}); restoreErr != nil {
		return false, restoreErr
	}
	return false, err
}

// wheelRows is how far one turn of the wheel scrolls, as in vim.
const wheelRows = 3

// scroll moves the text by rows, down for more than 0, and moves the cursor only as far as it takes to stay
// on the screen.
func (s *Screen) scroll(rows int) {
	w, _ := s.screen.Size()
	h := s.textHeight()
	if h <= 0 {
		return
	}
	s.moveTop(rows)
	for {
		row, _ := s.buf.Screen(w)
		was := s.buf.Cursor()
		switch {
		case row < s.top:
			s.buf.Down(w)
		case row >= s.top+h:
			s.buf.Up(w)
		}
		if s.buf.Cursor() == was {
			break
		}
	}
}

func (s *Screen) halfPage(down bool) {
	w, _ := s.screen.Size()
	n := max(s.textHeight()/2, 1)
	step, by := s.buf.Up, -n
	if down {
		step, by = s.buf.Down, n
	}
	s.moveTop(by)
	for range n {
		step(w)
	}
}

// moveTop moves the top row of the screen by rows, no further than the first row or the last screenful.
func (s *Screen) moveTop(rows int) {
	w, _ := s.screen.Size()
	s.top = min(max(s.top+rows, 0), max(len(s.buf.Rows(w))-s.textHeight(), 0))
}

const outsideChangeShownFor = 3 * time.Second

// changedLines are the lines of to, from start to before end, between the lines it shares with from at
// its start and at its end.
func changedLines(from, to string) (start, end int) {
	a, b := strings.Split(from, "\n"), strings.Split(to, "\n")
	for start < len(a) && start < len(b) && a[start] == b[start] {
		start++
	}
	same := 0
	for same < len(a)-start && same < len(b)-start && a[len(a)-1-same] == b[len(b)-1-same] {
		same++
	}
	return start, len(b) - same
}

// A change from outside while keys are being typed is merged with the typed text by the next save.
func (s *Screen) sync() {
	u, ok := s.saver.Take()
	if !ok {
		return
	}
	if u.notice != "" {
		s.notice = u.notice
	}
	if u.to == nil || s.buf.String() != u.from {
		return
	}
	s.saver.Adopt(u.from, *u.to)
	if *u.to == u.from {
		return
	}
	s.outsideChangeFrom, s.outsideChangeTo = changedLines(u.from, *u.to)
	s.outsideChangeText, s.outsideChangeShownUntil = *u.to, time.Now().Add(outsideChangeShownFor)
	if s.Vim != nil {
		s.Vim.ReplaceFromOutside(s.buf, *u.to)
		return
	}
	s.buf.SetText(*u.to)
}

func (s *Screen) saveBeforeExit() error {
	s.endPaste()
	s.saver.Flush()
	err := s.saver.Failed()
	if err == nil {
		return nil
	}
	path, copyErr := s.keepCopy()
	if copyErr != nil {
		return fmt.Errorf("memo not saved: %w; no copy either: %v; the text was:\n%s", err, copyErr, printableLines(s.buf.String()))
	}
	return fmt.Errorf("memo not saved: %w; the text is in %s", err, path)
}

func (s *Screen) keepCopy() (path string, err error) {
	text := s.buf.String()
	if s.keptCopy.path != "" && s.keptCopy.text == text {
		if _, err := os.Stat(s.keptCopy.path); err == nil {
			return s.keptCopy.path, nil
		}
	}
	if path, err = s.Store.Rescue(s.Key, text); err == nil {
		s.keptCopy.text, s.keptCopy.path = text, path
	}
	return path, err
}

func (s *Screen) finishEditing() (left bool) {
	s.saver.Flush()
	if s.Placement == Popup {
		if s.refuseFirstCloseWhileUnsaved() {
			return false
		}
		s.quitting = true
		return true
	}
	if err := dock.ReturnFocus(s.Client, s.Key.TabID, s.PaneID, s.Store.LoadState(s.Key).ReturnPane); err != nil {
		s.notice = cause(err) + "; could not leave the memo"
		return false
	}
	return true
}

func (s *Screen) refuseFirstCloseWhileUnsaved() bool {
	if s.saver.Failed() == nil || s.closeAgain {
		return false
	}
	s.notice, s.closeAgain = "Close again to keep a copy beside the memo", true
	return true
}

// cause is the innermost error: the outer ones only name the request, and would push the reason past
// the edge of a narrow memo pane.
func cause(err error) string {
	for inner := errors.Unwrap(err); inner != nil; inner = errors.Unwrap(err) {
		err = inner
	}
	return err.Error()
}

// readTab reads the panes again before closing the memo pane or the tab, and says whether the memo pane is
// still in its own tab: a pane split off since the last resize would close with the tab, and a memo pane
// moved to another tab would close that tab instead.
func (s *Screen) readTab() (inMemoTab bool, err error) {
	pane, found, err := s.Client.Pane(s.PaneID)
	if err != nil {
		return false, err
	}
	lay, err := s.Client.Layout(s.PaneID)
	if err != nil {
		return false, err
	}
	inMemoTab = found && pane.TabID == s.Key.TabID
	s.alone = inMemoTab && len(lay.Panes) == 1
	return inMemoTab, nil
}

func (s *Screen) fitFirstWidth(remembered int) {
	s.others = s.otherPanes(s.fitWidth(remembered))
}

func (s *Screen) fitWidth(remembered int) herdr.Layout {
	lay, err := dock.SizePane(s.Client, s.HerdrBin, s.PaneID, dock.Cols(remembered)+dock.Chrome)
	s.alone = len(lay.Panes) == 1
	if err == nil {
		s.rememberLayout(lay)
	}
	return lay
}

// followResize tells apart a window resize, which keeps the remembered width, from the user
// resizing the memo, whose new width becomes the remembered one. Closing or splitting the left
// neighbor also changes the memo's width, so only a change against the same neighbor counts.
func (s *Screen) followResize() {
	lay, err := s.Client.Layout(s.PaneID)
	if err != nil {
		s.others = nil
		return
	}
	if s.followPanes(lay, s.closingTabIsOn()) {
		return
	}
	rect, _ := lay.PaneRect(s.PaneID)
	switch before := s.beside; {
	case lay.Area.Width != s.areaW:
		s.fitWidth(s.Store.LoadState(s.Key).Cols)
	case rect.Width != s.rectW:
		s.rememberLayout(lay)
		cols, _ := s.screen.Size()
		if before.ID != "" && s.beside.ID == before.ID && s.beside.Rect == before.Rect && dock.Fits(s.beside.Rect.Width, cols) {
			_ = s.Store.UpdateExistingState(s.Key, func(st *memo.TabState) { st.Cols = cols })
		}
	}
}

// Splitting a pane or closing one of several leaves the memo pane's size as it was, so no resize tells the
// memo of them.
func (s *Screen) watchPanes() {
	lay, err := s.Client.Layout(s.PaneID)
	if err != nil {
		s.others = nil
		return
	}
	s.followPanes(lay, true)
}

func (s *Screen) followPanes(lay herdr.Layout, closing bool) (closedTab bool) {
	before := s.others
	s.others = s.otherPanes(lay)
	s.alone = len(lay.Panes) == 1
	return closing && s.lastOtherPaneClosed(before, lay) && s.closeLoneTab()
}

func (s *Screen) closingTabIsOn() bool {
	return s.CloseTabWhenOnlyMemoLeft != nil && s.CloseTabWhenOnlyMemoLeft()
}

// A pane moved to another tab is not closed: the user may bring it back. Herdr still answers a moved pane by
// the id it had, even once it is in another workspace and has a new one.
func (s *Screen) lastOtherPaneClosed(before []string, lay herdr.Layout) bool {
	if len(lay.Panes) != 1 || len(before) == 0 {
		return false
	}
	for _, id := range before {
		if _, found, err := s.Client.Pane(id); err != nil || found {
			return false
		}
	}
	return true
}

func (s *Screen) otherPanes(lay herdr.Layout) []string {
	var ids []string
	for _, p := range lay.Panes {
		if p.PaneID != s.PaneID {
			ids = append(ids, p.PaneID)
		}
	}
	return ids
}

func (s *Screen) rememberLayout(lay herdr.Layout) {
	rect, _ := lay.PaneRect(s.PaneID)
	s.beside, _, _ = dock.SplitBeside(lay, s.PaneID)
	s.areaW, s.rectW = lay.Area.Width, rect.Width
}

func printableLines(text string) string {
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		lines[i] = editor.Printable(line)
	}
	return strings.Join(lines, "\n")
}
