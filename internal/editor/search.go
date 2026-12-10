package editor

import "slices"

// search is text to find, as typed: no pattern. A whole word search, from *, finds it only where no
// letter of the same kind joins it on either side.
type search struct {
	text  string
	whole bool
}

// query is the search being typed after /, shown on the bottom row until Enter or Esc.
type query struct {
	text  []rune
	count int
}

// Prompt is the search being typed after /, as the bottom row shows it.
func (v *Vim) Prompt() (string, bool) {
	if v.query == nil {
		return "", false
	}
	return "/" + string(v.query.text), true
}

// queryKey types a key into the search: Enter finds the text, with nothing typed the last text searched,
// and Backspace with nothing typed ends the search, as Ctrl+C does.
func (v *Vim) queryKey(b *Buffer, k rune, width int) {
	q := v.query
	switch {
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

// find goes to the nth match after the cursor, or before it, going round past either end of the text.
func find(m *moving, forward bool) (Cursor, bool) {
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

// matches are the places the search text starts, in the order of the text.
func (b *Buffer) matches(s search) []Cursor {
	pattern := clusters(s.text)
	var out []Cursor
	if len(pattern) == 0 {
		return nil
	}
	for li, line := range b.lines {
		for col := 0; col+len(pattern) <= len(line); col++ {
			if b.matchesAt(line, col, pattern, s.whole) {
				out = append(out, Cursor{Line: li, Col: col})
			}
		}
	}
	return out
}

func (b *Buffer) matchesAt(line []Cluster, col int, pattern []Cluster, whole bool) bool {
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
