package ui

import (
	"regexp"
	"strings"
	"time"

	"github.com/gdamore/tcell/v2"

	"herdr-memo/internal/editor"
	"herdr-memo/internal/memo"
)

var (
	plain = tcell.StyleDefault
	// The palette's blue, so the terminal's theme picks the shade. Not the bright blue: themes often draw
	// that one in the body text's color, which leaves headings looking plain.
	heading = tcell.StyleDefault.Bold(true).Foreground(tcell.ColorNavy)
	label   = tcell.StyleDefault.Bold(true)
	done    = tcell.StyleDefault.Dim(true)
	warning = tcell.StyleDefault.Reverse(true)
	// The palette's red, so the terminal's theme picks the shade, and the button stands apart from the hint.
	button = tcell.StyleDefault.Bold(true).Foreground(tcell.ColorMaroon).Reverse(true)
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
	// The rows of one line follow each other, so its matches and URLs are looked for once.
	matched, linked, cachedLine := []bool(nil), []string(nil), -1
	drewLink := false
	text := s.buf.String()
	pinEnd := memo.PinEnd(strings.Split(text, "\n"))
	// Once the memo is edited, the lines may have moved.
	showOutsideChange := text == s.outsideChangeText && time.Now().Before(s.outsideChangeShownUntil)
	for y := 0; y < h && s.top+y < len(rows); y++ {
		r := rows[s.top+y]
		line := s.buf.Line(r.Line)
		style := lineStyle(line)
		if r.Line != cachedLine {
			matched, linked, cachedLine = s.matched(r.Line), links(line), r.Line
		}
		// The end line of the pinned area is drawn as a rule, so the area stands apart from the memo.
		if r.Line == pinEnd {
			if r.Start == 0 {
				s.drawRule(w, y, selecting && sel.Has(r.Line, 0))
			}
			continue
		}
		x := 0
		changed := showOutsideChange && r.Line >= s.outsideChangeFrom && r.Line < s.outsideChangeTo
		if changed {
			style = style.Background(tcell.ColorGreen).Foreground(tcell.ColorBlack)
		}
		for i, c := range line[r.Start:r.End] {
			text := editor.Printable(c.Text)
			if c.Text == "\t" {
				text = " "
			}
			col := r.Start + i
			cell := cellStyle(style, selecting && sel.Has(r.Line, col), col < len(matched) && matched[col])
			if col < len(linked) && linked[col] != "" {
				cell = cell.Url(linked[col])
				drewLink = true
			}
			s.screen.Put(x, y, text, cell)
			x += c.Width
		}
		for ; changed && x < w; x++ {
			s.screen.Put(x, y, " ", style)
		}
		// An empty line shows it is selected with one cell, as in vim.
		if len(line) == 0 && selecting && sel.Has(r.Line, 0) {
			s.screen.Put(0, y, " ", plain.Reverse(true))
		}
	}
	s.closeButton = span{}
	if s.showsAloneHint() && !prompting {
		s.closeButton = s.drawCloseButton(w, rows, cursorRow, cursorX)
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
	// Before this frame too: tcell may have redrawn the last one by itself since, when the terminal said its
	// size changed, and ended inside a link.
	s.closeLink()
	s.screen.Show()
	s.linksDrawn = drewLink
	s.closeLink()
}

// closeLink ends a link the last frame may have left open. tcell does not close it before the next frame's
// unlinked cells, so the terminal would link those too. Once tcell closes the link at the end of its frame,
// this goes.
func (s *Screen) closeLink() {
	if !s.linksDrawn {
		return
	}
	if tty, ok := s.screen.Tty(); ok {
		_, _ = tty.Write([]byte("\x1b]8;;\x1b\\"))
	}
}

func (s *Screen) drawRule(w, y int, selected bool) {
	for x := 0; x < w; x++ {
		s.screen.Put(x, y, "─", cellStyle(done, selected, false))
	}
}

// Room is kept for the longer label, so the first click does not take the button away.
func (s *Screen) drawCloseButton(w int, rows []editor.Row, cursorRow, cursorX int) span {
	const asking = " Click again to close "
	text := " [x] Close tab "
	if !s.closeClicked.IsZero() {
		text = asking
	}
	from := w - len(text)
	used := 0
	if s.top < len(rows) {
		r := rows[s.top]
		for _, c := range s.buf.Line(r.Line)[r.Start:r.End] {
			used += c.Width
		}
	}
	if cursorRow == s.top {
		used = max(used, cursorX+1)
	}
	if w-len(asking)-1 < used {
		return span{}
	}
	return span{from: from, to: s.putText(from, 0, text, button)}
}

// prompted is the search or the command line being typed, and the column after it on the bottom row once drawn.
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
	editor.Normal:      tcell.CursorStyleSteadyBlock,
	editor.Insert:      tcell.CursorStyleSteadyBar,
	editor.Visual:      tcell.CursorStyleSteadyBlock,
	editor.VisualLine:  tcell.CursorStyleSteadyBlock,
	editor.VisualBlock: tcell.CursorStyleSteadyBlock,
}

