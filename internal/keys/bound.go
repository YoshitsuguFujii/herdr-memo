package keys

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"slices"

	"github.com/BurntSushi/toml"
)

// Bound is every key Herdr's config binds: Herdr's own actions and each [[keys.command]].
type Bound struct {
	prefixes []Key
	uses     []use
	commands map[string]string
}

type use struct {
	keys Sequence
	what string
}

// herdrDefaults are the prefix bindings of Herdr's own actions that config.toml does not have to set,
// from KeysConfig::default in Herdr's src/config/model.rs. switch_tab (prefix+1..9) is left out: it is a
// range, not a key, and init writes no digit key.
var herdrDefaults = map[string]string{
	"help": "prefix+?", "settings": "prefix+s", "new_workspace": "prefix+shift+n",
	"new_worktree": "prefix+shift+g", "rename_workspace": "prefix+shift+w", "close_workspace": "prefix+shift+d",
	"workspace_picker": "prefix+w", "goto": "prefix+g", "detach": "prefix+q", "reload_config": "prefix+shift+r",
	"open_notification_target": "prefix+o", "new_tab": "prefix+c", "rename_tab": "prefix+shift+t",
	"previous_tab": "prefix+p", "next_tab": "prefix+n", "close_tab": "prefix+shift+x",
	"rename_pane": "prefix+shift+p", "edit_scrollback": "prefix+e", "copy_mode": "prefix+[",
	"focus_pane_left": "prefix+h", "focus_pane_down": "prefix+j", "focus_pane_up": "prefix+k",
	"focus_pane_right": "prefix+l", "swap_pane_left": "prefix+shift+h", "swap_pane_down": "prefix+shift+j",
	"swap_pane_up": "prefix+shift+k", "swap_pane_right": "prefix+shift+l", "cycle_pane_next": "prefix+tab",
	"cycle_pane_previous": "prefix+shift+tab", "split_vertical": "prefix+v", "split_horizontal": "prefix+minus",
	"close_pane": "prefix+x", "zoom": "prefix+z", "resize_mode": "prefix+r", "toggle_sidebar": "prefix+b",
}

// ReadBound reads config.toml. A missing file is Herdr's defaults; a file Herdr could not read is an error.
func ReadBound(configPath string) (Bound, error) {
	raw, err := os.ReadFile(configPath)
	if errors.Is(err, fs.ErrNotExist) {
		raw, err = nil, nil
	}
	if err != nil {
		return Bound{}, err
	}
	var cfg config
	// Every setting under [keys] as key strings: tables and non-string values read as no key.
	var actions struct {
		Keys map[string]keyList `toml:"keys"`
	}
	if _, err := toml.Decode(string(raw), &cfg); err != nil {
		return Bound{}, err
	}
	if _, err := toml.Decode(string(raw), &actions); err != nil {
		return Bound{}, err
	}
	b := Bound{prefixes: cfg.prefixes(), commands: map[string]string{}}
	for _, action := range slices.Sorted(maps.Keys(herdrDefaults)) {
		if _, set := actions.Keys[action]; !set {
			b.add([]string{herdrDefaults[action]}, fmt.Sprintf("Herdr's %s", action))
		}
	}
	for _, action := range slices.Sorted(maps.Keys(actions.Keys)) {
		if action != "prefix" {
			b.add(actions.Keys[action], fmt.Sprintf("Herdr's %s", action))
		}
	}
	for _, c := range cfg.Keys.Command {
		b.add(c.Key, fmt.Sprintf("[[keys.command]] %q", c.Command))
		if _, seen := b.commands[c.Command]; !seen && c.Type == "plugin_action" && len(c.Key) > 0 {
			b.commands[c.Command] = c.Key[0]
		}
	}
	return b, nil
}

func (b *Bound) add(specs []string, what string) {
	for _, spec := range specs {
		for _, seq := range parseBinding(spec, b.prefixes) {
			b.uses = append(b.uses, use{keys: seq, what: what})
		}
	}
}

// UsedBy names what runs on the key spec, such as "prefix+m".
func (b Bound) UsedBy(spec string) (what string, used bool) {
	for _, seq := range parseBinding(spec, b.prefixes) {
		for _, u := range b.uses {
			if slices.Equal(u.keys, seq) {
				return u.what, true
			}
		}
	}
	return "", false
}

// KeyOf returns the key a [[keys.command]] binds to the plugin action.
func (b Bound) KeyOf(action string) (spec string, bound bool) {
	spec, bound = b.commands[action]
	return spec, bound
}
