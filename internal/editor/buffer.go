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
}

func NewBuffer(text string) *Buffer {
	b := &Buffer{}
	b.SetText(text)
	return b
}

func (b *Buffer) SetText(text string) {
	parts := strings.Split(text, "\n")
	b.lines = make([][]Cluster, len(parts))
	for i, p := range parts {
		b.lines[i] = clusters(p)
	}
	b.clampCursor()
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
func (b *Buffer) Rows(width int) []Row {
	if width < 2 {
		width = 2
	}
	var rows []Row
	for li, line := range b.lines {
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
