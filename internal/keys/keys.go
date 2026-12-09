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

// Sequence is one key, or the prefix key followed by one key.
type Sequence []Key

type Binding struct {
	Action string
	Keys   Sequence
}

type config struct {
	Keys struct {
		Prefix  keyList `toml:"prefix"`
		Command []struct {
			Key     keyList `toml:"key"`
			Type    string  `toml:"type"`
			Command string  `toml:"command"`
		} `toml:"command"`
	} `toml:"keys"`
}

// keyList is a key setting, which Herdr takes as one string or a list of them.
type keyList []string

func (l *keyList) UnmarshalTOML(v any) error {
	switch v := v.(type) {
	case string:
		*l = keyList{v}
	case []any:
		for _, item := range v {
			if s, ok := item.(string); ok {
				*l = append(*l, s)
			}
		}
	}
	return nil
}

func Bindings(configPath string, actions ...string) []Binding {
	var cfg config
	if _, err := toml.DecodeFile(configPath, &cfg); err != nil {
		return nil
	}
	prefixes := cfg.prefixes()
	var out []Binding
	for _, c := range cfg.Keys.Command {
		if c.Type != "plugin_action" || !slices.Contains(actions, c.Command) {
			continue
		}
		for _, spec := range c.Key {
			for _, seq := range parseBinding(spec, prefixes) {
				out = append(out, Binding{Action: c.Command, Keys: seq})
			}
		}
	}
	return out
}

func (cfg config) prefixes() []Key {
	var prefixes []Key
	for _, spec := range cfg.Keys.Prefix {
		if k, ok := parseKey(spec); ok {
			prefixes = append(prefixes, k)
		}
	}
	if len(prefixes) == 0 {
		prefixes = []Key{{Ctrl: true, Name: "b"}}
	}
	return prefixes
}

func parseBinding(spec string, prefixes []Key) []Sequence {
	rest, hasPrefix := strings.CutPrefix(strings.TrimSpace(spec), "prefix+")
	key, ok := parseKey(rest)
	if !ok {
		return nil
	}
	if !hasPrefix {
		return []Sequence{{key}}
	}
	var out []Sequence
	for _, p := range prefixes {
		out = append(out, Sequence{p, key})
	}
	return out
}

// Herdr's names for keys that are not a single character.
var names = map[string]string{
	"space": " ", "enter": "enter", "return": "enter", "esc": "esc", "escape": "esc", "tab": "tab",
	"backspace": "backspace", "bs": "backspace", "left": "left", "right": "right", "up": "up", "down": "down",
	"minus": "-", "comma": ",", "period": ".", "slash": "/", "backslash": "\\", "quote": "'",
	"double_quote": "\"", "double-quote": "\"", "semicolon": ";", "colon": ":", "percent": "%",
	"ampersand": "&", "backtick": "`", "plus": "+",
}

// parseKey reads a key the way Herdr's config does: modifiers in any case, an uppercase letter as
// shift and that letter, other names in any case.
func parseKey(spec string) (Key, bool) {
	spec = strings.TrimSpace(spec)
	var k Key
	name := ""
	switch {
	case spec == "+":
		return Key{Name: "+"}, true
	case strings.HasSuffix(spec, "++"):
		spec, name = spec[:len(spec)-2], "+"
	}
	for _, part := range strings.Split(spec, "+") {
		part = strings.TrimSpace(part)
		switch strings.ToLower(part) {
		case "":
			return Key{}, false
		case "ctrl", "control":
			k.Ctrl = true
		case "alt", "option", "meta":
			k.Alt = true
		case "shift":
			k.Shift = true
		case "cmd", "command", "super", "hyper":
			// Valid in Herdr, but a terminal program never sees these modifiers.
			return Key{}, false
		default:
			if name != "" {
				return Key{}, false
			}
			name = part
		}
	}
	switch r := []rune(name); {
	case name == "":
		return Key{}, false
	case names[strings.ToLower(name)] != "":
		name = names[strings.ToLower(name)]
	case len(r) == 1 && r[0] >= 'A' && r[0] <= 'Z':
		k.Shift, name = true, strings.ToLower(name)
	case len(r) == 1:
	case isFunctionKey(strings.ToLower(name)):
		name = strings.ToLower(name)
	default:
		return Key{}, false
	}
	if name == "tab" && k.Shift {
		k.Shift, name = false, "backtab"
	}
	k.Name = name
	return k, true
}

func isFunctionKey(name string) bool {
	n, err := strconv.ParseUint(strings.TrimPrefix(name, "f"), 10, 8)
	return strings.HasPrefix(name, "f") && err == nil && n > 0
}

// FromEvent names a key press the way Herdr's config does.
func FromEvent(ev *tcell.EventKey) Key {
	mods := ev.Modifiers()
	k := Key{Ctrl: mods&tcell.ModCtrl != 0, Alt: mods&tcell.ModAlt != 0, Shift: mods&tcell.ModShift != 0}
	switch key := ev.Key(); {
	case key == tcell.KeyBackspace || key == tcell.KeyBackspace2:
		k.Name = "backspace"
	case key == tcell.KeyBacktab:
		k.Shift, k.Name = false, "backtab"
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

type Matcher struct {
	bindings []Binding
	typed    Sequence
}

func NewMatcher(bindings []Binding) *Matcher { return &Matcher{bindings: bindings} }

type Result int

const (
	NoMatch Result = iota
	// Partial holds the key back as the start of a binding.
	Partial
	Matched
)

type Match struct {
	Result Result
	Action string
	// Release is set when the keys held back before this one start no binding after all.
	Release bool
}

// A key that breaks off a sequence is tried again on its own, as the start of another binding.
func (m *Matcher) Feed(k Key) Match {
	broken := len(m.typed) > 0
	m.typed = append(m.typed, k)
	if r, action := m.match(); r != NoMatch || !broken {
		return Match{Result: r, Action: action}
	}
	m.typed = Sequence{k}
	r, action := m.match()
	return Match{Result: r, Action: action, Release: true}
}

// Takes reports whether Feed would hold k back or match it, without feeding it.
func (m *Matcher) Takes(k Key) bool {
	peek := Matcher{bindings: m.bindings, typed: slices.Clone(m.typed)}
	return peek.Feed(k).Result != NoMatch
}

func (m *Matcher) match() (Result, string) {
	partial := false
	for _, b := range m.bindings {
		if len(b.Keys) < len(m.typed) || !slices.Equal(b.Keys[:len(m.typed)], m.typed) {
			continue
		}
		if len(b.Keys) == len(m.typed) {
			m.typed = nil
			return Matched, b.Action
		}
		partial = true
	}
	if partial {
		return Partial, ""
	}
	m.typed = nil
	return NoMatch, ""
}
