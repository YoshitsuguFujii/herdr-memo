package editor

import (
	"strings"
	"testing"
)

func rowTexts(b *Buffer, width int) []string {
	var out []string
	for _, r := range b.Rows(width) {
		var sb strings.Builder
		for _, c := range b.Line(r.Line)[r.Start:r.End] {
			sb.WriteString(c.Text)
		}
		out = append(out, sb.String())
	}
	return out
}

func TestFullWidthTextWrapsWithoutSplittingACharacter(t *testing.T) {
	b := NewBuffer("あいうえお\n\nabc")
	got := strings.Join(rowTexts(b, 5), "|")
	if got != "あい|うえ|お||abc" {
		t.Fatalf("rows = %q", got)
	}
}

func TestCombinedCharactersStayInOneCell(t *testing.T) {
	// "が" written as か + combining voiced mark, and a flag made of two code points.
	b := NewBuffer("が🇯🇵x")
	line := b.Line(0)
	if len(line) != 3 || line[0].Width != 2 || line[1].Width != 2 || line[2].Text != "x" {
		t.Fatalf("clusters = %+v", line)
	}
}

func TestTextRoundTripsUnchanged(t *testing.T) {
	text := "## 作業\n- [ ] 次\tタブ\n\n末尾"
	if got := NewBuffer(text).String(); got != text {
		t.Fatalf("got %q", got)
	}
}

func TestTextSetFromOutsideMovesTheCursorWithItsLineOnlyWhileTheLinesFromItDownAreUnchanged(t *testing.T) {
	cases := map[string]struct {
		before, after string
		cursorLine    int
		want          Cursor
	}{
		"lines added above":         {"note\nmine", "task\nend\nnote\nmine", 1, Cursor{Line: 3, Col: 2}},
		"lines taken away above":    {"raw\nprompt\nend\nmine", "summary\nend\nmine", 3, Cursor{Line: 2, Col: 2}},
		"the cursor's line changed": {"task\nmine", "summary\nmine", 0, Cursor{Line: 0, Col: 2}},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			b := NewBuffer(c.before)
			b.cur = Cursor{Line: c.cursorLine, Col: 2}
			b.SetText(c.after)
			if b.Cursor() != c.want {
				t.Fatalf("cursor %+v, want %+v", b.Cursor(), c.want)
			}
		})
	}
}
