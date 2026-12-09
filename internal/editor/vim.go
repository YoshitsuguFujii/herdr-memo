package editor

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

type Mode int

const (
	Normal Mode = iota
	Insert
)

// Vim is the state vim keys keep beside the buffer. Its one register lives only in the memo.
type Vim struct {
	mode Mode
	// pending is the first key of a two-key command, such as the d of dd.
	pending string
	reg     register
	history []snapshot
	// change is the buffer before the change being typed, from the key that entered insert mode to Esc.
	change *snapshot
}

type register struct {
	text string
	// lines is set for whole lines, which are put above or below the cursor's line instead of inside it.
	lines bool
}

type snapshot struct {
	text string
	cur  Cursor
}

func NewVim() *Vim { return &Vim{} }

func (v *Vim) Mode() Mode { return v.mode }

// normalKeys is every normal mode command but u, which Normal runs itself. Any other key not in it, or not
// the start of a key in it, does nothing.
var normalKeys = map[string]func(v *Vim, b *Buffer, width int){
	"h":  func(_ *Vim, b *Buffer, _ int) { b.toCol(max(b.cur.Col-1, 0)) },
	"l":  func(_ *Vim, b *Buffer, _ int) { b.toCol(b.cur.Col + 1) },
	"j":  func(_ *Vim, b *Buffer, width int) { b.Down(width) },
	"k":  func(_ *Vim, b *Buffer, width int) { b.Up(width) },
	"0":  func(_ *Vim, b *Buffer, _ int) { b.LineStart() },
	"^":  func(_ *Vim, b *Buffer, _ int) { b.toCol(b.firstNonBlank(b.cur.Line)) },
	"$":  func(_ *Vim, b *Buffer, _ int) { b.LineEnd() },
	"w":  func(_ *Vim, b *Buffer, _ int) { b.cur = b.wordMotion(nextWordStart) },
	"b":  func(_ *Vim, b *Buffer, _ int) { b.cur = b.wordMotion(prevWordStart) },
	"e":  func(_ *Vim, b *Buffer, _ int) { b.cur = b.wordMotion(wordEnd) },
	"gg": func(_ *Vim, b *Buffer, _ int) { b.toLine(0) },
	"G":  func(_ *Vim, b *Buffer, _ int) { b.toLine(len(b.lines) - 1) },

	"x":  func(v *Vim, b *Buffer, _ int) { v.cut(b, b.cur.Col+1) },
	"D":  func(v *Vim, b *Buffer, _ int) { v.cut(b, len(b.lines[b.cur.Line])) },
	"dw": func(v *Vim, b *Buffer, _ int) { v.cut(b, b.wordDeleteEnd()) },
	"dd": func(v *Vim, b *Buffer, _ int) { v.yankLine(b); b.deleteLine() },
	"C":  func(v *Vim, b *Buffer, _ int) { v.cut(b, len(b.lines[b.cur.Line])); v.insertAt(b, b.cur.Col) },
	"cw": func(v *Vim, b *Buffer, _ int) { v.cut(b, b.wordChangeEnd()); v.insertAt(b, b.cur.Col) },
	"cc": func(v *Vim, b *Buffer, _ int) { v.yankLine(b); b.lines[b.cur.Line] = nil; v.insertAt(b, 0) },
	"yy": func(v *Vim, b *Buffer, _ int) { v.yankLine(b) },
	"p":  func(v *Vim, b *Buffer, _ int) { v.put(b, true) },
	"P":  func(v *Vim, b *Buffer, _ int) { v.put(b, false) },

	"i": func(v *Vim, b *Buffer, _ int) { v.insertAt(b, b.cur.Col) },
	"a": func(v *Vim, b *Buffer, _ int) { v.insertAt(b, min(b.cur.Col+1, len(b.lines[b.cur.Line]))) },
	"I": func(v *Vim, b *Buffer, _ int) { v.insertAt(b, b.firstNonBlank(b.cur.Line)) },
	"A": func(v *Vim, b *Buffer, _ int) { v.insertAt(b, len(b.lines[b.cur.Line])) },
	"o": func(v *Vim, b *Buffer, _ int) { v.openLine(b, b.cur.Line+1) },
	"O": func(v *Vim, b *Buffer, _ int) { v.openLine(b, b.cur.Line) },
}

