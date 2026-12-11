package editor

import (
	"slices"
	"strings"
)

// search is text to find, as typed: no pattern. A whole word search, from *, finds it only where no
// letter of the same kind joins it on either side.
type search struct {
	text  string
	whole bool
}

// query is the search being typed after /, or the command line after :, shown on the bottom row until Enter
// or Esc.
type query struct {
	text  []rune
	count int
	// commandLine is set for the line after :, which Enter gives to the caller to run.
	commandLine bool
}

func (v *Vim) Prompt() (string, bool) {
	if v.query == nil {
		return "", false
	}
	if v.query.commandLine {
		return ":" + string(v.query.text), true
	}
	return "/" + string(v.query.text), true
}

// TakeCommandLine is the line given with Enter after :, once; "" when there is none. The caller runs it.
func (v *Vim) TakeCommandLine() string {
	line := v.commandLineToRun
	v.commandLineToRun = ""
	return line
}

func (v *Vim) queryKey(b *Buffer, k rune, width int) {
	q := v.query
	switch {
	case k == Enter && q.commandLine:
		v.query = nil
		v.commandLineToRun = strings.TrimSpace(string(q.text))
	case k == Enter:
		v.query = nil
		if len(q.text) > 0 {
			v.search = search{text: string(q.text)}
		}
		v.run(b, command{count: q.count, what: "n"}, width)
	case k == CtrlC, k == Backspace && len(q.text) == 0:
		v.query = nil
	case k == Backspace:
		q.text = q.text[:len(q.text)-1]
	case k >= ' ':
		q.text = append(q.text, k)
	}
}

// litSearch is vim's incsearch and hlsearch.
func (v *Vim) litSearch() search {
	switch {
	case v.query != nil && !v.query.commandLine:
		return search{text: string(v.query.text)}
	case !v.lit:
		return search{}
	}
	return v.search
}

// Unlit, the text is not compared: making it into one string takes as long as the memo is.
func (v *Vim) lightOutIfChanged(b *Buffer, change func()) {
	if !v.lit {
		change()
		return
	}
	before := b.String()
	change()
	if b.String() != before {
		v.lit = false
	}
}

// Matched is which clusters of a line the lit search matches, nil when none does. It takes one line, so a
// screen that asks only for the lines it draws looks through no more than a screenful.
func (v *Vim) Matched(b *Buffer, line int) []bool {
	s := v.litSearch()
	pattern := clusters(s.text)
	if len(pattern) == 0 {
		return nil
	}
	l := b.lines[line]
	var out []bool
	for _, col := range matchesIn(l, pattern, s.whole) {
		if out == nil {
			out = make([]bool, len(l))
		}
		for i := range pattern {
			out[col+i] = true
		}
	}
	return out
}

// find goes to the nth match after the cursor, or before it, going round past either end of the text.
func find(m *motionInput, forward bool) (Cursor, bool) {
	count := len(m.found)
	if count == 0 {
		return m.cur, false
	}
	if forward {
		after := slices.IndexFunc(m.found, func(c Cursor) bool { return before(m.cur, c) })
		if after < 0 {
			after = count
		}
		return m.found[(after+m.n-1)%count], true
	}
	upTo := slices.IndexFunc(m.found, func(c Cursor) bool { return !before(c, m.cur) })
	if upTo < 0 {
		upTo = count
	}
	return m.found[((upTo-m.n)%count+count)%count], true
}

func (b *Buffer) matches(s search) []Cursor {
	pattern := clusters(s.text)
	var out []Cursor
	if len(pattern) == 0 {
		return nil
	}
	for li, line := range b.lines {
		for _, col := range matchesIn(line, pattern, s.whole) {
			out = append(out, Cursor{Line: li, Col: col})
		}
	}
	return out
}

func matchesIn(line []Cluster, pattern []Cluster, whole bool) []int {
	var out []int
	for col := 0; col+len(pattern) <= len(line); col++ {
		if matchesAt(line, col, pattern, whole) {
			out = append(out, col)
		}
	}
	return out
}

func matchesAt(line []Cluster, col int, pattern []Cluster, whole bool) bool {
	for i, p := range pattern {
		if line[col+i].Text != p.Text {
			return false
		}
	}
	if !whole {
		return true
	}
	end := col + len(pattern)
	joins := func(i int, c Cluster) bool { return i >= 0 && i < len(line) && classOf(line[i]) == classOf(c) }
	return !joins(col-1, pattern[0]) && !joins(end, pattern[len(pattern)-1])
}

// wordAtCursor is the word * searches for, and where it starts: the run of letters of one kind the cursor
// is on, or the first one after it on the line. Punctuation is found anywhere, a word only whole.
func (b *Buffer) wordAtCursor() (search, int, bool) {
	line := b.lines[b.cur.Line]
	col := b.cur.Col
	for col < len(line) && classOf(line[col]) == blank {
		col++
	}
	if col == len(line) {
		return search{}, 0, false
	}
	start, end := col, col
	class := classOf(line[col])
	for start > 0 && classOf(line[start-1]) == class {
		start--
	}
	for end < len(line) && classOf(line[end]) == class {
		end++
	}
	return search{text: lineText(line[start:end]), whole: class != punctuation}, start, true
}
