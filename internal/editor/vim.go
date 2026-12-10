package editor

import (
	"strings"
	"unicode"
)

type Mode int

const (
	Normal Mode = iota
	Insert
	Visual
	VisualLine
)

// Vim is the state vim keys keep beside the buffer. Its one register is never read back from the clipboard.
type Vim struct {
	// Copy, when set, gets the text of every yank that takes some, for the system clipboard; text deleted or
	// changed is not copied.
	Copy func(text string)

	mode Mode
	// pending is the start of a command typed so far, such as the d of dd.
	pending string
	reg     register
	// lastFind is the last f, F, t or T, which ; and , find again.
	lastFind command
	history  []snapshot
	// future are the steps u took back, for Ctrl+R to make again; the last is the next.
	future []snapshot
	// change is the buffer before the change being typed, from the key that entered insert mode to Esc.
	change *snapshot
	// last is the last change, for . to make again; recording is set while the insert it started is typed.
	last      edit
	recording bool
	// search is the last text searched for, which n and N find again.
	search search
	query  *query
	// lit is whether the matches of search are lit in the text: n, N and * light them, and every change to
	// the text puts them out.
	lit bool
	// anchor is where the selection of visual mode started; the cursor is its other end.
	anchor Cursor
	// lastVisual is the selection gv takes up again.
	lastVisual visualEnds
	message    string
}

