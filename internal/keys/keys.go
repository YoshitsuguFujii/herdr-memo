// Package keys finds the keys bound to herdr-memo in Herdr's config and recognizes them inside the
// popup. Herdr hands every key to an open popup, so the popup closes itself on the same keys.
package keys

import (
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/BurntSushi/toml"
	"github.com/gdamore/tcell/v2"
)

// Key is one key press: modifiers and a key name such as "m", "esc" or "f12".
type Key struct {
	Ctrl, Alt, Shift bool
	Name             string
}

// Sequence is a binding: one key, or the prefix key followed by one key.
type Sequence []Key

type config struct {
	Keys struct {
		Prefix  string `toml:"prefix"`
		Command []struct {
			Key     string `toml:"key"`
			Type    string `toml:"type"`
			Command string `toml:"command"`
		} `toml:"command"`
	} `toml:"keys"`
}

// Bindings reads Herdr's config and returns the keys bound to the given plugin actions.
// A missing or unreadable config yields no bindings.
func Bindings(configPath string, actions ...string) []Sequence {
	var cfg config
	if _, err := toml.DecodeFile(configPath, &cfg); err != nil {
		return nil
	}
	prefix := cfg.Keys.Prefix
	if prefix == "" {
		prefix = "ctrl+b"
	}
	var out []Sequence
	for _, c := range cfg.Keys.Command {
		if c.Type != "plugin_action" || !slices.Contains(actions, c.Command) {
			continue
		}
		if seq, ok := parseBinding(c.Key, prefix); ok {
			out = append(out, seq)
		}
	}
	return out
}

func parseBinding(spec, prefix string) (Sequence, bool) {
	rest, hasPrefix := strings.CutPrefix(strings.ToLower(strings.TrimSpace(spec)), "prefix+")
	key, ok := parseKey(rest)
	if !ok {
		return nil, false
	}
	if !hasPrefix {
		return Sequence{key}, true
	}
	p, ok := parseKey(prefix)
	if !ok {
		return nil, false
	}
	return Sequence{p, key}, true
}

// Herdr's names for punctuation keys.
var punctuation = map[string]string{
	"minus": "-", "plus": "+", "comma": ",", "period": ".", "dot": ".", "slash": "/", "backslash": "\\",
	"semicolon": ";", "colon": ":", "quote": "'", "apostrophe": "'", "backtick": "`", "grave": "`",
	"equal": "=", "equals": "=", "ampersand": "&", "asterisk": "*", "question": "?", "space": " ",
	"escape": "esc",
}

func parseKey(spec string) (Key, bool) {
	spec = strings.ToLower(strings.TrimSpace(spec))
	mods, name := "", spec
	switch i := strings.LastIndexByte(spec, '+'); {
	case strings.HasSuffix(spec, "++"):
		mods, name = spec[:len(spec)-2], "+"
	case spec == "+":
	case i >= 0:
		mods, name = spec[:i], spec[i+1:]
	}
	var k Key
	for _, m := range strings.Split(mods, "+") {
		switch m {
		case "":
		case "ctrl", "control":
			k.Ctrl = true
		case "alt", "option", "meta":
			k.Alt = true
		case "shift":
			k.Shift = true
		default:
			return Key{}, false
		}
	}
	if p, ok := punctuation[name]; ok {
		name = p
	}
	k.Name = name
	return k, name != ""
}

// FromEvent names a key press the way Herdr's config does.
func FromEvent(ev *tcell.EventKey) Key {
	mods := ev.Modifiers()
	k := Key{Ctrl: mods&tcell.ModCtrl != 0, Alt: mods&tcell.ModAlt != 0, Shift: mods&tcell.ModShift != 0}
	switch key := ev.Key(); {
	case key == tcell.KeyRune:
		r := ev.Rune()
		if unicode.IsUpper(r) {
			k.Shift, r = true, unicode.ToLower(r)
		}
		k.Name = string(r)
	case key >= tcell.KeyCtrlA && key <= tcell.KeyCtrlZ && key != tcell.KeyTab && key != tcell.KeyEnter && key != tcell.KeyBackspace:
		k.Ctrl, k.Name = true, string(rune('a'+key-tcell.KeyCtrlA))
	case key == tcell.KeyEscape:
		k.Name = "esc"
	case key == tcell.KeyEnter:
		k.Name = "enter"
	case key == tcell.KeyTab:
		k.Name = "tab"
	case key >= tcell.KeyF1 && key <= tcell.KeyF64:
		k.Name = "f" + strconv.Itoa(int(key-tcell.KeyF1)+1)
	default:
		k.Name = strings.ToLower(tcell.KeyNames[key])
	}
	return k
}

// Matcher follows key presses against the bindings.
type Matcher struct {
	bindings []Sequence
	typed    Sequence
}

func NewMatcher(bindings []Sequence) *Matcher { return &Matcher{bindings: bindings} }

// Result of feeding one key press.
type Result int

const (
	// NoMatch: the key is ordinary input. Keys held back as a possible prefix are dropped.
	NoMatch Result = iota
	// Partial: the key starts a binding; hold it back.
	Partial
	// Matched: a binding was typed in full.
	Matched
)

func (m *Matcher) Feed(k Key) Result {
	m.typed = append(m.typed, k)
	partial := false
	for _, b := range m.bindings {
		if len(b) < len(m.typed) || !equal(b[:len(m.typed)], m.typed) {
			continue
		}
		if len(b) == len(m.typed) {
			m.typed = nil
			return Matched
		}
		partial = true
	}
	if partial {
		return Partial
	}
	m.typed = nil
	return NoMatch
}

func equal(a, b Sequence) bool {
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