var modeLabels = map[editor.Mode]string{
	editor.Insert:      "-- INSERT -- ",
	editor.Visual:      "-- VISUAL -- ",
	editor.VisualLine:  "-- VISUAL LINE -- ",
	editor.VisualBlock: "-- VISUAL BLOCK -- ",
}

func cellStyle(base tcell.Style, selected, matched bool) tcell.Style {
	switch {
	case selected:
		return base.Reverse(true)
	case matched:
		// The palette's yellow and black, so the terminal's theme picks the shades and the match is told
		// apart from the reverse the selection is drawn in. Not the bright yellow: themes may draw that one
		// in the body text's color.
		return base.Background(tcell.ColorOlive).Foreground(tcell.ColorBlack)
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
	case s.showsAloneHint():
		return "Closing this tab deletes the memo. Split a pane to keep working."
	case err == nil:
		return s.notice
	case s.notice == "":
		return "Not saved: " + err.Error()
	}
	return s.notice + ". Not saved: " + err.Error()
}

func (s *Screen) showsAloneHint() bool {
	return s.alone && s.Placement == Docked && s.notice == "" && s.saver.Failed() == nil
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

// Only the characters a URL may hold, so text written right after it, such as Japanese, is left out. Not
// brackets either: a URL holds them only around an IPv6 address, and Markdown puts them around links. The
// scheme is matched letter by letter: (?i) would also take letters such as ſ for s.
var urlPattern = regexp.MustCompile(`[Hh][Tt][Tt][Pp][Ss]?://[A-Za-z0-9][A-Za-z0-9\-._~:/?#@!$&'()*+,;=%]*`)

// links gives, for each cluster of the line, the URL it is part of, or "" outside one. The terminal finds
// URLs row by row, so a URL wrapped onto the next row would open cut at the wrap unless each cell carries it.
func links(line []editor.Cluster) []string {
	var sb strings.Builder
	starts := make([]int, len(line))
	for i, c := range line {
		starts[i] = sb.Len()
		sb.WriteString(c.Text)
	}
	text := sb.String()
	var linked []string
	i := 0
	for _, m := range urlPattern.FindAllStringIndex(text, -1) {
		// A word ending in http is not a scheme. Not \b: it takes _ for a letter, and Markdown puts _ around
		// a URL to stress it.
		if m[0] > 0 && isASCIIAlnum(text[m[0]-1]) {
			continue
		}
		url := trimURLEnd(text[m[0]:m[1]])
		if linked == nil {
			linked = make([]string, len(line))
		}
		for ; i < len(starts) && starts[i] < m[0]+len(url); i++ {
			if starts[i] >= m[0] {
				linked[i] = url
			}
		}
	}
	return linked
}

// trimURLEnd drops what more often ends the sentence around a URL than the URL, as GitHub's autolinks do: a
// closing parenthesis the URL did not open, such as the one of a Markdown link, with all after it, and then
// punctuation.
func trimURLEnd(url string) string {
	depth := 0
	for i, c := range url {
		if c == '(' {
			depth++
		} else if c == ')' {
			if depth == 0 {
				url = url[:i]
				break
			}
			depth--
		}
	}
	return strings.TrimRight(url, ".,:;!?*_~'")
}

func isASCIIAlnum(c byte) bool {
	return c >= '0' && c <= '9' || c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z'
}
