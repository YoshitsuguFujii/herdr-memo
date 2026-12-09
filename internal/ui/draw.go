package ui

import (
	"strings"

	"github.com/gdamore/tcell/v2"

	"herdr-memo/internal/editor"
)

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
	err := s.saver.Failed()
	switch {
	case err == nil:
		return s.notice
	case s.notice == "":
		return "Not saved: " + err.Error()
	}
	return s.notice + ". Not saved: " + err.Error()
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
	for len(line) > 0 && line[0].Text == " " {
		line = line[1:]
	}
	var sb strings.Builder
	for i := 0; i < len(line) && i < len("- [x]"); i++ {
		sb.WriteString(line[i].Text)
	}
	head := sb.String()
	switch {
	case strings.HasPrefix(head, "#"):
		return heading
	case strings.HasPrefix(head, "- [x]"), strings.HasPrefix(head, "- [X]"):
		return done
	}
	return plain
}