// Normal runs a key typed in normal mode and reports whether the text changed. Each command is one step
// for u to take back; a command that enters insert mode takes the text typed until Esc into its step.
func (v *Vim) Normal(b *Buffer, r rune, width int) (changed bool) {
	keys := v.pending + string(r)
	v.pending = ""
	if keys == "u" {
		return v.undo(b)
	}
	run, ok := normalKeys[keys]
	if !ok {
		if startsCommand(keys) {
			v.pending = keys
		}
		return false
	}
	before := snapshot{b.String(), b.cur}
	run(v, b, width)
	changed = b.String() != before.text
	if v.mode == Insert {
		v.change = &before
		return changed
	}
	v.settle(b)
	if changed {
		v.history = append(v.history, before)
	}
	return changed
}

func startsCommand(keys string) bool {
	for k := range normalKeys {
		if len(k) > len(keys) && strings.HasPrefix(k, keys) {
			return true
		}
	}
	return false
}

// Escape reports whether Esc should leave the memo: only in normal mode with no command half typed.
func (v *Vim) Escape(b *Buffer) (leave bool) {
	switch {
	case v.pending != "":
		v.pending = ""
	case v.mode == Insert:
		v.toNormal(b)
	default:
		return true
	}
	return false
}

// Reset starts normal mode, for a memo the user has just come into.
func (v *Vim) Reset(b *Buffer) {
	v.pending = ""
	if v.mode == Insert {
		v.toNormal(b)
	}
}

func (v *Vim) toNormal(b *Buffer) {
	if v.change != nil && b.String() != v.change.text {
		v.history = append(v.history, *v.change)
	}
	v.change = nil
	v.mode = Normal
	b.cur.Col = max(b.cur.Col-1, 0)
	v.settle(b)
}

// Paste inserts pasted text; in normal mode it is a step of its own for u.
func (v *Vim) Paste(b *Buffer, text string) {
	v.pending = ""
	if v.mode == Insert {
		b.Insert(text)
		return
	}
	before := snapshot{b.String(), b.cur}
	b.Insert(text)
	v.history = append(v.history, before)
	v.settle(b)
}

// Forget drops the steps u could take back, for text replaced from outside: taking them back would
// throw away the change made elsewhere.
func (v *Vim) Forget(b *Buffer) {
	v.pending = ""
	v.history = nil
	if v.change != nil {
		v.change = &snapshot{b.String(), b.cur}
	}
	if v.mode == Normal {
		v.settle(b)
	}
}

// Moved follows a key in normal mode that is no vim command, such as an arrow: as in vim, it ends a
// command half typed.
func (v *Vim) Moved(b *Buffer) {
	v.pending = ""
	v.settle(b)
}

// settle keeps a normal mode cursor on a character, as vim does: never past the end of a line that has one.
func (v *Vim) settle(b *Buffer) {
	if n := len(b.lines[b.cur.Line]); b.cur.Col >= n {
		b.cur.Col = max(n-1, 0)
	}
}

func (v *Vim) undo(b *Buffer) bool {
	if len(v.history) == 0 {
		return false
	}
	last := v.history[len(v.history)-1]
	v.history = v.history[:len(v.history)-1]
	b.SetText(last.text)
	b.cur = last.cur
	b.clampCursor()
	v.settle(b)
	return true
}

func (v *Vim) insertAt(b *Buffer, col int) {
	b.toCol(col)
	v.mode = Insert
}

func (v *Vim) openLine(b *Buffer, at int) {
	b.lines = slices.Insert(b.lines, at, []Cluster(nil))
	b.cur, b.goalX = Cursor{Line: at}, -1
	v.mode = Insert
}

func (v *Vim) cut(b *Buffer, end int) {
	line := b.lines[b.cur.Line]
	end = min(end, len(line))
	if b.cur.Col >= end {
		return
	}
	v.reg = register{text: lineText(line[b.cur.Col:end])}
	b.lines[b.cur.Line] = clusters(lineText(line[:b.cur.Col]) + lineText(line[end:]))
	b.goalX = -1
}

func (v *Vim) yankLine(b *Buffer) {
	v.reg = register{text: lineText(b.lines[b.cur.Line]), lines: true}
}

// put leaves the cursor on the last character put, or on the first line put.
func (v *Vim) put(b *Buffer, after bool) {
	if v.reg.lines {
		at := b.cur.Line
		if after {
			at++
		}
		var lines [][]Cluster
		for _, text := range strings.Split(v.reg.text, "\n") {
			lines = append(lines, clusters(text))
		}
		b.lines = slices.Insert(b.lines, at, lines...)
		b.toLine(at)
		return
	}
	if v.reg.text == "" {
		return
	}
	if after && len(b.lines[b.cur.Line]) > 0 {
		b.cur.Col++
	}
	b.Insert(v.reg.text)
	b.cur.Col--
}

