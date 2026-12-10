package editor

import (
	"slices"
	"strings"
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

// operate runs operator op (d, c or y) on the span.
func (v *Vim) operate(b *Buffer, op rune, s span) {
	switch op {
	case 'y':
		v.yank(b, s)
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
	}
}

func (v *Vim) yank(b *Buffer, s span) {
	v.reg = register{text: b.text(s), lines: s.lines}
}

// put puts the register n times. It leaves the cursor on the last character put, or on the first line put.
func (v *Vim) put(b *Buffer, after bool, n int) {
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
	b.Insert(strings.Repeat(v.reg.text, n))
	b.cur.Col--
}
