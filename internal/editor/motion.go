package editor

import (
	"slices"
	"unicode"
	"unicode/utf8"
)

// reach is how much of the text between the cursor and where a motion goes an operator takes.
type reach int

const (
	// exclusive stops before the cluster the motion goes to.
	exclusive reach = iota
	// inclusive takes the cluster the motion goes to too.
	inclusive
	// linewise takes every line from the cursor's to the motion's, whole.
	linewise
)

// A motion moves the cursor, alone or as the reach of an operator.
type motion struct {
	reach reach
	// to is where the motion goes from the cursor, n times over; false when it cannot move. An operator's
	// motion (op) may go past the last character of a line.
	to func(b *Buffer, n int, op bool, width int) (Cursor, bool)
	// vertical motions keep aiming for the column the cursor had before the first of them.
	vertical bool
}

var motions = map[string]motion{
	"h": {reach: exclusive, to: left},
	"l": {reach: exclusive, to: right},
	"j": {reach: linewise, to: down, vertical: true},
	"k": {reach: linewise, to: up, vertical: true},
	"0": {reach: exclusive, to: func(b *Buffer, _ int, _ bool, _ int) (Cursor, bool) { return Cursor{Line: b.cur.Line}, true }},
	"^": {reach: exclusive, to: func(b *Buffer, _ int, _ bool, _ int) (Cursor, bool) {
		return Cursor{Line: b.cur.Line, Col: b.firstNonBlank(b.cur.Line)}, true
	}},
	"$":  {reach: inclusive, to: lineEnd},
	"w":  {reach: exclusive, to: wordForward},
	"b":  {reach: exclusive, to: wordBackward},
	"e":  {reach: inclusive, to: endOfWord(false)},
	"gg": {reach: linewise, to: lineNumbered(0)},
	"G":  {reach: linewise, to: lineNumbered(-1)},
}

// move runs a motion on its own.
func (b *Buffer) move(m motion, n, width int) {
	to, ok := m.to(b, n, false, width)
	if !ok {
		return
	}
	goalX := b.goalX
	b.cur, b.goalX = to, -1
	if m.vertical {
		b.goalX = goalX
	}
}

func left(b *Buffer, n int, _ bool, _ int) (Cursor, bool) {
	return Cursor{Line: b.cur.Line, Col: max(b.cur.Col-n, 0)}, b.cur.Col > 0
}

func right(b *Buffer, n int, op bool, _ int) (Cursor, bool) {
	last := len(b.lines[b.cur.Line])
	if !op {
		last--
	}
	return Cursor{Line: b.cur.Line, Col: min(b.cur.Col+n, last)}, b.cur.Col < last
}

// down moves by screen rows on its own, and by lines for an operator.
func down(b *Buffer, n int, op bool, width int) (Cursor, bool) {
	if op {
		line := min(b.cur.Line+n, len(b.lines)-1)
		return Cursor{Line: line, Col: b.cur.Col}, line != b.cur.Line
	}
	return b.rowsAway(n, width, b.Down)
}

func up(b *Buffer, n int, op bool, width int) (Cursor, bool) {
	if op {
		line := max(b.cur.Line-n, 0)
		return Cursor{Line: line, Col: b.cur.Col}, line != b.cur.Line
	}
	return b.rowsAway(n, width, b.Up)
}

// rowsAway is where n steps of Up or Down go; the column they aim for stays set, as it does when they move.
func (b *Buffer) rowsAway(n, width int, step func(int)) (Cursor, bool) {
	from := b.cur
	for range n {
		step(width)
	}
	to := b.cur
	b.cur = from
	return to, to != from
}

func lineEnd(b *Buffer, n int, _ bool, _ int) (Cursor, bool) {
	line := min(b.cur.Line+n-1, len(b.lines)-1)
	return Cursor{Line: line, Col: max(len(b.lines[line])-1, 0)}, true
}

// lineNumbered goes to line n counted from 1, or to line def without a count; -1 is the last line.
func lineNumbered(def int) func(b *Buffer, n int, op bool, width int) (Cursor, bool) {
	return func(b *Buffer, _ int, _ bool, _ int) (Cursor, bool) {
		line := def
		if line < 0 {
			line = len(b.lines) - 1
		}
		return Cursor{Line: line, Col: b.firstNonBlank(line)}, true
	}
}

