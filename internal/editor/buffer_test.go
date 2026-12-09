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
