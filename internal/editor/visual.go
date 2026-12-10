package editor

import "strings"

// Selection is the text visual mode selects: from From through To, or every line from From's to To's.
type Selection struct {
	From, To Cursor
	Lines    bool
}

// Has is whether the selection takes the cluster at col of line, or, past the end of a line, its line break.
func (s Selection) Has(line, col int) bool {
	if s.Lines {
		return s.From.Line <= line && line <= s.To.Line
	}
	at := Cursor{Line: line, Col: col}
	return !before(at, s.From) && !before(s.To, at)
}

// Selected is the selection of visual mode; false in the other modes.
func (v *Vim) Selected(b *Buffer) (Selection, bool) {
	if v.mode != Visual && v.mode != VisualLine {
		return Selection{}, false
	}
	from, to := v.anchor, b.cur
	if before(to, from) {
		from, to = to, from
	}
	return Selection{From: from, To: to, Lines: v.mode == VisualLine}, true
}

// visualOps are the keys that act on the selection: x is d.
const visualOps = operators + "x"

func parseVisual(keys []rune) (command, parsed) {
	var c command
	c.count, keys = readCount(keys)
	switch {
	case len(keys) == 0:
		return c, incomplete
	case strings.ContainsRune(visualOps, keys[0]) && len(keys) == 1:
		c.op = keys[0]
		if c.op == 'x' {
			c.op = 'd'
		}
		c.what = "selection"
		return c, complete
	case strings.ContainsRune("vV/", keys[0]) && len(keys) == 1:
		c.what = string(keys[0])
		return c, complete
	}
	return c.readMotion(keys)
}

// runVisual runs a command in visual mode: a motion moves the end of the selection, and an operator acts
// on the selection and goes back to normal mode.
func (v *Vim) runVisual(b *Buffer, c command, width int) {
	if c.op == 0 {
		v.run(b, c, width)
		return
	}
	sel, _ := v.Selected(b)
	s := b.spanOfSelection(sel)
	r := regionOf(s)
	v.mode = Normal
	v.operateTimes(b, c, s)
	if c.op != 'y' {
		v.last, v.recording = edit{cmd: c, region: &r}, v.mode == Insert
	}
}

// visual enters visual mode m from normal mode, switches to it from the other visual mode, and leaves it
// for normal mode when in it already.
func (v *Vim) visual(b *Buffer, m Mode) {
	switch v.mode {
	case Normal:
		v.anchor = b.cur
		v.mode = m
	case m:
		v.mode = Normal
	default:
		v.mode = m
	}
}

// operateTimes runs an operator on the span; > and < shift the lines count times over.
func (v *Vim) operateTimes(b *Buffer, c command, s span) {
	if c.op == '>' || c.op == '<' {
		b.shift(s, c.op == '>', c.times())
		return
	}
	v.operate(b, c.op, s)
}

// spanOfSelection is the span of the selected text; a selection that ends on an empty line takes its line
// break too, as in vim.
func (b *Buffer) spanOfSelection(sel Selection) span {
	if sel.Lines {
		return span{from: sel.From, to: sel.To, lines: true}
	}
	if len(b.lines[sel.To.Line]) == 0 && sel.To.Line+1 < len(b.lines) {
		return span{from: sel.From, to: Cursor{Line: sel.To.Line + 1}}
	}
	return b.spanOf(sel.From, sel.To, inclusive)
}

// region is how much a visual selection took, for . to take as much again from the cursor: as many lines,
// and on one line as many clusters, or on more lines up to the same column.
type region struct {
	lines  bool
	height int
	width  int
}

func regionOf(s span) region {
	r := region{lines: s.lines, height: s.to.Line - s.from.Line, width: s.to.Col}
	if r.height == 0 {
		r.width = s.to.Col - s.from.Col
	}
	return r
}

// at is the span the region takes from the cursor. With fewer lines left than it took, its end can come
// before the cursor on the last line; it then takes from there through the cursor, as vim does.
func (r region) at(b *Buffer) span {
	last := min(b.cur.Line+r.height, len(b.lines)-1)
	if r.lines {
		return span{from: b.cur, to: Cursor{Line: last}, lines: true}
	}
	end := Cursor{Line: last, Col: r.width}
	if r.height == 0 {
		end.Col += b.cur.Col
	}
	end.Col = min(end.Col, len(b.lines[last]))
	if before(end, b.cur) {
		return b.spanOf(b.cur, Cursor{Line: last, Col: max(end.Col-1, 0)}, inclusive)
	}
	return span{from: b.cur, to: end}
}
