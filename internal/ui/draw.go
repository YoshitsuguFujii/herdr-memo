package ui

import (
	"net/url"
	"os"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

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
	// The rows of one line follow each other, so its matches and links are looked for once.
	matched, linked, cachedLine := []bool(nil), []string(nil), -1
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
		clipAt := clipColumn(line[r.Start:r.End], w)
		for i, c := range line[r.Start:r.End] {
			if x+c.Width > clipAt {
				s.screen.Put(x, y, "…", cellStyle(style, selecting && sel.Has(r.Line, r.Start+i), false))
				x = w
				break
			}
			text := editor.Printable(c.Text)
			if c.Text == "\t" {
				text = " "
			}
			col := r.Start + i
			cell := cellStyle(style, selecting && sel.Has(r.Line, col), col < len(matched) && matched[col])
			if col < len(linked) && linked[col] != "" {
				cell = cell.Url(linked[col])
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
	s.screen.Show()
}

// clipColumn is the column a row's cluster may not pass, or its width when the row fits. A row is wider than the
// screen only when it is a checklist line kept to one row: the last cell is left for the mark of the cut.
func clipColumn(row []editor.Cluster, w int) int {
	width := 0
	for _, c := range row {
		width += c.Width
	}
	if width <= w {
		return width
	}
	return w - 1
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

// links gives, for each cluster of the line, the URL it links to, or "" outside a link: the URL it is part of,
// or the file URL of the path it is part of. The terminal finds URLs row by row, so a URL wrapped onto the next
// row would open cut at the wrap unless each cell carries it.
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
	// The search goes on right after what was taken, not after the match: a match can run on over the end of
	// the URL into another one, as in (https://a.com)(https://b.com).
	for from := 0; ; {
		m := urlPattern.FindStringIndex(text[from:])
		if m == nil {
			break
		}
		start, end := from+m[0], from+m[1]
		// A word ending in http is not a scheme. Not \b: it takes _ for a letter, and Markdown puts _ around
		// a URL to stress it.
		if start > 0 && isASCIIAlnum(text[start-1]) {
			from = start + 1
			continue
		}
		link := trimURLEnd(text[start:end])
		from = start + len(link)
		if linked == nil {
			linked = make([]string, len(line))
		}
		for ; i < len(starts) && starts[i] < from; i++ {
			if starts[i] >= start {
				linked[i] = link
			}
		}
	}
	return linkPaths(text, starts, linked)
}

// Only ASCII, as in a URL, so text written right after a path, such as Japanese, is left out. Not brackets,
// quotes or backticks, which Markdown and sentences put around a path, nor spaces, which end it in a sentence.
var pathPattern = regexp.MustCompile(`~?/[A-Za-z0-9._\-+@%=,~/#]+`)

// A path that does not exist is not linked: an example path would open nothing.
func linkPaths(text string, starts []int, linked []string) []string {
	for _, m := range pathPattern.FindAllStringIndex(text, -1) {
		start := m[0]
		if startsInsideWordOrPath(text, start) {
			continue
		}
		path := strings.TrimRight(text[start:m[1]], ".,")
		end := start + len(path)
		// What is left of // TODO, /. or ~/... names the root or the home directory, which the writer did not
		// mean to open.
		if strings.Trim(path, "~/.") == "" {
			continue
		}
		// A directory right before a word, such as one in Japanese, is the start of a path that goes on in it.
		if strings.HasSuffix(path, "/") && startsWithWordRune(text[m[1]:]) {
			continue
		}
		from, to, ok := clustersStartingIn(starts, start, end, len(text))
		if !ok || linked != nil && slices.ContainsFunc(linked[from:to], func(u string) bool { return u != "" }) {
			continue
		}
		target, ok := existingFileURL(path)
		if !ok {
			continue
		}
		if linked == nil {
			linked = make([]string, len(starts))
		}
		for i := from; i < to; i++ {
			linked[i] = target
		}
	}
	return linked
}

// A / goes on from what is right before it, and does not start a path, after a word in any script, as /tmp in
// ~/仕事/tmp, after punctuation, as in KEY=/etc, after a closing bracket, as in $(pwd)/tmp, or after a :, as in a URL
// whose scheme is not linked, such as file:///etc. Not after a quote: an opening one looks the same.
func startsInsideWordOrPath(text string, start int) bool {
	if start == 0 {
		return false
	}
	r, _ := utf8.DecodeLastRuneInString(text[:start])
	return isWordRune(r) || strings.ContainsRune("._-+@%=,~/#:)]}", r)
}

func startsWithWordRune(text string) bool {
	r, _ := utf8.DecodeRuneInString(text)
	return isWordRune(r)
}

func isWordRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsNumber(r) || unicode.IsMark(r)
}

// ok is false when a byte range starts or ends inside a cluster.
func clustersStartingIn(starts []int, startByte, endByte, textLen int) (from, to int, ok bool) {
	from, startFound := slices.BinarySearch(starts, startByte)
	to, endFound := slices.BinarySearch(starts, endByte)
	return from, to, startFound && (endFound || endByte == textLen)
}

func existingFileURL(path string) (string, bool) {
	if rest, ok := strings.CutPrefix(path, "~/"); ok {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", false
		}
		path = home + "/" + rest
	}
	if _, err := os.Stat(path); err != nil {
		return "", false
	}
	return (&url.URL{Scheme: "file", Path: path}).String(), true
}

// trimURLEnd drops what more often ends the sentence around a URL than the URL. A URL cut at a closing
// bracket keeps its end: Markdown closes a link's URL that way, and the URL ends where the writer said.
func trimURLEnd(link string) string {
	depth := 0
	for i, c := range link {
		if c == '(' {
			depth++
		} else if c == ')' {
			if depth == 0 {
				return link[:i]
			}
			depth--
		}
	}
	return strings.TrimRight(link, ".,:;!?*_~'")
}

func isASCIIAlnum(c byte) bool {
	return c >= '0' && c <= '9' || c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z'
}
