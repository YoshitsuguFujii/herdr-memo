package ui

import (
	"strings"

	"github.com/gdamore/tcell/v2"

	"herdr-memo/internal/editor"
)

var (
	plain = tcell.StyleDefault
	// The palette's blue, so the terminal's theme picks the shade. Not the bright blue: themes often draw
	// that one in the body text's color, which leaves headings looking plain.
	heading = tcell.StyleDefault.Bold(true).Foreground(tcell.ColorNavy)
	label   = tcell.StyleDefault.Bold(true)
	// The search matches, told apart from the reverse the selection is drawn in. The palette's yellow, so
	// the terminal's theme picks the shade; not the bright yellow, which themes may draw in the body text's color.
	found   = tcell.StyleDefault.Background(tcell.ColorOlive).Foreground(tcell.ColorBlack)
	done    = tcell.StyleDefault.Dim(true)
	warning = tcell.StyleDefault.Reverse(true)
)

func (s *Screen) draw() {
	s.screen.Clear()
	w, _ := s.screen.Size()
	h := s.textHeight()
	prompt, prompting := s.prompt()
	if s.bottomRow() {
		if prompting {
			prompt.x = s.putText(0, h, prompt.text, plain)
		} else {
			x := 0
			if s.Vim != nil {
				x = s.putText(x, h, modeLabels[s.Vim.Mode()], label)
			}
			s.putText(x, h, s.status(), warning)
		}
	}
	rows := s.buf.Rows(w)
	cursorRow, cursorX := s.buf.Screen(w)
	s.top = scrollTop(s.top, cursorRow, h)
	sel, selecting := s.selection()
	// The rows of one line follow each other, so its matches are looked for once.
	matched, matchedLine := []bool(nil), -1
	for y := 0; y < h && s.top+y < len(rows); y++ {
		r := rows[s.top+y]
		line := s.buf.Line(r.Line)
		style := lineStyle(line)
		if r.Line != matchedLine {
			matched, matchedLine = s.matched(r.Line), r.Line
		}
		x := 0
		for i, c := range line[r.Start:r.End] {
			text := editor.Printable(c.Text)
			if c.Text == "\t" {
				text = " "
			}
			col := r.Start + i
			s.screen.Put(x, y, text, cellStyle(style, selecting && sel.Has(r.Line, col), col < len(matched) && matched[col]))
			x += c.Width
		}
		// An empty line shows it is selected with one cell, as in vim.
		if len(line) == 0 && selecting && sel.Has(r.Line, 0) {
			s.screen.Put(0, y, " ", plain.Reverse(true))
		}
	}
	// The terminal's own cursor, not a drawn one: the IME shows its composition window at it.
	switch {
	case prompting && s.bottomRow():
		s.screen.ShowCursor(prompt.x, h)
		s.screen.SetCursorStyle(tcell.CursorStyleSteadyBar)
	case s.Vim != nil:
		s.screen.ShowCursor(cursorX, cursorRow-s.top)
		s.screen.SetCursorStyle(cursorShapes[s.Vim.Mode()])
	default:
		s.screen.ShowCursor(cursorX, cursorRow-s.top)
	}
	s.screen.Show()
}

// prompted is the search being typed, and the column after it on the bottom row once drawn.
type prompted struct {
	text string
	x    int
}

func (s *Screen) prompt() (prompted, bool) {
	if s.Vim == nil {
		return prompted{}, false
	}
	text, ok := s.Vim.Prompt()
	return prompted{text: text}, ok
}

// bottomRow is whether the bottom row is kept off the text. With vim keys it is kept whenever the screen has
// more than one row, so the text does not move as the mode changes.
func (s *Screen) bottomRow() bool {
	_, h := s.screen.Size()
	return (s.status() != "" || s.Vim != nil) && h > 1
}

func (s *Screen) textHeight() int {
	_, h := s.screen.Size()
	if s.bottomRow() {
		h--
	}
	return h
}

// putText writes text on one row from column x and returns the column after it.
func (s *Screen) putText(x, y int, text string, style tcell.Style) int {
	for _, c := range editor.NewBuffer(text).Line(0) {
		s.screen.Put(x, y, editor.Printable(c.Text), style)
		x += c.Width
	}
	return x
}

var cursorShapes = map[editor.Mode]tcell.CursorStyle{
	editor.Normal:     tcell.CursorStyleSteadyBlock,
	editor.Insert:     tcell.CursorStyleSteadyBar,
	editor.Visual:     tcell.CursorStyleSteadyBlock,
	editor.VisualLine: tcell.CursorStyleSteadyBlock,
}

var modeLabels = map[editor.Mode]string{
	editor.Insert:     "-- INSERT -- ",
	editor.Visual:     "-- VISUAL -- ",
	editor.VisualLine: "-- VISUAL LINE -- ",
}

// cellStyle puts the selection over the search matches, as vim does.
func cellStyle(base tcell.Style, selected, matched bool) tcell.Style {
	switch {
	case selected:
		return base.Reverse(true)
	case matched:
		return found
	}
	return base
}

func (s *Screen) matched(line int) []bool {
	if s.Vim == nil {
		return nil
	}
	return s.Vim.Matched(s.buf, line)
}

func (s *Screen) selection() (editor.Selection, bool) {
	if s.Vim == nil {
		return editor.Selection{}, false
	}
	return s.Vim.Selected(s.buf)
}

func (s *Screen) status() string {
	err := s.saver.Failed()
	switch {
	case err == nil && s.notice == "" && s.alone:
		return "Only the memo is left. Split a pane, or close the tab (this deletes the memo too)."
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
