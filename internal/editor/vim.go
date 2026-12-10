package editor

import (
	"slices"
	"strings"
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

// command is a vim command: an operator with the motion it acts on, a motion alone, or an action.
type command struct {
	// op is d, c or y; 0 for no operator.
	op rune
	// what is the motion, the action, or the operator again for whole lines (the second d of dd).
	what string
}

// commands are the key sequences vim keys take.
var commands = map[string]command{
	"h": {what: "h"}, "l": {what: "l"}, "j": {what: "j"}, "k": {what: "k"}, "0": {what: "0"}, "^": {what: "^"},
	"$": {what: "$"}, "w": {what: "w"}, "b": {what: "b"}, "e": {what: "e"}, "gg": {what: "gg"}, "G": {what: "G"},

	"x": {op: 'd', what: "l"}, "D": {op: 'd', what: "$"}, "dw": {op: 'd', what: "w"}, "dd": {op: 'd', what: "d"},
	"C": {op: 'c', what: "$"}, "cw": {op: 'c', what: "w"}, "cc": {op: 'c', what: "c"}, "yy": {op: 'y', what: "y"},

	"p": {what: "p"}, "P": {what: "P"}, "i": {what: "i"}, "a": {what: "a"}, "I": {what: "I"}, "A": {what: "A"},
	"o": {what: "o"}, "O": {what: "O"},
}

// actions are the commands that are neither a motion nor an operator.
var actions = map[string]func(v *Vim, b *Buffer){
	"p": func(v *Vim, b *Buffer) { v.put(b, true) },
	"P": func(v *Vim, b *Buffer) { v.put(b, false) },
	"i": func(v *Vim, b *Buffer) { v.insertAt(b, b.cur.Col) },
	"a": func(v *Vim, b *Buffer) { v.insertAt(b, min(b.cur.Col+1, len(b.lines[b.cur.Line]))) },
	"I": func(v *Vim, b *Buffer) { v.insertAt(b, b.firstNonBlank(b.cur.Line)) },
	"A": func(v *Vim, b *Buffer) { v.insertAt(b, len(b.lines[b.cur.Line])) },
	"o": func(v *Vim, b *Buffer) { v.openLine(b, b.cur.Line+1) },
	"O": func(v *Vim, b *Buffer) { v.openLine(b, b.cur.Line) },
}

func (v *Vim) run(b *Buffer, c command, width int) {
	if act, ok := actions[c.what]; ok {
		act(v, b)
		return
	}
	if c.op == 0 {
		b.move(motions[c.what], 1, width)
		return
	}
	if c.what == string(c.op) {
		v.operate(b, c.op, span{from: b.cur, to: b.cur, lines: true})
		return
	}
	m := motions[c.what]
	if c.op == 'c' && c.what == "w" && !b.onBlank() {
		m = motion{reach: inclusive, to: endOfWord(true)}
	}
	to, ok := m.to(b, 1, true, width)
	if !ok {
		return
	}
	v.operate(b, c.op, b.spanOf(b.cur, to, m.reach))
}

// Normal runs a key typed in normal mode and reports whether the text changed. Each command is one step
// for u to take back; a command that enters insert mode takes the text typed until Esc into its step.
func (v *Vim) Normal(b *Buffer, r rune, width int) (changed bool) {
	keys := v.pending + string(r)
	v.pending = ""
	if keys == "u" {
		return v.undo(b)
	}
	c, ok := commands[keys]
	if !ok {
		if startsCommand(keys) {
			v.pending = keys
		}
		return false
	}
	before := snapshot{b.String(), b.cur}
	v.run(b, c, width)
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
	for k := range commands {
		if len(k) > len(keys) && strings.HasPrefix(k, keys) {
			return true
		}
	}
	return false
}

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
