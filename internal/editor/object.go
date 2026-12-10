package editor

// An object finds the text around the cursor an operator takes after i (inner) or a (around), n times over
// for a count. It returns the start of that text and the place after it.
type object func(b *Buffer, around bool, n int) (from, to Cursor, ok bool)

var objects = map[rune]object{
	'w': words(classOf),
	'W': words(func(c Cluster) charClass {
		if classOf(c) == blank {
			return blank
		}
		return word
	}),
	'"':  quoted(`"`),
	'\'': quoted(`'`),
	'(':  bracketed("(", ")"),
	')':  bracketed("(", ")"),
	'[':  bracketed("[", "]"),
	']':  bracketed("[", "]"),
	'{':  bracketed("{", "}"),
	'}':  bracketed("{", "}"),
}

// words takes the run of clusters of one class the cursor is on, and nothing on an empty line. Around a word
// it takes the blanks after it too, or the blanks before it when none follow; around blanks it takes the
// word after them too. Each count after the first takes the next run, or around, the next word with the
// blanks between, up to the end of the line.
func words(class func(Cluster) charClass) object {
	return func(b *Buffer, around bool, n int) (Cursor, Cursor, bool) {
		line := b.lines[b.cur.Line]
		if len(line) == 0 {
			return b.cur, b.cur, true
		}
		run := func(at int) (start, end int) {
			start, end = at, at
			for start > 0 && class(line[start-1]) == class(line[at]) {
				start--
			}
			for end < len(line) && class(line[end]) == class(line[at]) {
				end++
			}
			return start, end
		}
		start, end := run(b.cur.Col)
		if around {
			switch {
			case class(line[start]) == blank && end < len(line):
				_, end = run(end)
			case end < len(line) && class(line[end]) == blank:
				_, end = run(end)
			case start > 0 && class(line[start-1]) == blank:
				start, _ = run(start - 1)
			}
		}
		for ; n > 1 && end < len(line); n-- {
			first := class(line[end])
			_, end = run(end)
			if around && end < len(line) && (first == blank) != (class(line[end]) == blank) {
				_, end = run(end)
			}
		}
		return Cursor{Line: b.cur.Line, Col: start}, Cursor{Line: b.cur.Line, Col: end}, true
	}
}

// quoted takes the text between the quotes nearest the cursor on either side, on its line; between two pairs
// that is the text between them, as in vim. On a quote it takes the pair that quote opens or closes,
// counting from the start of the line, and before the first quote the first pair. A quote after a
// backslash is text. Around it takes the quotes, and the blanks after them,
// or before them when none follow. Inside with a count of 2 or more, it takes the quotes but no blanks, as
// vim does.
func quoted(q string) object {
	return func(b *Buffer, around bool, n int) (Cursor, Cursor, bool) {
		line := b.lines[b.cur.Line]
		var quotes []int
		for i, c := range line {
			if c.Text == q && (i == 0 || line[i-1].Text != `\`) {
				quotes = append(quotes, i)
			}
		}
		k := 0
		for k < len(quotes) && quotes[k] < b.cur.Col {
			k++
		}
		var open, close int
		switch onQuote := k < len(quotes) && quotes[k] == b.cur.Col; {
		case onQuote && k%2 == 0 && k+1 < len(quotes):
			open, close = quotes[k], quotes[k+1]
		case onQuote && k%2 == 1, !onQuote && k > 0 && k < len(quotes):
			open, close = quotes[k-1], quotes[k]
		case !onQuote && k == 0 && len(quotes) >= 2:
			open, close = quotes[0], quotes[1]
		default:
			return b.cur, b.cur, false
		}
		at := func(col int) Cursor { return Cursor{Line: b.cur.Line, Col: col} }
		switch {
		case !around && n > 1:
			return at(open), at(close + 1), true
		case !around:
			return at(open + 1), at(close), true
		}
		start, end := open, close+1
		blankAt := func(i int) bool { return i >= 0 && i < len(line) && classOf(line[i]) == blank }
		if blankAt(end) {
			for blankAt(end) {
				end++
			}
		} else {
			for blankAt(start - 1) {
				start--
			}
		}
		return at(start), at(end), true
	}
}

// bracketed takes the text between the open bracket the cursor is in or on and its close, or else between
// the first pair after the cursor on its line; each count after the first goes out to the pair around it.
// Inside, a bracket that ends its line and one with only blanks before it leave their line breaks out, so
// the lines between are taken whole.
func bracketed(open, close string) object {
	return func(b *Buffer, around bool, n int) (Cursor, Cursor, bool) {
		o, ok := b.enclosing(open, close)
		if !ok {
			o, ok = b.nextOnLine(open)
		}
		for ; ok && n > 1; n-- {
			o, ok = b.openBefore(o, open, close)
		}
		if !ok {
			return b.cur, b.cur, false
		}
		c, ok := b.matching(o, open, close)
		if !ok {
			return b.cur, b.cur, false
		}
		if around {
			return o, Cursor{Line: c.Line, Col: c.Col + 1}, true
		}
		from := Cursor{Line: o.Line, Col: o.Col + 1}
		if from.Col == len(b.lines[o.Line]) && o.Line < c.Line {
			from = Cursor{Line: o.Line + 1}
		}
		to := c
		if c.Col <= b.indent(c.Line) && c.Line > from.Line {
			to = Cursor{Line: c.Line}
		}
		return from, to, true
	}
}

func (b *Buffer) enclosing(open, close string) (Cursor, bool) {
	if b.textAt(b.cur) == open {
		return b.cur, true
	}
	return b.openBefore(b.cur, open, close)
}

// openBefore finds the open bracket before p that no close between them pairs with.
func (b *Buffer) openBefore(p Cursor, open, close string) (Cursor, bool) {
	depth := 0
	for b.back(&p) {
		switch b.textAt(p) {
		case close:
			depth++
		case open:
			if depth == 0 {
				return p, true
			}
			depth--
		}
	}
	return p, false
}

func (b *Buffer) nextOnLine(open string) (Cursor, bool) {
	for i := b.cur.Col; i < len(b.lines[b.cur.Line]); i++ {
		if b.lines[b.cur.Line][i].Text == open {
			return Cursor{Line: b.cur.Line, Col: i}, true
		}
	}
	return b.cur, false
}

func (b *Buffer) matching(o Cursor, open, close string) (Cursor, bool) {
	depth := 0
	for p := o; b.forth(&p); {
		switch b.textAt(p) {
		case open:
			depth++
		case close:
			if depth == 0 {
				return p, true
			}
			depth--
		}
	}
	return o, false
}

func (b *Buffer) textAt(p Cursor) string {
	if p.Col >= len(b.lines[p.Line]) {
		return ""
	}
	return b.lines[p.Line][p.Col].Text
}

// back and forth step to the cluster before or after p, across lines; false at either end of the text.
func (b *Buffer) back(p *Cursor) bool {
	for {
		switch {
		case p.Col > 0:
			p.Col--
			return true
		case p.Line == 0:
			return false
		}
		p.Line--
		p.Col = len(b.lines[p.Line])
	}
}

func (b *Buffer) forth(p *Cursor) bool {
	for {
		switch {
		case p.Col+1 < len(b.lines[p.Line]):
			p.Col++
			return true
		case p.Line == len(b.lines)-1:
			return false
		}
		p.Line++
		p.Col = -1
	}
}
