// Package editor holds the memo text as lines of grapheme clusters and lays it out on screen rows.
package editor

import (
	"strings"

	"github.com/rivo/uniseg"
)

// Cluster is one user-perceived character and the number of cells it takes on screen.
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

// Buffer is the memo text. Positions are (line, cluster index), never byte offsets.
type Buffer struct {
	lines [][]Cluster
	cur   Cursor
	// goalX is the screen column Up and Down aim for; -1 until the first vertical move.
	goalX int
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

// Line returns the clusters of line i.
func (b *Buffer) Line(i int) []Cluster { return b.lines[i] }

// Row is one screen row: clusters [Start, End) of logical line Line.
type Row struct {
	Line, Start, End int
}

// Rows wraps every line to the given width. A cluster wider than the row still gets a row of its own.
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
	}
	return rows
}
