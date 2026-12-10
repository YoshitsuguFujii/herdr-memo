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
	// to is where the motion goes from the cursor; false when it cannot move.
	to func(m *moving) (Cursor, bool)
	// vertical motions keep aiming for the column the cursor had before the first of them.
	vertical bool
}

// moving is what a motion goes by.
type moving struct {
	*Buffer
	// n is how many times to move: the count, or 1 without one.
	n     int
	count int
	// op is set for an operator's motion, which may go past the last character of a line. As in vim, its h, l
	// and w that cannot move take nothing instead of ending the command, so c still enters insert mode.
	op    bool
	width int
	// arg is the character f, F, t and T find; again is set when ; or , find it again.
	arg   string
	again bool
	// search is the text n and N find.
	search search
}

var motions = map[string]motion{
	"h": {reach: exclusive, to: left},
	"l": {reach: exclusive, to: right},
	"j": {reach: linewise, to: down, vertical: true},
	"k": {reach: linewise, to: up, vertical: true},
	"0": {reach: exclusive, to: func(m *moving) (Cursor, bool) { return Cursor{Line: m.cur.Line}, true }},
	"^": {reach: exclusive, to: func(m *moving) (Cursor, bool) {
		return Cursor{Line: m.cur.Line, Col: m.firstNonBlank(m.cur.Line)}, true
	}},
	"$":  {reach: inclusive, to: lineEnd},
	"w":  {reach: exclusive, to: wordForward},
	"b":  {reach: exclusive, to: wordBackward},
	"e":  {reach: inclusive, to: endOfWord(false)},
	"gg": {reach: linewise, to: lineNumbered(0)},
	"G":  {reach: linewise, to: lineNumbered(-1)},
	"f":  {reach: inclusive, to: findChar(1, false)},
	"t":  {reach: inclusive, to: findChar(1, true)},
	"F":  {reach: exclusive, to: findChar(-1, false)},
	"T":  {reach: exclusive, to: findChar(-1, true)},
	"n":  {reach: exclusive, to: func(m *moving) (Cursor, bool) { return find(m, true) }},
	"N":  {reach: exclusive, to: func(m *moving) (Cursor, bool) { return find(m, false) }},
}

var reverseFind = map[string]string{"f": "F", "F": "f", "t": "T", "T": "t"}

// move runs a motion on its own, and reports whether it could.
func (b *Buffer) move(mo motion, m *moving) bool {
	to, ok := mo.to(m)
	if !ok {
		return false
	}
	goalX := b.goalX
	b.cur, b.goalX = to, -1
	if mo.vertical {
		b.goalX = goalX
	}
	return true
}

// findChar finds the nth arg in the line, in direction dir; till stops next to it. Found again with ;, a
// till skips the one right next to the cursor, as in vim, or it would stay where it is.
func findChar(dir int, till bool) func(m *moving) (Cursor, bool) {
	return func(m *moving) (Cursor, bool) {
		line := m.lines[m.cur.Line]
		i := m.cur.Col
		if till && m.again && m.n == 1 {
			i += dir
		}
		for found := 0; found < m.n; {
			i += dir
			if i < 0 || i >= len(line) {
				return m.cur, false
			}
			if line[i].Text == m.arg {
				found++
			}
		}
		if till {
			i -= dir
		}
		return Cursor{Line: m.cur.Line, Col: i}, true
	}
}

func left(m *moving) (Cursor, bool) {
	return Cursor{Line: m.cur.Line, Col: max(m.cur.Col-m.n, 0)}, m.cur.Col > 0 || m.op
}

func right(m *moving) (Cursor, bool) {
	last := len(m.lines[m.cur.Line])
	if !m.op {
		last--
	}
	return Cursor{Line: m.cur.Line, Col: min(m.cur.Col+m.n, last)}, m.cur.Col < last || m.op
}

// down moves by screen rows on its own, and by lines for an operator.
func down(m *moving) (Cursor, bool) {
	if m.op {
		line := min(m.cur.Line+m.n, len(m.lines)-1)
		return Cursor{Line: line, Col: m.cur.Col}, line != m.cur.Line
	}
	return m.rowsAway(m.n, m.width, m.Down)
}

func up(m *moving) (Cursor, bool) {
	if m.op {
		line := max(m.cur.Line-m.n, 0)
		return Cursor{Line: line, Col: m.cur.Col}, line != m.cur.Line
	}
	return m.rowsAway(m.n, m.width, m.Up)
}

