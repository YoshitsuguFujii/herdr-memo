// Package ui is the memo screen that runs inside the memo pane or the popup.
package ui

import (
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
	// CloseKeys recognizes the keys that close the popup; Herdr passes them to the popup instead of acting on them.
	CloseKeys *keys.Matcher

	buf     *editor.Buffer
	saver   *saver
	screen  tcell.Screen
	top     int
	pasting bool
	// pasted collects a bracketed paste, inserted and saved once when it ends.
	pasted strings.Builder
	areaW  int
	rectW  int
	// beside is the split between the memo and its left neighbor when the width was last read.
	beside   herdr.Split
	quitting bool
	// notice is shown on the bottom row until the next key.
	notice string
}

func (s *Screen) Run() error {
	if err := s.load(); err != nil {
		return err
	}
	defer s.persist()
	if s.Placement == Docked {
		// Sizing before the first output makes Herdr draw the neighbor once, at its final width.
		// Drawing first would resize the neighbor twice: to half the width and then to the final width.
		s.fitWidth(s.Store.LoadState(s.Key).Cols)
	}
	screen, err := tcell.NewScreen()
	if err != nil {
		return err
	}
	if err := s.attach(screen); err != nil {
		return err
	}
	defer s.screen.Fini()
	return s.loop()
}

func (s *Screen) load() error {
	body, err := s.Store.Load(s.Key)
	if err != nil {
		return err
	}
	s.buf = editor.NewBuffer(body)
	s.saver = newSaver(s.Store, s.Key, body)
	return nil
}

func (s *Screen) attach(screen tcell.Screen) error {
	if err := screen.Init(); err != nil {
		return err
	}
	s.screen = screen
	s.screen.EnablePaste()
	return nil
}

