package editor

import (
	"slices"
	"strings"
)

// command is a normal mode command: [count] operator [count] (operator | motion), [count] motion, or
// [count] action.
type command struct {
	// count is the count typed, 0 for none; the counts before and after an operator multiply.
	count int
	// op is one of operators; 0 for none.
	op rune
	// what is the motion or the action, or the operator again for whole lines (the second d of dd).
	what string
	// arg is the character typed after a key that takes one, such as f.
	arg string
}

func (c command) times() int { return max(c.count, 1) }

// changes is whether the command changes the text, so that . can make it again.
func (c command) changes() bool {
	return c.op != 0 && c.op != 'y' || slices.Contains([]string{"p", "P", "r", "~", "J", string(CtrlA), string(CtrlX), "i", "a", "I", "A", "o", "O"}, c.what)
}

const operators = "dcy<>"

var aliases = map[rune]string{
	'x': "dl", 'X': "dh", 'D': "d$", 'C': "c$", 's': "cl", 'S': "cc", 'Y': "yy",
}

// actions are the commands that are neither a motion nor an operator.
var actions = map[string]func(v *Vim, b *Buffer, c command){
	"p":           func(v *Vim, b *Buffer, c command) { v.put(b, true, c.times()) },
	"P":           func(v *Vim, b *Buffer, c command) { v.put(b, false, c.times()) },
	"i":           func(v *Vim, b *Buffer, _ command) { v.insertAt(b, b.cur.Col) },
	"a":           func(v *Vim, b *Buffer, _ command) { v.insertAt(b, min(b.cur.Col+1, len(b.lines[b.cur.Line]))) },
	"I":           func(v *Vim, b *Buffer, _ command) { v.insertAt(b, b.firstNonBlank(b.cur.Line)) },
	"A":           func(v *Vim, b *Buffer, _ command) { v.insertAt(b, len(b.lines[b.cur.Line])) },
	"o":           func(v *Vim, b *Buffer, _ command) { v.openLine(b, b.cur.Line+1) },
	"O":           func(v *Vim, b *Buffer, _ command) { v.openLine(b, b.cur.Line) },
	"r":           func(_ *Vim, b *Buffer, c command) { b.replace(c.times(), c.arg) },
	"~":           func(_ *Vim, b *Buffer, c command) { b.toggleCase(c.times()) },
	"J":           func(_ *Vim, b *Buffer, c command) { b.join(max(c.count, 2)) },
	string(CtrlA): func(_ *Vim, b *Buffer, c command) { b.addToNumber(c.times()) },
	string(CtrlX): func(_ *Vim, b *Buffer, c command) { b.addToNumber(-c.times()) },
	"/":           func(v *Vim, _ *Buffer, c command) { v.query = &query{count: c.count} },
	":":           func(v *Vim, _ *Buffer, _ command) { v.query = &query{commandLine: true} },
	"v":           func(v *Vim, b *Buffer, _ command) { v.toggleVisual(b, Visual) },
	"V":           func(v *Vim, b *Buffer, _ command) { v.toggleVisual(b, VisualLine) },
	string(CtrlV): func(v *Vim, b *Buffer, _ command) { v.toggleVisual(b, VisualBlock) },
	"gv":          func(v *Vim, b *Buffer, _ command) { v.reselect(b) },
}

var undoRedoRepeat = []string{"u", string(CtrlR), "."}

type parsed int

const (
	// incomplete keys are the start of a command.
	incomplete parsed = iota
	invalid
	complete
)

func parseCommand(keys []rune) (command, parsed) {
	var c command
	c.count, keys = readCount(keys)
	if len(keys) == 0 {
		return c, incomplete
	}
	if alias, ok := aliases[keys[0]]; ok && len(keys) == 1 {
		keys = []rune(alias)
	}
	if strings.ContainsRune(operators, keys[0]) {
		c.op = keys[0]
		var count int
		count, keys = readCount(keys[1:])
		if count > 0 {
			c.count = min(max(c.count, 1)*count, maxCount)
		}
		switch {
		case len(keys) == 1 && keys[0] == c.op:
			c.what = string(c.op)
			return c, complete
		case len(keys) > 0 && (keys[0] == 'i' || keys[0] == 'a'):
			return c.readObject(keys)
		}
		return c.readMotion(keys)
	}
	if keys[0] == 'r' {
		return c.readChar(keys)
	}
	if _, ok := actions[string(keys)]; ok || slices.Contains(undoRedoRepeat, string(keys)) {
		c.what = string(keys)
		return c, complete
	}
	return c.readMotion(keys)
}

