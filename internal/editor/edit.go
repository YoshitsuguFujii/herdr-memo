package editor

import "strings"

// Keys the editor takes besides characters, as the control characters a terminal sends for them.
const (
	Enter     rune = '\r'
	Tab       rune = '\t'
	Backspace rune = 0x7f
	// Delete deletes the character after the cursor, as Ctrl+D does.
	Delete rune = 0x04
	CtrlR  rune = 0x12
	// CtrlC goes to normal mode as Esc does, but never leaves the memo.
	CtrlC rune = 0x03
)

// Type edits the text as a key typed without vim keys, or in insert mode, does. It reports whether the key
// is one that edits; Tab inserts two spaces.
func (b *Buffer) Type(k rune) bool {
	switch {
	case k == Enter:
		b.Insert("\n")
	case k == Tab:
		b.Insert("  ")
	case k == Backspace:
		b.Backspace()
	case k == Delete:
		b.Delete()
	case k < ' ':
		return false
	default:
		b.Insert(string(k))
	}
	return true
}

// Cursor is a position between clusters: before cluster Col of line Line.
type Cursor struct {
	Line, Col int
}

func (b *Buffer) Cursor() Cursor { return b.cur }

func lineText(line []Cluster) string {
	var sb strings.Builder
	for _, c := range line {
		sb.WriteString(c.Text)
	}
	return sb.String()
}

// Clusters are rebuilt from the joined text, so a combining mark typed after a letter joins that letter.
func (b *Buffer) Insert(text string) {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	line := b.lines[b.cur.Line]
	before, after := lineText(line[:b.cur.Col]), lineText(line[b.cur.Col:])
	parts := strings.Split(text, "\n")
	newLines := make([][]Cluster, len(parts))
	for i, p := range parts {
		switch {
		case len(parts) == 1:
			p = before + p + after
		case i == 0:
			p = before + p
		case i == len(parts)-1:
			p += after
		}
		newLines[i] = clusters(p)
	}
	last := parts[len(parts)-1]
	if len(parts) == 1 {
		last = before + last
	}
	b.lines = append(b.lines[:b.cur.Line], append(newLines, b.lines[b.cur.Line+1:]...)...)
	b.cur = Cursor{Line: b.cur.Line + len(parts) - 1, Col: len(clusters(last))}
	b.goalX = -1
}

func (b *Buffer) Backspace() {
	switch {
	case b.cur.Col > 0:
		line := b.lines[b.cur.Line]
		b.lines[b.cur.Line] = append(line[:b.cur.Col-1:b.cur.Col-1], line[b.cur.Col:]...)
		b.cur.Col--
	case b.cur.Line > 0:
		prev := b.lines[b.cur.Line-1]
		col := len(prev)
		b.lines[b.cur.Line-1] = clusters(lineText(prev) + lineText(b.lines[b.cur.Line]))
		b.lines = append(b.lines[:b.cur.Line], b.lines[b.cur.Line+1:]...)
		b.cur = Cursor{Line: b.cur.Line - 1, Col: col}
	}
	b.goalX = -1
}

func (b *Buffer) Delete() {
	line := b.lines[b.cur.Line]
	switch {
	case b.cur.Col < len(line):
		b.lines[b.cur.Line] = append(line[:b.cur.Col:b.cur.Col], line[b.cur.Col+1:]...)
	case b.cur.Line < len(b.lines)-1:
		b.lines[b.cur.Line] = clusters(lineText(line) + lineText(b.lines[b.cur.Line+1]))
		b.lines = append(b.lines[:b.cur.Line+1], b.lines[b.cur.Line+2:]...)
	}
	b.goalX = -1
}

func (b *Buffer) Left() {
	if b.cur.Col > 0 {
		b.cur.Col--
	} else if b.cur.Line > 0 {
		b.cur.Line--
		b.cur.Col = len(b.lines[b.cur.Line])
	}
	b.goalX = -1
}

func (b *Buffer) Right() {
	if b.cur.Col < len(b.lines[b.cur.Line]) {
		b.cur.Col++
	} else if b.cur.Line < len(b.lines)-1 {
		b.cur = Cursor{Line: b.cur.Line + 1}
	}
	b.goalX = -1
}

func (b *Buffer) LineStart() { b.cur.Col, b.goalX = 0, -1 }
func (b *Buffer) LineEnd()   { b.cur.Col, b.goalX = len(b.lines[b.cur.Line]), -1 }

// Up and Down move by screen rows, not logical lines, keeping the column the cursor started from.
func (b *Buffer) Up(width int)   { b.moveRows(width, -1) }
func (b *Buffer) Down(width int) { b.moveRows(width, 1) }

func (b *Buffer) moveRows(width, delta int) {
	rows := b.Rows(width)
	ri, x := b.cursorRow(rows)
	if b.goalX < 0 {
		b.goalX = x
	}
	target := ri + delta
	if target < 0 || target >= len(rows) {
		return
	}
	r := rows[target]
	line := b.lines[r.Line]
	col, used := r.Start, 0
	for col < r.End && used+line[col].Width <= b.goalX {
		used += line[col].Width
		col++
	}
	// Stay before the last cluster of a wrapped row, or the cursor would show on the next row.
	if col == r.End && r.End < len(line) && col > r.Start {
		col--
	}
	b.cur = Cursor{Line: r.Line, Col: col}
}

// Screen returns the cursor's index among Rows(width) and its column in cells.
func (b *Buffer) Screen(width int) (row, x int) { return b.cursorRow(b.Rows(width)) }

func (b *Buffer) cursorRow(rows []Row) (int, int) {
	for i, r := range rows {
		if r.Line != b.cur.Line || b.cur.Col < r.Start {
			continue
		}
		lastOfLine := i == len(rows)-1 || rows[i+1].Line != r.Line
		if b.cur.Col < r.End || lastOfLine {
			x := 0
			for _, c := range b.lines[r.Line][r.Start:b.cur.Col] {
				x += c.Width
			}
			return i, x
		}
	}
	return 0, 0
}

func (b *Buffer) clampCursor() {
	if b.cur.Line >= len(b.lines) {
		b.cur.Line = len(b.lines) - 1
		b.cur.Col = len(b.lines[b.cur.Line])
	}
	if b.cur.Col > len(b.lines[b.cur.Line]) {
		b.cur.Col = len(b.lines[b.cur.Line])
	}
	b.goalX = -1
}
