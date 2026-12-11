package editor

import (
	"math/big"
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

func timesWithin(n, size int) int {
	return max(min(n, maxRepeated/max(size, 1)), 1)
}

func (v *Vim) yank(b *Buffer, s span) {
	v.reg = register{text: b.text(s), lines: s.lines}
}

// put leaves the cursor on the last character put, or at the start of what it put when that takes more
// than one line.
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

func (b *Buffer) replace(n int, text string) {
	line := b.lines[b.cur.Line]
	if b.cur.Col+n > len(line) {
		return
	}
	end := b.cur.Col + n
	b.lines[b.cur.Line] = clusters(lineText(line[:b.cur.Col]) + strings.Repeat(text, n) + lineText(line[end:]))
	b.toCol(end - 1)
}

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

// addToNumber is vim's Ctrl+A on decimal numbers. As in vim, a minus right before the digits makes the number
// negative even after another number, as in a date, and a number that starts with a zero keeps its width.
func (b *Buffer) addToNumber(n int) {
	line := b.lines[b.cur.Line]
	if inHexOrBinary(line, b.cur.Col) {
		return
	}
	start := b.cur.Col
	for start < len(line) && !digit(line[start]) {
		start++
	}
	for start > 0 && start < len(line) && digit(line[start-1]) {
		start--
	}
	end := start
	for end < len(line) && digit(line[end]) {
		end++
	}
	if start == end || inHexOrBinary(line, start) {
		return
	}
	digits := lineText(line[start:end])
	var number big.Int
	number.SetString(digits, 10)
	if start > 0 && line[start-1].Text == "-" {
		start--
		number.Neg(&number)
	}
	number.Add(&number, big.NewInt(int64(n)))
	text := new(big.Int).Abs(&number).String()
	if digits[0] == '0' && len(text) < len(digits) {
		text = strings.Repeat("0", len(digits)-len(text)) + text
	}
	if number.Sign() < 0 {
		text = "-" + text
	}
	b.lines[b.cur.Line] = clusters(lineText(line[:start]) + text + lineText(line[end:]))
	b.toCol(start + len(text) - 1)
}

// inHexOrBinary is whether the cluster at col is part of a hexadecimal number written with 0x or a binary
// one written with 0b, which Ctrl+A leaves as it is. A 0 right after a letter or a digit ends a word or
// another number, as in 800x600, and starts no such number.
func inHexOrBinary(line []Cluster, col int) bool {
	for i := 0; i < len(line); i++ {
		end := hexOrBinaryEnd(line, i)
		if i <= col && col < end {
			return true
		}
		i = max(i, end-1)
	}
	return false
}

// hexOrBinaryEnd is where the hexadecimal or binary number that starts at i ends, or i when none starts there.
func hexOrBinaryEnd(line []Cluster, i int) int {
	if i+2 >= len(line) || line[i].Text != "0" || i > 0 && alphanumeric(line[i-1]) {
		return i
	}
	digits := "0123456789abcdefABCDEF"
	switch line[i+1].Text {
	case "x", "X":
	case "b", "B":
		digits = "01"
	default:
		return i
	}
	end := i + 2
	for end < len(line) && len(line[end].Text) == 1 && strings.Contains(digits, line[end].Text) {
		end++
	}
	if end == i+2 {
		return i
	}
	return end
}

func alphanumeric(c Cluster) bool {
	return len(c.Text) == 1 && (digit(c) || 'a' <= c.Text[0] && c.Text[0] <= 'z' || 'A' <= c.Text[0] && c.Text[0] <= 'Z')
}

func digit(c Cluster) bool { return len(c.Text) == 1 && '0' <= c.Text[0] && c.Text[0] <= '9' }

// join is vim's J. The cursor goes where the last line joined.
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
