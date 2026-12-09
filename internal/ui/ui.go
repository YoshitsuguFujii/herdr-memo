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

// Placement is where the memo screen runs.
type Placement int

const (
	Docked Placement = iota
	Popup
)

// Screen shows one tab's memo.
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

	buf      *editor.Buffer
	saver    *saver
	screen   tcell.Screen
	top      int
	pasting  bool
	areaW    int
	rectW    int
	quitting bool
}

// Run sizes the memo pane, shows the memo and returns when the pane or popup closes.
func (s *Screen) Run() error {
	body, err := s.Store.Load(s.Key)
	if err != nil {
		return err
	}
	s.buf = editor.NewBuffer(body)
	s.saver = newSaver(s.Store, s.Key, body)
	defer s.saver.Flush()
	if s.Placement == Docked {
		// Sizing before the first output makes Herdr draw the neighbor once, at its final width.
		// Drawing first would resize the neighbor twice: to half the width and then to the final width.
		s.fitWidth(s.Store.LoadState(s.Key).Cols)
	}
	if s.screen, err = tcell.NewScreen(); err != nil {
		return err
	}
	if err := s.screen.Init(); err != nil {
		return err
	}
	defer s.screen.Fini()
	s.screen.EnablePaste()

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
		case <-reload.C:
			if body, changed := s.saver.Changed(); changed {
				s.buf.SetText(body)
			}
		}
		if !s.quitting {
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
	case *tcell.EventKey:
		if s.CloseKeys != nil && !s.pasting {
			switch s.CloseKeys.Feed(keys.FromEvent(ev)) {
			case keys.Matched:
				s.finishEditing()
				return
			case keys.Partial:
				return
			}
		}
		if ev.Key() == tcell.KeyEscape && !s.pasting {
			s.finishEditing()
			return
		}
		if s.edit(ev) {
			s.saver.Save(s.buf.String())
		}
	}
}

// edit applies one key to the text and reports whether the text changed.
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

// finishEditing saves and hands the keyboard back: a popup closes, the memo pane returns focus
// to the pane the user came from, or to its left neighbor when that pane is gone.
func (s *Screen) finishEditing() {
	s.saver.Flush()
	if s.Placement == Popup {
		s.quitting = true
		return
	}
	if back := s.Store.LoadState(s.Key).ReturnPane; back != "" && s.Client.FocusPane(back) == nil {
		return
	}
	_ = s.Client.FocusDirection(s.PaneID, "left")
}

// fitWidth gives the memo pane cols inner columns and remembers the layout it measured.
func (s *Screen) fitWidth(cols int) {
	if cols <= 0 {
		cols = dock.DefaultCols
	}
	lay, err := dock.SizePane(s.Client, s.HerdrBin, s.PaneID, cols+dock.Chrome)
	if err != nil {
		return
	}
	s.areaW, s.rectW = lay.Area.Width, paneWidth(lay, s.PaneID)
}

// followResize tells apart a window resize, which keeps the remembered width, from the user
// dragging the memo's edge, whose new width becomes the remembered one.
func (s *Screen) followResize() {
	lay, err := s.Client.Layout(s.PaneID)
	if err != nil {
		return
	}
	switch rect := paneWidth(lay, s.PaneID); {
	case lay.Area.Width != s.areaW:
		s.fitWidth(s.Store.LoadState(s.Key).Cols)
	case rect != s.rectW:
		s.rectW = rect
		cols, _ := s.screen.Size()
		_ = s.Store.UpdateState(s.Key, func(st *memo.TabState) { st.Cols = cols })
	}
}

func paneWidth(lay herdr.Layout, paneID string) int {
	for _, p := range lay.Panes {
		if p.PaneID == paneID {
			return p.Rect.Width
		}
	}
	return 0
}

var (
	plain   = tcell.StyleDefault
	heading = tcell.StyleDefault.Bold(true)
	done    = tcell.StyleDefault.Dim(true)
)

func (s *Screen) draw() {
	s.screen.Clear()
	w, h := s.screen.Size()
	rows := s.buf.Rows(w)
	cursorRow, cursorX := s.buf.Screen(w)
	s.top = scrollTop(s.top, cursorRow, h)
	for y := 0; y < h && s.top+y < len(rows); y++ {
		r := rows[s.top+y]
		line := s.buf.Line(r.Line)
		style := lineStyle(line)
		x := 0
		for _, c := range line[r.Start:r.End] {
			text := c.Text
			if text == "\t" {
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

// scrollTop keeps the cursor's row on a screen of the given height.
func scrollTop(top, cursorRow, height int) int {
	if cursorRow < top {
		return cursorRow
	}
	if cursorRow >= top+height {
		return cursorRow - height + 1
	}
	return top
}

// lineStyle marks Markdown headings and checked items; everything else is plain text.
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