func (b *Buffer) firstNonBlank(line int) int {
	for i, c := range b.lines[line] {
		if classOf(c) != blank {
			return i
		}
	}
	return 0
}

// toCol moves within the line; the next j or k aims for this column, not the one before.
func (b *Buffer) toCol(col int) { b.cur.Col, b.goalX = col, -1 }

func (b *Buffer) toLine(line int) {
	b.cur, b.goalX = Cursor{Line: line, Col: b.firstNonBlank(line)}, -1
}

// deleteLine leaves the cursor on the line that took the deleted one's place.
func (b *Buffer) deleteLine() {
	if len(b.lines) == 1 {
		b.lines[0] = nil
		b.toLine(0)
		return
	}
	b.lines = slices.Delete(b.lines, b.cur.Line, b.cur.Line+1)
	b.toLine(min(b.cur.Line, len(b.lines)-1))
}

type charClass int

const (
	blank charClass = iota
	punctuation
	word
	// Runs of kanji, hiragana and katakana are separate words, as in vim, so w stops where the script changes.
	han
	hiragana
	katakana
	// emptyLine is a word of its own, as in vim.
	emptyLine
)

func classOf(c Cluster) charClass {
	r, _ := utf8.DecodeRuneInString(c.Text)
	switch {
	case unicode.IsSpace(r):
		return blank
	case unicode.Is(unicode.Han, r):
		return han
	case unicode.Is(unicode.Hiragana, r):
		return hiragana
	case unicode.Is(unicode.Katakana, r), r == 'ー':
		return katakana
	case r == '_', unicode.IsLetter(r), unicode.IsDigit(r):
		return word
	}
	return punctuation
}

// spot is a place a word motion passes; a line break is a blank spot of its own.
type spot struct {
	at    Cursor
	class charClass
}

func (b *Buffer) spots() []spot {
	var out []spot
	for li, line := range b.lines {
		if li > 0 {
			out = append(out, spot{Cursor{Line: li - 1, Col: len(b.lines[li-1])}, blank})
		}
		if len(line) == 0 {
			out = append(out, spot{Cursor{Line: li}, emptyLine})
		}
		for ci, c := range line {
			out = append(out, spot{Cursor{Line: li, Col: ci}, classOf(c)})
		}
	}
	return out
}

func (b *Buffer) wordMotion(motion func([]spot, int) int) Cursor {
	sp := b.spots()
	i := motion(sp, b.spotIndex(sp))
	b.goalX = -1
	return sp[min(i, len(sp)-1)].at
}

func (b *Buffer) spotIndex(sp []spot) int {
	return slices.IndexFunc(sp, func(s spot) bool { return s.at == b.cur })
}

// nextWordStart returns len(sp) when no word follows.
func nextWordStart(sp []spot, i int) int {
	c := sp[i].class
	i++
	if c != blank && c != emptyLine {
		for i < len(sp) && sp[i].class == c {
			i++
		}
	}
	for i < len(sp) && sp[i].class == blank {
		i++
	}
	return i
}

func prevWordStart(sp []spot, i int) int {
	i--
	for i >= 0 && sp[i].class == blank {
		i--
	}
	if i < 0 {
		return 0
	}
	c := sp[i].class
	if c == emptyLine {
		return i
	}
	for i > 0 && sp[i-1].class == c {
		i--
	}
	return i
}

func wordEnd(sp []spot, i int) int {
	i++
	for i < len(sp) && (sp[i].class == blank || sp[i].class == emptyLine) {
		i++
	}
	if i >= len(sp) {
		return len(sp) - 1
	}
	c := sp[i].class
	for i+1 < len(sp) && sp[i+1].class == c {
		i++
	}
	return i
}

// wordDeleteEnd is where dw stops: the next word, or the end of the line when the next word is on another.
func (b *Buffer) wordDeleteEnd() int {
	sp := b.spots()
	i := nextWordStart(sp, b.spotIndex(sp))
	if i < len(sp) && sp[i].at.Line == b.cur.Line {
		return sp[i].at.Col
	}
	return len(b.lines[b.cur.Line])
}

// wordChangeEnd is where cw stops: on a word it keeps the blanks after it, as in vim.
func (b *Buffer) wordChangeEnd() int {
	sp := b.spots()
	i := b.spotIndex(sp)
	c := sp[i].class
	if c == blank || c == emptyLine {
		return b.wordDeleteEnd()
	}
	for i+1 < len(sp) && sp[i+1].class == c {
		i++
	}
	return sp[i].at.Col + 1
}