// rowsAway is where n steps of Up or Down go; the column they aim for stays set, as it does when they move.
func (b *Buffer) rowsAway(n, width int, step func(int)) (Cursor, bool) {
	from := b.cur
	for range n {
		was := b.cur
		step(width)
		if b.cur == was {
			break
		}
	}
	to := b.cur
	b.cur = from
	return to, to != from
}

func lineEnd(m *moving) (Cursor, bool) {
	line := min(m.cur.Line+m.n-1, len(m.lines)-1)
	return Cursor{Line: line, Col: max(len(m.lines[line])-1, 0)}, true
}

// lineNumbered goes to the line the count numbers from 1, or to line def without a count; -1 is the last line.
func lineNumbered(def int) func(m *moving) (Cursor, bool) {
	return func(m *moving) (Cursor, bool) {
		line := def
		switch {
		case m.count > 0:
			line = min(m.count, len(m.lines)) - 1
		case line < 0:
			line = len(m.lines) - 1
		}
		return Cursor{Line: line, Col: m.firstNonBlank(line)}, true
	}
}

// wordForward is vim's w. An operator's w stops at the end of the line the last word it moves over ends,
// and at the end of the text when no word follows.
func wordForward(m *moving) (Cursor, bool) {
	c := m.cur
	stopAtLineEnd := m.op
	done := func() (Cursor, bool) {
		if !m.op && c.Col > 0 && c.Col == len(m.lines[c.Line]) {
			c.Col--
		}
		return c, c != m.cur || m.op
	}
	for count := m.n - 1; count >= 0; count-- {
		class := m.classAt(c)
		lastLine := c.Line == len(m.lines)-1
		step := m.step(&c)
		if step == endOfText || step != withinLine && lastLine {
			return done()
		}
		ends := func() bool { return step == endOfText || step != withinLine && stopAtLineEnd && count == 0 }
		if ends() {
			return done()
		}
		if class != blank {
			for m.classAt(c) == class {
				if step = m.step(&c); ends() {
					return done()
				}
			}
		}
		for m.classAt(c) == blank && len(m.lines[c.Line]) > 0 {
			if step = m.step(&c); ends() {
				return done()
			}
		}
	}
	return done()
}

type stepped int

const (
	withinLine stepped = iota
	toNextLine
	ontoLineEnd
	endOfText
)

// step moves c to the next place a word motion passes: each cluster, and the end of each line.
func (b *Buffer) step(c *Cursor) stepped {
	switch n := len(b.lines[c.Line]); {
	case c.Col < n-1:
		c.Col++
		return withinLine
	case c.Col == n-1:
		c.Col++
		return ontoLineEnd
	case c.Line < len(b.lines)-1:
		*c = Cursor{Line: c.Line + 1}
		return toNextLine
	}
	return endOfText
}

// classAt is the class of the cluster at c; the end of a line is blank.
func (b *Buffer) classAt(c Cursor) charClass {
	line := b.lines[c.Line]
	if c.Col >= len(line) {
		return blank
	}
	return classOf(line[c.Col])
}

func wordBackward(m *moving) (Cursor, bool) {
	sp := m.spots()
	i := m.spotIndex(sp)
	for range m.n {
		i = prevWordStart(sp, i)
	}
	return sp[i].at, sp[i].at != m.cur
}

// endOfWord with stay set counts the end of the word the cursor is on as the first end, so cw changes only
// the rest of that word.
func endOfWord(stay bool) func(m *moving) (Cursor, bool) {
	return func(m *moving) (Cursor, bool) {
		sp := m.spots()
		i := m.spotIndex(sp)
		n := m.n
		if stay && sp[i].class != blank && (i+1 >= len(sp) || sp[i+1].class != sp[i].class) {
			n--
		}
		for range n {
			i = wordEnd(sp, i)
		}
		return sp[i].at, true
	}
}

func (b *Buffer) indent(line int) int {
	n := 0
	for n < len(b.lines[line]) && spaceOrTab(b.lines[line][n]) {
		n++
	}
	return n
}

// spaceOrTab is white space as vim takes it everywhere but in the classes of word motions: an ideographic
// space and other blanks are text.
func spaceOrTab(c Cluster) bool { return c.Text == " " || c.Text == "\t" }

func (b *Buffer) firstNonBlank(line int) int {
	if n := b.indent(line); n < len(b.lines[line]) {
		return n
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

// onBlank is whether the cursor is on a space or a tab, or on a line with nothing in it.
func (b *Buffer) onBlank() bool {
	line := b.lines[b.cur.Line]
	return b.cur.Col >= len(line) || spaceOrTab(line[b.cur.Col])
}
