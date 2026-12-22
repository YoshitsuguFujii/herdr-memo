package editor

import (
	"strings"
	"unicode"

	"github.com/rivo/uniseg"
)

type Cluster struct {
	Text  string
	Width int
}

func clusters(s string) []Cluster {
	var out []Cluster
	state := -1
	for s != "" {
		var g string
		var w int
		g, s, w, state = uniseg.FirstGraphemeClusterInString(s, state)
		if w < 1 {
			// Tabs and other zero-width clusters still take a cell so the cursor can sit on them.
			w = 1
		}
		out = append(out, Cluster{Text: g, Width: w})
	}
	return out
}

// Printable replaces control and text direction characters with visible symbols, so text written to a
// terminal cannot move the cursor, change colors, set the window title or reorder what follows. Each
// symbol is narrow in East Asian terminals too, so it fills exactly the one cell the buffer gives a
// control character; U+FFFD would not, as it is East Asian ambiguous.
func Printable(s string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r < 0x20:
			return 0x2400 + r // Unicode's control pictures: ␀ … ␟
		case r == 0x7f:
			return '␡'
		case r >= 0x80 && r < 0xa0, unicode.Is(unicode.Bidi_Control, r):
			return '␦'
		}
		return r
	}, s)
}

// Positions are (line, cluster index), never byte offsets.
type Buffer struct {
	lines [][]Cluster
	cur   Cursor
	// goalX is the screen column Up and Down aim for, -1 until the first vertical move. It is counted from the
	// start of the line when goalByLine is set, for j and k in a rectangle, and from the start of the row
	// otherwise.
	goalX      int
	goalByLine bool
	// ClipEnd gives, from the lines' text, the index of the line before which a checklist line is kept to
	// one row; nil or -1 clips none.
	ClipEnd func(lines []string) int
}

func NewBuffer(text string) *Buffer {
	b := &Buffer{}
	b.SetText(text)
	return b
}

// SetText keeps the cursor on its line when lines are added or taken away above it and the lines from the
// cursor down stay as they were, so what is typed next lands where it was going to.
func (b *Buffer) SetText(text string) {
	parts := strings.Split(text, "\n")
	old := b.lines
	b.lines = make([][]Cluster, len(parts))
	for i, p := range parts {
		b.lines[i] = clusters(p)
	}
	if b.cur.Line < len(old) && b.cur.Line >= len(old)-sameTail(old, parts) {
		b.cur.Line += len(parts) - len(old)
	}
	b.clampCursor()
}

func sameTail(old [][]Cluster, now []string) int {
	n := 0
	for n < len(old) && n < len(now) && lineText(old[len(old)-1-n]) == now[len(now)-1-n] {
		n++
	}
	return n
}

func (b *Buffer) String() string {
	var sb strings.Builder
	for i, line := range b.lines {
		if i > 0 {
			sb.WriteByte('\n')
		}
		for _, c := range line {
			sb.WriteString(c.Text)
		}
	}
	return sb.String()
}

func (b *Buffer) Line(i int) []Cluster { return b.lines[i] }

// Row is one screen row: clusters [Start, End) of logical line Line.
type Row struct {
	Line, Start, End int
}

// A cluster wider than the row still gets a row of its own. A cursor at the end of a line whose last
// row is full gets an empty row after it, so it never sits past the screen's right edge.
//
// A checklist line before ClipEnd gets one row however long it is, and the drawing cuts it at the edge.
// The line the cursor is on wraps, so editing it shows all of it.
func (b *Buffer) Rows(width int) []Row {
	if width < 2 {
		width = 2
	}
	clipEnd := b.clipEnd()
	var rows []Row
	for li, line := range b.lines {
		if li < clipEnd && li != b.cur.Line && isChecklistLine(line) {
			rows = append(rows, Row{Line: li, Start: 0, End: len(line)})
			continue
		}
		start, used := 0, 0
		for ci, c := range line {
			if used+c.Width > width && ci > start {
				rows = append(rows, Row{Line: li, Start: start, End: ci})
				start, used = ci, 0
			}
			used += c.Width
		}
		rows = append(rows, Row{Line: li, Start: start, End: len(line)})
		if used >= width && b.cur == (Cursor{Line: li, Col: len(line)}) {
			rows = append(rows, Row{Line: li, Start: len(line), End: len(line)})
		}
	}
	return rows
}

func (b *Buffer) clipEnd() int {
	if b.ClipEnd == nil {
		return -1
	}
	texts := make([]string, len(b.lines))
	for i, line := range b.lines {
		texts[i] = lineText(line)
	}
	return b.ClipEnd(texts)
}

func isChecklistLine(line []Cluster) bool {
	text := strings.TrimLeft(lineText(line), " ")
	return len(text) >= 5 && text[:3] == "- [" && strings.ContainsRune(" xX", rune(text[3])) && text[4] == ']'
}

// MoveTo puts the cursor on the cluster drawn at column x of row, an index into Rows(width).
func (b *Buffer) MoveTo(width, row, x int) {
	rows := b.Rows(width)
	r := rows[min(row, len(rows)-1)]
	b.cur, b.goalX = Cursor{Line: r.Line, Col: b.colAt(r, x)}, -1
}

// colAt is the cluster of row r drawn at column x: a wide cluster from either of its cells, and past the end
// of the row its last cluster, or the end of its line.
func (b *Buffer) colAt(r Row, x int) int {
	line := b.lines[r.Line]
	col, used := r.Start, 0
	for col < r.End && used+line[col].Width <= x {
		used += line[col].Width
		col++
	}
	// Stay before the last cluster of a wrapped row, or the cursor would show on the next row.
	if col == r.End && r.End < len(line) && col > r.Start {
		col--
	}
	return col
}