// wordForward stops on the last character when no word follows, and an operator's past the end of the text.
// For an operator, a next word that starts a later line ends the reach at the end of the line before, as in
// vim.
func wordForward(b *Buffer, n int, op bool, _ int) (Cursor, bool) {
	sp := b.spots()
	i := b.spotIndex(sp)
	for range n {
		if i >= len(sp) {
			break
		}
		i = nextWordStart(sp, i)
	}
	if i >= len(sp) {
		if op {
			last := len(b.lines) - 1
			return Cursor{Line: last, Col: len(b.lines[last])}, true
		}
		return sp[len(sp)-1].at, true
	}
	to := sp[i].at
	if op && to.Line > b.cur.Line && to.Col <= b.firstNonBlank(to.Line) {
		return Cursor{Line: to.Line - 1, Col: len(b.lines[to.Line-1])}, true
	}
	return to, true
}

func wordBackward(b *Buffer, n int, _ bool, _ int) (Cursor, bool) {
	sp := b.spots()
	i := b.spotIndex(sp)
	for range n {
		i = prevWordStart(sp, i)
	}
	return sp[i].at, sp[i].at != b.cur
}

// endOfWord with stay set counts the end of the word the cursor is on as the first end, so cw changes only
// the rest of that word.
func endOfWord(stay bool) func(b *Buffer, n int, op bool, width int) (Cursor, bool) {
	return func(b *Buffer, n int, _ bool, _ int) (Cursor, bool) {
		sp := b.spots()
		i := b.spotIndex(sp)
		if stay && (i+1 >= len(sp) || sp[i+1].class != sp[i].class) {
			n--
			if n == 0 {
				return b.cur, true
			}
		}
		for range n {
			i = wordEnd(sp, i)
		}
		return sp[i].at, true
	}
}

func (b *Buffer) firstNonBlank(line int) int {
	for i, c := range b.lines[line] {
		if classOf(c) != blank {
			return i
		}
	}
	return 0
}

// toCol moves within the line; the next j or k aims for this column, not the one before.
func (b *Buffer) toCol(col int) { b.cur.Col, b.goalX = col, -1 }

func (b *Buffer) toLine(line int) {
	b.cur, b.goalX = Cursor{Line: line, Col: b.firstNonBlank(line)}, -1
}

type charClass int

const (
	blank charClass = iota
	punctuation
	word
	// Runs of kanji, hiragana and katakana are separate words, as in vim, so w stops where the script changes.
	han
	hiragana
	katakana
	// emptyLine is a word of its own, as in vim.
	emptyLine
)

func classOf(c Cluster) charClass {
	r, _ := utf8.DecodeRuneInString(c.Text)
	switch {
	case unicode.IsSpace(r):
		return blank
	case unicode.Is(unicode.Han, r):
		return han
	case unicode.Is(unicode.Hiragana, r):
		return hiragana
	case unicode.Is(unicode.Katakana, r), r == 'ー':
		return katakana
	case r == '_', unicode.IsLetter(r), unicode.IsDigit(r):
		return word
	}
	return punctuation
}

// spot is a place a word motion passes; a line break is a blank spot of its own.
type spot struct {
	at    Cursor
	class charClass
}

func (b *Buffer) spots() []spot {
	var out []spot
	for li, line := range b.lines {
		if li > 0 {
			out = append(out, spot{Cursor{Line: li - 1, Col: len(b.lines[li-1])}, blank})
		}
		if len(line) == 0 {
			out = append(out, spot{Cursor{Line: li}, emptyLine})
		}
		for ci, c := range line {
			out = append(out, spot{Cursor{Line: li, Col: ci}, classOf(c)})
		}
	}
	return out
}

func (b *Buffer) spotIndex(sp []spot) int {
	return slices.IndexFunc(sp, func(s spot) bool { return s.at == b.cur })
}

// nextWordStart returns len(sp) when no word follows.
func nextWordStart(sp []spot, i int) int {
	c := sp[i].class
	i++
	if c != blank && c != emptyLine {
		for i < len(sp) && sp[i].class == c {
			i++
		}
	}
	for i < len(sp) && sp[i].class == blank {
		i++
	}
	return i
}

func prevWordStart(sp []spot, i int) int {
	i--
	for i >= 0 && sp[i].class == blank {
		i--
	}
	if i < 0 {
		return 0
	}
	c := sp[i].class
	if c == emptyLine {
		return i
	}
	for i > 0 && sp[i-1].class == c {
		i--
	}
	return i
}

func wordEnd(sp []spot, i int) int {
	i++
	for i < len(sp) && (sp[i].class == blank || sp[i].class == emptyLine) {
		i++
	}
	if i >= len(sp) {
		return len(sp) - 1
	}
	c := sp[i].class
	for i+1 < len(sp) && sp[i+1].class == c {
		i++
	}
	return i
}

// onBlank is whether the cursor is on a blank, or on a line with nothing in it.
func (b *Buffer) onBlank() bool {
	line := b.lines[b.cur.Line]
	return b.cur.Col >= len(line) || classOf(line[b.cur.Col]) == blank
}
