package keys

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/gdamore/tcell/v2"
)

func writeConfig(t *testing.T, text string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.toml")
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func feedAll(m *Matcher, evs ...*tcell.EventKey) Result {
	var r Result
	for _, ev := range evs {
		r = m.Feed(FromEvent(ev)).Result
	}
	return r
}

var (
	ctrlB = tcell.NewEventKey(tcell.KeyCtrlB, 0, tcell.ModCtrl)
	m     = tcell.NewEventKey(tcell.KeyRune, 'm', 0)
)

func TestThePrefixBindingClosesWithTheDefaultPrefix(t *testing.T) {
	cfg := writeConfig(t, `
[[keys.command]]
key = "prefix+m"
type = "plugin_action"
command = "herdr-memo.toggle"

[[keys.command]]
key = "prefix+x"
type = "plugin_action"
command = "other.plugin.action"
`)
	matcher := NewMatcher(Bindings(cfg, "herdr-memo.toggle"))
	if r := feedAll(matcher, ctrlB); r != Partial {
		t.Fatalf("prefix alone: %v", r)
	}
	if r := feedAll(matcher, m); r != Matched {
		t.Fatalf("prefix then m: %v", r)
	}
	if r := feedAll(matcher, ctrlB, tcell.NewEventKey(tcell.KeyRune, 'x', 0)); r != NoMatch {
		t.Fatalf("another plugin's binding: %v", r)
	}
}

func TestACustomPrefixAndAShiftedKeyAreRecognized(t *testing.T) {
	cfg := writeConfig(t, `
[keys]
prefix = "ctrl+a"

[[keys.command]]
key = "prefix+shift+m"
type = "plugin_action"
command = "herdr-memo.toggle"
`)
	matcher := NewMatcher(Bindings(cfg, "herdr-memo.toggle"))
	ctrlA := tcell.NewEventKey(tcell.KeyCtrlA, 0, tcell.ModCtrl)
	if r := feedAll(matcher, ctrlA, tcell.NewEventKey(tcell.KeyRune, 'M', tcell.ModShift)); r != Matched {
		t.Fatalf("ctrl+a then M: %v", r)
	}
	if r := feedAll(matcher, ctrlB, m); r != NoMatch {
		t.Fatalf("the default prefix should not match: %v", r)
	}
}

// Under the kitty keyboard protocol a control chord can arrive as a letter with the Ctrl modifier.
func TestAControlChordMatchesInEitherEncoding(t *testing.T) {
	cfg := writeConfig(t, `
[[keys.command]]
key = "ctrl+alt+n"
type = "plugin_action"
command = "herdr-memo.toggle"
`)
	matcher := NewMatcher(Bindings(cfg, "herdr-memo.toggle"))
	if r := feedAll(matcher, tcell.NewEventKey(tcell.KeyCtrlN, 0, tcell.ModCtrl|tcell.ModAlt)); r != Matched {
		t.Fatalf("control code: %v", r)
	}
	if r := feedAll(matcher, tcell.NewEventKey(tcell.KeyRune, 'n', tcell.ModCtrl|tcell.ModAlt)); r != Matched {
		t.Fatalf("letter with modifiers: %v", r)
	}
}

func TestNamedKeysAndPunctuationAreRecognized(t *testing.T) {
	cfg := writeConfig(t, `
[[keys.command]]
key = "f12"
type = "plugin_action"
command = "herdr-memo.popup"

[[keys.command]]
key = "prefix+minus"
type = "plugin_action"
command = "herdr-memo.toggle"
`)
	matcher := NewMatcher(Bindings(cfg, "herdr-memo.toggle", "herdr-memo.popup"))
	if r := feedAll(matcher, tcell.NewEventKey(tcell.KeyF12, 0, 0)); r != Matched {
		t.Fatalf("f12: %v", r)
	}
	if r := feedAll(matcher, ctrlB, tcell.NewEventKey(tcell.KeyRune, '-', 0)); r != Matched {
		t.Fatalf("prefix then -: %v", r)
	}
}

func TestWithoutAReadableConfigNothingIsBound(t *testing.T) {
	if got := Bindings(filepath.Join(t.TempDir(), "missing.toml"), "herdr-memo.toggle"); len(got) != 0 {
		t.Fatalf("bindings %v", got)
	}
	if got := Bindings(writeConfig(t, "not = [toml"), "herdr-memo.toggle"); len(got) != 0 {
		t.Fatalf("bindings from broken config %v", got)
	}
}

func TestAKeyThatBreaksOffAPrefixSequenceStillMatchesItsOwnBinding(t *testing.T) {
	cfg := writeConfig(t, `
[[keys.command]]
key = "prefix+m"
type = "plugin_action"
command = "herdr-memo.toggle"

[[keys.command]]
key = "f12"
type = "plugin_action"
command = "herdr-memo.popup"
`)
	matcher := NewMatcher(Bindings(cfg, "herdr-memo.toggle", "herdr-memo.popup"))
	if r := feedAll(matcher, ctrlB, tcell.NewEventKey(tcell.KeyF12, 0, 0)); r != Matched {
		t.Fatalf("prefix then f12: %v", r)
	}
	if r := feedAll(matcher, ctrlB, ctrlB, m); r != Matched {
		t.Fatalf("prefix twice then m: %v", r)
	}
}

// Herdr reads an uppercase letter as shift and that letter; "Prefix+" is not the prefix.
func TestAnUppercaseLetterInABindingMeansShiftLikeInHerdr(t *testing.T) {
	cfg := writeConfig(t, `
[[keys.command]]
key = "prefix+M"
type = "plugin_action"
command = "herdr-memo.toggle"

[[keys.command]]
key = "Prefix+x"
type = "plugin_action"
command = "herdr-memo.toggle"
`)
	matcher := NewMatcher(Bindings(cfg, "herdr-memo.toggle"))
	if r := feedAll(matcher, ctrlB, tcell.NewEventKey(tcell.KeyRune, 'M', tcell.ModShift)); r != Matched {
		t.Fatalf("prefix then M: %v", r)
	}
	if r := feedAll(matcher, ctrlB, m); r != NoMatch {
		t.Fatalf("prefix then m: %v", r)
	}
	if r := feedAll(matcher, ctrlB, tcell.NewEventKey(tcell.KeyRune, 'x', 0)); r != NoMatch {
		t.Fatalf("a binding Herdr rejects: %v", r)
	}
}

func TestPrefixesAndKeysGivenAsListsAreAllRecognized(t *testing.T) {
	cfg := writeConfig(t, `
[keys]
prefix = ["ctrl+a", "ctrl+b"]

[[keys.command]]
key = ["prefix+m", "alt+m"]
type = "plugin_action"
command = "herdr-memo.toggle"
`)
	matcher := NewMatcher(Bindings(cfg, "herdr-memo.toggle"))
	ctrlA := tcell.NewEventKey(tcell.KeyCtrlA, 0, tcell.ModCtrl)
	for name, keys := range map[string][]*tcell.EventKey{
		"first prefix":  {ctrlA, m},
		"second prefix": {ctrlB, m},
		"second key":    {tcell.NewEventKey(tcell.KeyRune, 'm', tcell.ModAlt)},
	} {
		if r := feedAll(matcher, keys...); r != Matched {
			t.Errorf("%s: %v", name, r)
		}
	}
}

func TestHerdrsKeyNamesAreRecognized(t *testing.T) {
	cfg := writeConfig(t, `
[[keys.command]]
key = "prefix+percent"
type = "plugin_action"
command = "herdr-memo.toggle"

[[keys.command]]
key = "prefix+return"
type = "plugin_action"
command = "herdr-memo.toggle"
`)
	matcher := NewMatcher(Bindings(cfg, "herdr-memo.toggle"))
	if r := feedAll(matcher, ctrlB, tcell.NewEventKey(tcell.KeyRune, '%', 0)); r != Matched {
		t.Fatalf("prefix then %%: %v", r)
	}
	if r := feedAll(matcher, ctrlB, tcell.NewEventKey(tcell.KeyEnter, 0, 0)); r != Matched {
		t.Fatalf("prefix then enter: %v", r)
	}
}

func TestAKeyThatBreaksOffAPrefixReleasesThePrefixAndAMatchNamesItsAction(t *testing.T) {
	cfg := writeConfig(t, `
[[keys.command]]
key = "prefix+m"
type = "plugin_action"
command = "herdr-memo.toggle"

[[keys.command]]
key = "prefix+s"
type = "plugin_action"
command = "herdr-memo.show"
`)
	matcher := NewMatcher(Bindings(cfg, "herdr-memo.toggle", "herdr-memo.show"))
	if got := matcher.Feed(FromEvent(ctrlB)); got != (Match{Result: Partial}) {
		t.Fatalf("prefix: %+v", got)
	}
	if got := matcher.Feed(FromEvent(tcell.NewEventKey(tcell.KeyRune, 'x', 0))); got != (Match{Result: NoMatch, Release: true}) {
		t.Fatalf("prefix then x: %+v", got)
	}
	matcher.Feed(FromEvent(ctrlB))
	if got := matcher.Feed(FromEvent(tcell.NewEventKey(tcell.KeyRune, 's', 0))); got != (Match{Result: Matched, Action: "herdr-memo.show"}) {
		t.Fatalf("prefix then s: %+v", got)
	}
}