func (c *command) readObject(keys []rune) (command, parsed) {
	if len(keys) == 1 {
		return *c, incomplete
	}
	if _, ok := objects[keys[1]]; !ok || len(keys) > 2 {
		return *c, invalid
	}
	c.what = string(keys)
	return *c, complete
}

func (c command) object() (obj object, around, ok bool) {
	keys := []rune(c.what)
	if len(keys) != 2 || keys[0] != 'i' && keys[0] != 'a' {
		return nil, false, false
	}
	return objects[keys[1]], keys[0] == 'a', true
}

func (c *command) readMotion(keys []rune) (command, parsed) {
	if len(keys) == 0 {
		return *c, incomplete
	}
	if strings.ContainsRune("fFtT", keys[0]) {
		return c.readChar(keys)
	}
	name := string(keys)
	if _, ok := motions[name]; ok || name == ";" || name == "," || name == "*" {
		c.what = name
		return *c, complete
	}
	for m := range motions {
		if len(m) > len(name) && strings.HasPrefix(m, name) {
			return *c, incomplete
		}
	}
	return *c, invalid
}

// readCount reads a count from the start of keys; a 0 there is a motion, not a count.
func readCount(keys []rune) (int, []rune) {
	n := 0
	for len(keys) > 0 && '0' <= keys[0] && keys[0] <= '9' && (n > 0 || keys[0] != '0') {
		n = min(n*10+int(keys[0]-'0'), maxCount)
		keys = keys[1:]
	}
	return n, keys
}

// readChar reads a key followed by the character it acts on, such as the a of fa.
func (c *command) readChar(keys []rune) (command, parsed) {
	switch {
	case len(keys) == 1:
		return *c, incomplete
	case len(keys) > 2 || keys[1] < ' ' || keys[1] == 0x7f:
		return *c, invalid
	}
	c.what, c.arg = string(keys[0]), string(keys[1])
	return *c, complete
}

// maxCount keeps a count typed by mistake from running for ever.
const maxCount = 99999

func (v *Vim) run(b *Buffer, c command, width int) {
	if act, ok := actions[c.what]; ok {
		act(v, b, c)
		return
	}
	m := &motionInput{
		Buffer: b, n: c.times(), count: c.count, op: c.op != 0, block: v.mode == VisualBlock, width: width, arg: c.arg,
	}
	switch c.what {
	case "f", "F", "t", "T":
		v.lastFind = c
	case ";", ",":
		if v.lastFind.what == "" {
			return
		}
		what := v.lastFind.what
		if c.what == "," {
			what = reverseFind[what]
		}
		c.what, m.arg, m.again = what, v.lastFind.arg, true
	}
	from := b.cur
	if c.what == "*" {
		s, start, ok := b.wordAtCursor()
		if !ok {
			v.message = "No word under the cursor"
			return
		}
		// n finds the next match from the start of the word, which skips the word itself; an operator still
		// takes the text from the cursor.
		v.search, c.what = s, "n"
		b.toCol(start)
	}
	if c.what == "n" || c.what == "N" {
		if v.search.text == "" {
			v.message = "No search to repeat"
			return
		}
		if m.found = b.matches(v.search); len(m.found) == 0 {
			v.message = "Not found: " + v.search.text
			return
		}
		v.lit = !c.changes()
	}
	if c.op == 0 {
		b.move(motions[c.what], m)
		return
	}
	if c.what == string(c.op) {
		last := min(b.cur.Line+c.times()-1, len(b.lines)-1)
		v.operate(b, c.op, span{from: b.cur, to: Cursor{Line: last}, lines: true})
		return
	}
	if obj, around, ok := c.object(); ok {
		if from, to, ok := obj(b, around, c.times()); ok {
			v.operate(b, c.op, b.spanOf(from, to, exclusive))
		}
		return
	}
	mo := motions[c.what]
	if c.op == 'c' && c.what == "w" && !b.onBlank() {
		mo = motion{reach: inclusive, to: endOfWord(true)}
	}
	to, ok := mo.to(m)
	if !ok {
		return
	}
	v.operate(b, c.op, b.spanOf(from, to, mo.reach))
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