// edit is a change . can make again: the command, and what was typed in the insert it started. A change
// made in visual mode keeps how much text it took.
type edit struct {
	cmd    command
	typed  []func(*Buffer)
	region *region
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

// Key runs a key, typed in any mode. Each command is one step for u to take back; a command that enters
// insert mode takes the text typed until Esc into its step.
func (v *Vim) Key(b *Buffer, k rune, width int) {
	v.message = ""
	before := b.String()
	switch {
	case v.query != nil:
		v.queryKey(b, k, width)
	case v.mode == Insert && k == CtrlC:
		v.toNormal(b)
	case k == CtrlC && v.mode != Normal:
		v.pending = ""
		v.leaveVisual(b)
	case v.mode == Insert:
		if b.Type(k) {
			v.recordTyped(func(b *Buffer) { b.Type(k) })
		}
	default:
		v.commandKey(b, k, width)
	}
	v.lightOutIfChanged(b, before)
}

func (v *Vim) commandKey(b *Buffer, r rune, width int) {
	keys := []rune(v.pending + string(r))
	v.pending = ""
	parse := parseCommand
	if v.mode != Normal {
		parse = parseVisual
	}
	c, p := parse(keys)
	if p == complete && !motions[c.what].vertical {
		b.goalX = -1
	}
	switch {
	case p == incomplete:
		v.pending = string(keys)
		return
	case p == invalid:
		return
	case c.what == "u":
		v.travel(b, &v.history, &v.future, c.times())
		return
	case c.what == string(CtrlR):
		v.travel(b, &v.future, &v.history, c.times())
		return
	}
	before := snapshot{b.String(), b.cur}
	var took *region
	switch {
	case c.what == ".":
		v.repeat(b, c, width)
	case v.mode != Normal && c.op != 0:
		sel, _ := v.Selected(b)
		before.cur = sel.From
		took = v.operateOnSelection(b, c, sel)
	case v.mode != Normal:
		if obj, around, ok := c.object(); ok {
			v.selectObject(b, obj, around, c.times())
		} else {
			v.run(b, c, width)
		}
	default:
		v.run(b, c, width)
	}
	changed := b.String() != before.text
	if c.changes() && (changed || v.mode == Insert) {
		v.last, v.recording = edit{cmd: c, region: took}, v.mode == Insert
	}
	if v.mode == Insert {
		v.change = &before
		return
	}
	v.settle(b)
	if changed {
		v.remember(before)
	}
}

// Message is what the last key has to say on the bottom row, such as a search that found nothing.
func (v *Vim) Message() string { return v.message }

func (v *Vim) Escape(b *Buffer) (leave bool) {
	v.message = ""
	switch {
	case v.query != nil:
		v.query = nil
	case v.pending != "":
		v.pending = ""
	case v.mode == Insert:
		v.toNormal(b)
	case v.mode != Normal:
		v.endVisual(b)
	default:
		return true
	}
	return false
}

// Reset starts normal mode, for a memo the user has just come into.
func (v *Vim) Reset(b *Buffer) {
	v.pending, v.query = "", nil
	v.lit = false
	if v.mode == Insert {
		v.toNormal(b)
	}
	v.leaveVisual(b)
}

func (v *Vim) toNormal(b *Buffer) {
	if v.recording {
		v.insertAgain(b)
	}
	if v.change != nil && b.String() != v.change.text {
		v.remember(*v.change)
	}
	v.change = nil
	v.recording = false
	v.mode = Normal
	b.cur.Col = max(b.cur.Col-1, 0)
	v.settle(b)
}

func (v *Vim) repeat(b *Buffer, c command, width int) {
	if v.last.cmd.what == "" {
		return
	}
	if c.count > 0 {
		v.last.cmd.count = c.count
	}
	if v.last.region != nil {
		v.operateOnSpan(b, v.last.cmd, b.spanOfSelection(v.last.region.at(b), v.last.cmd.op))
	} else {
		v.run(b, v.last.cmd, width)
	}
	if v.mode == Insert {
		for _, typed := range v.last.typed {
			typed(b)
		}
		v.insertAgain(b)
		v.mode = Normal
		b.cur.Col = max(b.cur.Col-1, 0)
	}
}

// insertAgain types what the insert of the last change took count-1 times more, as vim does when an insert
// with a count ends: o and O open a line for each.
func (v *Vim) insertAgain(b *Buffer) {
	c := v.last.cmd
	if c.op != 0 || c.count < 2 {
		return
	}
	once := NewBuffer("")
	for _, typed := range v.last.typed {
		typed(once)
	}
	text := once.String()
	if c.what == "o" || c.what == "O" {
		text = "\n" + text
	}
	b.Insert(strings.Repeat(text, timesWithin(c.count-1, len(text))))
}

// recordTyped keeps a key or a paste of the insert the last change started, for . to type again.
func (v *Vim) recordTyped(key func(*Buffer)) {
	if v.recording {
		v.last.typed = append(v.last.typed, key)
	}
}

// Paste inserts pasted text; in normal mode it is a step of its own for u.
func (v *Vim) Paste(b *Buffer, text string) {
	v.pending = ""
	if v.query != nil {
		for _, r := range text {
			if !unicode.IsControl(r) {
				v.query.text = append(v.query.text, r)
			}
		}
		return
	}
	was := b.String()
	if v.mode == Insert {
		b.Insert(text)
		v.recordTyped(func(b *Buffer) { b.Insert(text) })
	} else {
		v.leaveVisual(b)
		before := snapshot{b.String(), b.cur}
		b.Insert(text)
		v.remember(before)
		v.settle(b)
	}
	v.lightOutIfChanged(b, was)
}

// Replaced puts in text that comes from outside and drops the steps u could take back: taking them back
// would throw away the change made elsewhere. An insert under way goes on as one without a count, so neither
// its end nor . types into that text what was typed before. Visual mode is left on the selection it has, so
// gv takes up ends from the text as it was, brought inside the new text.
func (v *Vim) Replaced(b *Buffer, text string) {
	v.pending = ""
	v.lit = false
	v.history, v.future = nil, nil
	if v.recording {
		v.last = edit{cmd: command{what: "i"}}
	}
	v.leaveVisual(b)
	b.SetText(text)
	if v.change != nil {
		v.change = &snapshot{b.String(), b.cur}
	}
	if v.mode == Normal {
		v.settle(b)
	}
}

// Moved follows a key, a click or a turn of the wheel that is no vim command, with the cursor where it was
// before it. As in vim, it ends a command half typed, whether the cursor moved or not. A move of the cursor
// in insert mode leaves . to type only what comes after it, where the cursor is then.
func (v *Vim) Moved(b *Buffer, from Cursor) {
	v.pending = ""
	if v.mode != Insert {
		v.settle(b)
	}
	if v.recording && b.cur != from {
		v.last = edit{cmd: command{what: "i"}}
	}
}

func (v *Vim) Clicked(b *Buffer) { v.leaveVisual(b) }

func (v *Vim) leaveVisual(b *Buffer) {
	if v.mode == Visual || v.mode == VisualLine {
		v.endVisual(b)
		v.settle(b)
	}
}

// settle keeps a normal mode cursor on a character, as vim does: never past the end of a line that has one.
func (v *Vim) settle(b *Buffer) {
	if n := len(b.lines[b.cur.Line]); b.cur.Col >= n {
		b.cur.Col = max(n-1, 0)
	}
}

func (v *Vim) remember(before snapshot) {
	v.history = append(v.history, before)
	v.future = nil
}

// travel takes n steps back for u, from history into future, or forward again for Ctrl+R, from future into
// history. The cursor goes where it was before the change, or to the start of the selection it was made on.
func (v *Vim) travel(b *Buffer, from, to *[]snapshot, n int) {
	if len(*from) == 0 {
		return
	}
	text := b.String()
	var step snapshot
	for ; n > 0 && len(*from) > 0; n-- {
		step = (*from)[len(*from)-1]
		*from = (*from)[:len(*from)-1]
		*to = append(*to, snapshot{text, step.cur})
		text = step.text
	}
	b.SetText(text)
	b.cur = step.cur
	b.clampCursor()
	v.settle(b)
}
