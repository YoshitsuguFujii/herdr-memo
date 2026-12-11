package editor

import "strings"

// Selection is the text visual mode selects: from From through To, every line from From's to To's, or a
// rectangle on those lines.
type Selection struct {
	From, To Cursor
	Lines    bool
	// block is set for a rectangle: on each of its lines, the clusters from the first up to the second.
	block []clusterRange
	// left and right are the first and last screen columns of a rectangle, counted from the start of a line.
	left, right int
}

type clusterRange struct{ from, to int }

// Has is whether the selection takes the cluster at col of line, or, past the end of a line, its line break.
func (s Selection) Has(line, col int) bool {
	switch {
	case s.block != nil:
		i := line - s.From.Line
		return 0 <= i && i < len(s.block) && s.block[i].from <= col && col < s.block[i].to
	case s.Lines:
		return s.From.Line <= line && line <= s.To.Line
	}
	at := Cursor{Line: line, Col: col}
	return !before(at, s.From) && !before(s.To, at)
}

func (v *Vim) Selected(b *Buffer) (Selection, bool) {
	switch v.mode {
	case Normal, Insert:
		return Selection{}, false
	case VisualBlock:
		anchorLeft, anchorRight := b.cells(v.anchor)
		curLeft, curRight := b.cells(b.cur)
		top, bottom := min(v.anchor.Line, b.cur.Line), max(v.anchor.Line, b.cur.Line)
		return b.rectangle(top, bottom, min(anchorLeft, curLeft), max(anchorRight, curRight)), true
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
	case strings.ContainsRune("vV/"+string(CtrlV), keys[0]) && len(keys) == 1:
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
	if c.op == '>' || c.op == '<' {
		// As vim's vnoremap > >gv does.
		anchor, cur := v.anchor, b.cur
		v.operateOnSelected(b, c, sel)
		v.anchor, b.cur = b.within(anchor), b.within(cur)
		return &r
	}
	// vim's c on a rectangle changes each of its lines, which is not supported: rather than change the
	// rectangle as one piece, c does nothing.
	if sel.block != nil && c.op == 'c' {
		return nil
	}
	v.endVisual(b)
	v.operateOnSelected(b, c, sel)
	return &r
}

// operateOnSelected runs an operator on the text a selection takes. > and < take whole lines of any selection.
func (v *Vim) operateOnSelected(b *Buffer, c command, sel Selection) {
	if sel.block != nil && c.op != '>' && c.op != '<' {
		v.operateOnBlock(b, c.op, sel)
		return
	}
	v.operateOnSpan(b, c, b.spanOfSelection(sel, c.op))
}

// operateOnBlock deletes or yanks a rectangle. It takes the text of each of its lines, joined with line breaks,
// which p puts as characters: putting it back as a rectangle is not supported.
func (v *Vim) operateOnBlock(b *Buffer, op rune, sel Selection) {
	var taken []string
	took := false
	for i, r := range sel.block {
		taken = append(taken, lineText(b.lines[sel.From.Line+i][r.from:r.to]))
		took = took || r.from < r.to
	}
	b.cur, b.goalX = sel.From, -1
	if !took {
		return
	}
	v.reg = register{text: strings.Join(taken, "\n")}
	if op == 'y' {
		if v.Copy != nil {
			v.Copy(v.reg.text)
		}
		return
	}
	for i, r := range sel.block {
		line := b.lines[sel.From.Line+i]
		b.lines[sel.From.Line+i] = clusters(lineText(line[:r.from]) + lineText(line[r.to:]))
	}
}

// rectangle selects the clusters drawn in screen columns left through right of each line from top to bottom.
// A wide cluster the edge cuts through is taken whole.
func (b *Buffer) rectangle(top, bottom, left, right int) Selection {
	sel := Selection{left: left, right: right}
	for l := top; l <= bottom; l++ {
		line := b.lines[l]
		r := clusterRange{from: -1, to: len(line)}
		x := 0
		for i, c := range line {
			if x > right {
				r.to = i
				break
			}
			if r.from < 0 && x+c.Width > left {
				r.from = i
			}
			x += c.Width
		}
		if r.from < 0 {
			r.from = r.to
		}
		sel.block = append(sel.block, r)
	}
	sel.From = Cursor{Line: top, Col: sel.block[0].from}
	sel.To = Cursor{Line: bottom, Col: sel.block[len(sel.block)-1].to}
	return sel
}

// cells are the first and last screen columns of the cluster at c, counted from the start of its line. Past
// the end of the line, they are the one cell the cursor takes there.
func (b *Buffer) cells(c Cursor) (first, last int) {
	line := b.lines[c.Line]
	for _, cl := range line[:c.Col] {
		first += cl.Width
	}
	if c.Col < len(line) {
		return first, first + line[c.Col].Width - 1
	}
	return first, first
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

// endVisual is the one way out of a visual mode.
func (v *Vim) endVisual(b *Buffer) {
	v.lastVisual = visualEnds{mode: v.mode, anchor: v.anchor, cur: b.cur}
	v.mode = Normal
}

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
// and on one line as many clusters, or on more lines up to the same column, or a rectangle as wide.
type region struct {
	lines         bool
	linesBelow    int
	clustersAfter int
	endCol        int
	// columns is the width of a rectangle in screen columns; 0 for other selections.
	columns int
}

func regionOf(sel Selection) region {
	r := region{lines: sel.Lines, linesBelow: sel.To.Line - sel.From.Line}
	switch {
	case sel.block != nil:
		r.columns = sel.right - sel.left + 1
	case r.linesBelow == 0:
		r.clustersAfter = sel.To.Col - sel.From.Col
	default:
		r.endCol = sel.To.Col
	}
	return r
}

// at is the selection the region takes from the cursor. With fewer lines left than it took, its end can come
// before the cursor on the last line; it then takes from there through the cursor, as vim does.
func (r region) at(b *Buffer) Selection {
	last := min(b.cur.Line+r.linesBelow, len(b.lines)-1)
	if r.columns > 0 {
		left, _ := b.cells(b.cur)
		return b.rectangle(b.cur.Line, last, left, left+r.columns-1)
	}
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