func (s *Screen) loop() error {
	hangup := make(chan os.Signal, 1)
	signal.Notify(hangup, syscall.SIGHUP, syscall.SIGTERM)
	events := make(chan tcell.Event, 16)
	go s.screen.ChannelEvents(events, nil)
	reload := time.NewTicker(time.Second)
	defer reload.Stop()

	s.draw()
	for !s.quitting {
		select {
		case <-hangup:
			return nil
		case ev := <-events:
			s.handle(ev)
		case <-s.saver.News():
			s.sync()
		case <-reload.C:
			s.saver.Retry()
			if body, changed := s.saver.Reload(); changed {
				s.buf.SetText(body)
			}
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
	case *tcell.EventPaste:
		s.pasting = ev.Start()
		if !s.pasting && s.pasted.Len() > 0 {
			s.buf.Insert(s.pasted.String())
			s.saver.Save(s.buf.String())
		}
		s.pasted.Reset()
	case *tcell.EventKey:
		s.notice = ""
		if s.pasting {
			s.collect(ev)
			return
		}
		if s.CloseKeys != nil {
			switch s.CloseKeys.Feed(keys.FromEvent(ev)) {
			case keys.Matched:
				s.finishEditing()
				return
			case keys.Partial:
				return
			}
		}
		if ev.Key() == tcell.KeyEscape {
			s.finishEditing()
			return
		}
		if s.edit(ev) {
			s.saver.Save(s.buf.String())
		}
	}
}

func (s *Screen) collect(ev *tcell.EventKey) {
	switch ev.Key() {
	case tcell.KeyRune:
		s.pasted.WriteRune(ev.Rune())
	case tcell.KeyEnter, tcell.KeyLF:
		s.pasted.WriteByte('\n')
	case tcell.KeyTab:
		s.pasted.WriteByte('\t')
	}
}

func (s *Screen) edit(ev *tcell.EventKey) bool {
	w, h := s.screen.Size()
	switch ev.Key() {
	case tcell.KeyRune:
		s.buf.Insert(string(ev.Rune()))
		return true
	case tcell.KeyEnter:
		s.buf.Insert("\n")
		return true
	case tcell.KeyTab:
		s.buf.Insert("  ")
		return true
	case tcell.KeyBackspace, tcell.KeyBackspace2:
		s.buf.Backspace()
		return true
	case tcell.KeyDelete, tcell.KeyCtrlD:
		s.buf.Delete()
		return true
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
	return false
}

// sync takes in what the background write reported: a change made outside is merged into the text
// being edited and saved with it.
func (s *Screen) sync() {
	if s.saver.Deleted() {
		s.notice = "Deleted outside; typing saves it again"
	}
	base, theirs, ok := s.saver.Outside()
	if !ok {
		return
	}
	merged, clean := merge(base, s.buf.String(), theirs)
	s.buf.SetText(merged)
	s.saver.Resolve(theirs, merged)
	if !clean {
		s.notice = "Changed outside while you typed; both versions are kept"
	}
}

// persist writes what is typed before the screen goes away. A change made outside at that moment
// is merged first; the bound only stops a file that keeps changing from holding the exit up.
func (s *Screen) persist() {
	for range 3 {
		s.saver.Flush()
		if _, _, ok := s.saver.Outside(); !ok {
			return
		}
		s.sync()
	}
}

func (s *Screen) finishEditing() {
	s.persist()
	if s.Placement == Popup {
		s.quitting = true
		return
	}
	if back := s.Store.LoadState(s.Key).ReturnPane; back != "" && s.Client.FocusPane(back) == nil {
		return
	}
	_ = s.Client.FocusDirection(s.PaneID, "left")
}

func (s *Screen) fitWidth(remembered int) {
	lay, err := dock.SizePane(s.Client, s.HerdrBin, s.PaneID, dock.Cols(remembered)+dock.Chrome)
	if err != nil {
		return
	}
	s.note(lay)
}

// followResize tells apart a window resize, which keeps the remembered width, from the user
// resizing the memo, whose new width becomes the remembered one. Closing or splitting the left
// neighbor also changes the memo's width, so only a change against the same neighbor counts.
func (s *Screen) followResize() {
	lay, err := s.Client.Layout(s.PaneID)
	if err != nil {
		return
	}
	rect, _ := lay.PaneRect(s.PaneID)
	switch before := s.beside; {
	case lay.Area.Width != s.areaW:
		s.fitWidth(s.Store.LoadState(s.Key).Cols)
	case rect.Width != s.rectW:
		s.note(lay)
		cols, _ := s.screen.Size()
		if before.ID != "" && s.beside.ID == before.ID && s.beside.Rect == before.Rect && dock.Fits(s.beside.Rect.Width, cols) {
			_ = s.Store.UpdateExistingState(s.Key, func(st *memo.TabState) { st.Cols = cols })
		}
	}
}

func (s *Screen) note(lay herdr.Layout) {
	rect, _ := lay.PaneRect(s.PaneID)
	s.beside, _, _ = dock.SplitBeside(lay, s.PaneID)
	s.areaW, s.rectW = lay.Area.Width, rect.Width
}

var (
	plain   = tcell.StyleDefault
	heading = tcell.StyleDefault.Bold(true)
	done    = tcell.StyleDefault.Dim(true)
	warning = tcell.StyleDefault.Reverse(true)
)

func (s *Screen) draw() {
	s.screen.Clear()
	w, h := s.screen.Size()
	if status := s.status(); status != "" && h > 1 {
		h--
		x := 0
		for _, c := range editor.NewBuffer(status).Line(0) {
			s.screen.Put(x, h, editor.Printable(c.Text), warning)
			x += c.Width
		}
	}
	rows := s.buf.Rows(w)
	cursorRow, cursorX := s.buf.Screen(w)
	s.top = scrollTop(s.top, cursorRow, h)
	for y := 0; y < h && s.top+y < len(rows); y++ {
		r := rows[s.top+y]
		line := s.buf.Line(r.Line)
		style := lineStyle(line)
		x := 0
		for _, c := range line[r.Start:r.End] {
			text := editor.Printable(c.Text)
			if c.Text == "\t" {
				text = " "
			}
			s.screen.Put(x, y, text, style)
			x += c.Width
		}
	}
	// The terminal's own cursor, not a drawn one: the IME shows its composition window at it.
	s.screen.ShowCursor(cursorX, cursorRow-s.top)
	s.screen.Show()
}

func (s *Screen) status() string {
	if err := s.saver.Failed(); err != nil {
		return "Not saved: " + err.Error()
	}
	return s.notice
}

func scrollTop(top, cursorRow, height int) int {
	if cursorRow < top {
		return cursorRow
	}
	if cursorRow >= top+height {
		return cursorRow - height + 1
	}
	return top
}

func lineStyle(line []editor.Cluster) tcell.Style {
	var sb strings.Builder
	for i := 0; i < len(line) && i < 6; i++ {
		sb.WriteString(line[i].Text)
	}
	head := strings.TrimLeft(sb.String(), " ")
	switch {
	case strings.HasPrefix(head, "#"):
		return heading
	case strings.HasPrefix(head, "- [x]"), strings.HasPrefix(head, "- [X]"):
		return done
	}
	return plain
}
