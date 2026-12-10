package editor

import (
	"slices"
	"strings"
	"unicode"
)

// span is the text an operator acts on: the clusters from from up to to, or, for lines, every line from
// from.Line to to.Line.
type span struct {
	from, to Cursor
	lines    bool
}

func (s span) empty() bool { return !s.lines && s.from == s.to }

// spanOf orders the two ends of a motion and widens them as its reach says.
func (b *Buffer) spanOf(from, to Cursor, r reach) span {
	if before(to, from) {
		from, to = to, from
	}
	switch r {
	case linewise:
		return span{from: from, to: to, lines: true}
	case inclusive:
		to.Col = min(to.Col+1, len(b.lines[to.Line]))
	case exclusive:
		// An end at the start of a later line stops at the end of the line before, and takes whole lines from
		// a start in the indent, as in vim.
		if to.Col == 0 && to.Line > from.Line {
			to = Cursor{Line: to.Line - 1, Col: len(b.lines[to.Line-1])}
			if from.Col <= b.indent(from.Line) {
				return span{from: from, to: to, lines: true}
			}
		}
	}
	return span{from: from, to: to}
}

func before(a, b Cursor) bool {
	return a.Line < b.Line || a.Line == b.Line && a.Col < b.Col
}

func (b *Buffer) text(s span) string {
	var parts []string
	for l := s.from.Line; l <= s.to.Line; l++ {
		line := b.lines[l]
		start, end := 0, len(line)
		if !s.lines && l == s.from.Line {
			start = s.from.Col
		}
		if !s.lines && l == s.to.Line {
			end = s.to.Col
		}
		parts = append(parts, lineText(line[start:end]))
	}
	return strings.Join(parts, "\n")
}

// remove leaves the cursor where the span started, or on the line that took the place of the lines removed.
func (b *Buffer) remove(s span) {
	if s.lines {
		b.lines = slices.Delete(b.lines, s.from.Line, s.to.Line+1)
		if len(b.lines) == 0 {
			b.lines = [][]Cluster{nil}
		}
		b.toLine(min(s.from.Line, len(b.lines)-1))
		return
	}
	joined := lineText(b.lines[s.from.Line][:s.from.Col]) + lineText(b.lines[s.to.Line][s.to.Col:])
	b.lines = slices.Replace(b.lines, s.from.Line, s.to.Line+1, clusters(joined))
	b.cur, b.goalX = s.from, -1
}

func (v *Vim) operate(b *Buffer, op rune, s span) {
	switch op {
	case 'y':
		if !s.empty() {
			v.yank(b, s)
			if v.Copy != nil && v.reg.text != "" {
				v.Copy(v.reg.text)
			}
		}
		if s.lines {
			b.cur.Line = s.from.Line
		} else {
			b.cur = s.from
		}
	case 'd':
		if s.empty() {
			b.cur = s.from
			return
		}
		v.yank(b, s)
		b.remove(s)
	case 'c':
		if !s.empty() {
			v.yank(b, s)
		}
		if s.lines {
			b.lines = slices.Replace(b.lines, s.from.Line, s.to.Line+1, []Cluster(nil))
			b.cur = Cursor{Line: s.from.Line}
		} else {
			b.remove(s)
		}
		v.insertAt(b, b.cur.Col)
	case '>', '<':
		b.shift(s, op == '>', 1)
	}
}

const shiftWidth = 2

// shift indents the lines of the span that have text by shiftWidth n times over, or takes up to as many
// blanks off their indent.
func (b *Buffer) shift(s span, in bool, n int) {
	n = timesWithin(n, shiftWidth*(s.to.Line-s.from.Line+1))
	for l := s.from.Line; l <= s.to.Line; l++ {
		switch {
		case in && len(b.lines[l]) > 0:
			b.lines[l] = append(clusters(strings.Repeat(" ", shiftWidth*n)), b.lines[l]...)
		case !in:
			b.lines[l] = b.lines[l][min(b.indent(l), shiftWidth*n):]
		}
	}
	b.toLine(s.from.Line)
}

// maxRepeated keeps a count typed by mistake from filling the memory: a command repeated by its count makes
// no more than this many bytes.
const maxRepeated = 1 << 20

// timesWithin is n, or fewer times when n copies of size bytes would make more than maxRepeated, but at
// least once.
func timesWithin(n, size int) int {
	return max(min(n, maxRepeated/max(size, 1)), 1)
}

func (v *Vim) yank(b *Buffer, s span) {
	v.reg = register{text: b.text(s), lines: s.lines}
}

// put puts the register n times. It leaves the cursor on the last character put, or at the start of what
// it put when that takes more than one line.
func (v *Vim) put(b *Buffer, after bool, n int) {
	n = timesWithin(n, len(v.reg.text)+1)
	if v.reg.lines {
		at := b.cur.Line
		if after {
			at++
		}
		var lines [][]Cluster
		for range n {
			for _, text := range strings.Split(v.reg.text, "\n") {
				lines = append(lines, clusters(text))
			}
		}
		b.lines = slices.Insert(b.lines, at, lines...)
		b.toLine(at)
		return
	}
	if v.reg.text == "" {
		return
	}
	if after && len(b.lines[b.cur.Line]) > 0 {
		b.cur.Col++
	}
	start := b.cur
	b.Insert(strings.Repeat(v.reg.text, n))
	b.cur.Col--
	if strings.Contains(v.reg.text, "\n") {
		b.cur = start
	}
}

// replace puts text in place of the n clusters from the cursor, and nothing when the line has fewer.
func (b *Buffer) replace(n int, text string) {
	line := b.lines[b.cur.Line]
	if b.cur.Col+n > len(line) {
		return
	}
	end := b.cur.Col + n
	b.lines[b.cur.Line] = clusters(lineText(line[:b.cur.Col]) + strings.Repeat(text, n) + lineText(line[end:]))
	b.toCol(end - 1)
}

// toggleCase switches upper and lower case in the n clusters from the cursor, and moves past them.
func (b *Buffer) toggleCase(n int) {
	line := b.lines[b.cur.Line]
	end := min(b.cur.Col+n, len(line))
	for i := b.cur.Col; i < end; i++ {
		line[i].Text = strings.Map(func(r rune) rune {
			if unicode.IsUpper(r) {
				return unicode.ToLower(r)
			}
			return unicode.ToUpper(r)
		}, line[i].Text)
	}
	b.toCol(end)
}

// join joins n lines from the cursor's into one, as vim's J: each joined line loses its indent, and a
// space goes between unless one is there already, the joined line is empty or starts with ). The cursor
// goes where the last line joined.
func (b *Buffer) join(n int) {
	last := min(b.cur.Line+n-1, len(b.lines)-1)
	if last == b.cur.Line {
		return
	}
	joined := slices.Clone(b.lines[b.cur.Line])
	at := 0
	for l := b.cur.Line + 1; l <= last; l++ {
		next := b.lines[l][b.indent(l):]
		at = len(joined)
		if len(joined) > 0 && !spaceOrTab(joined[len(joined)-1]) && len(next) > 0 && !strings.HasPrefix(next[0].Text, ")") {
			joined = append(joined, clusters(" ")...)
		}
		joined = append(joined, next...)
	}
	b.lines = slices.Replace(b.lines, b.cur.Line, last+1, clusters(lineText(joined)))
	b.toCol(at)
}
