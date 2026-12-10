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
	case keys[0] == 'i' || keys[0] == 'a':
		return c.readObject(keys)
	}
	return c.readMotion(keys)
}

// selectObject selects what an operator takes with the object, whichever visual mode it is typed in: whole
// lines when the operator takes whole lines, characters otherwise.
func (v *Vim) selectObject(b *Buffer, obj object, around bool, n int) {
	from, to, ok := obj(b, around, n)
	if !ok || from == to {
		return
	}
	s := b.spanOf(from, to, exclusive)
	if s.lines {
		v.anchor, b.cur, v.mode = s.from, s.to, VisualLine
		return
	}
	// The selection takes the character at its end, so it ends one before the span does. At the end of an
	// empty line it stays there and takes that line's break as well.
	if s.to.Col > 0 {
		s.to.Col--
	}
	v.anchor, b.cur, v.mode = s.from, s.to, Visual
}

func (v *Vim) operateOnSelection(b *Buffer, c command, sel Selection) *region {
	r := regionOf(sel)
	mode, anchor, cur := v.mode, v.anchor, b.cur
	v.endVisual(b)
	v.operateOnSpan(b, c, b.spanOfSelection(sel, c.op))
	if c.op == '>' || c.op == '<' {
		// As vim's vnoremap > >gv does: the shift keeps the selection, so another > shifts it one step more.
		v.mode, v.anchor, b.cur = mode, b.within(anchor), b.within(cur)
	}
	return &r
}

func (v *Vim) toggleVisual(b *Buffer, m Mode) {
	switch v.mode {
	case Normal:
		v.anchor = b.cur
		v.mode = m
	case m:
		v.endVisual(b)
	default:
		v.mode = m
	}
}

// visualEnds is where a visual mode's selection was when it ended. Its mode is Normal until a visual mode
// has been left once.
type visualEnds struct {
	mode        Mode
	anchor, cur Cursor
}

// endVisual is the one way out of a visual mode; it keeps the selection for gv.
func (v *Vim) endVisual(b *Buffer) {
	v.lastVisual = visualEnds{mode: v.mode, anchor: v.anchor, cur: b.cur}
	v.mode = Normal
}

// reselect is vim's gv: the selection of the last visual mode, with its ends brought inside text that has
// changed since.
func (v *Vim) reselect(b *Buffer) {
	if v.lastVisual.mode == Normal {
		return
	}
	v.mode = v.lastVisual.mode
	v.anchor, b.cur = b.within(v.lastVisual.anchor), b.within(v.lastVisual.cur)
}

func (v *Vim) operateOnSpan(b *Buffer, c command, s span) {
	if c.op == '>' || c.op == '<' {
		b.shift(s, c.op == '>', c.times())
		return
	}
	v.operate(b, c.op, s)
}

func (b *Buffer) spanOfSelection(sel Selection, op rune) span {
	if sel.Lines || op == '>' || op == '<' {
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
	lines         bool
	linesBelow    int
	clustersAfter int
	endCol        int
}

func regionOf(sel Selection) region {
	r := region{lines: sel.Lines, linesBelow: sel.To.Line - sel.From.Line}
	if r.linesBelow == 0 {
		r.clustersAfter = sel.To.Col - sel.From.Col
	} else {
		r.endCol = sel.To.Col
	}
	return r
}

// at is the selection the region takes from the cursor. With fewer lines left than it took, its end can come
// before the cursor on the last line; it then takes from there through the cursor, as vim does.
func (r region) at(b *Buffer) Selection {
	last := min(b.cur.Line+r.linesBelow, len(b.lines)-1)
	end := Cursor{Line: last, Col: r.endCol}
	if r.linesBelow == 0 {
		end.Col = b.cur.Col + r.clustersAfter
	}
	end.Col = min(end.Col, max(len(b.lines[last])-1, 0))
	if before(end, b.cur) {
		return Selection{From: end, To: b.cur, Lines: r.lines}
	}
	return Selection{From: b.cur, To: end, Lines: r.lines}
}
