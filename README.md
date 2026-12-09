# herdr-memo

[日本語はこちら](README_jp.md)

A scratch memo for each [Herdr](https://herdr.dev) tab. One key shows a narrow memo pane on the
right of the tab, the same key hides it. Keep what you are doing and what comes next beside your
coding agents without getting in their way.

herdr-memo is an unofficial, community-made plugin. The Herdr project neither makes nor endorses it.

- One memo per tab, stored as a plain Markdown file
- Opens without taking the keyboard from your pane
- Type straight into it; it saves as you type; `Esc` or the edit key again returns you to your pane
- Remembers, per tab, how wide you made it; a memo pane open when Herdr quits is open again after
  Herdr restores the tab
- When the tab is too narrow, it opens as a popup instead, and the same key closes it
- Forgets the memo when you close the tab
- No background process: it runs only while a key, a hook or the memo pane needs it

## Requirements

- Herdr 0.9.5 or later, on macOS or Linux
- Go 1.24 or later to build

## Install

```sh
herdr plugin install <owner>/herdr-memo
```

Herdr clones the repository and runs `go build`. To use a local checkout instead:

```sh
git clone https://github.com/<owner>/herdr-memo
cd herdr-memo
go build -o bin/herdr-memo ./cmd/herdr-memo
herdr plugin link .
```

## Key bindings

herdr-memo does not change your Herdr config. Add bindings to `~/.config/herdr/config.toml`:

```toml
[[keys.command]]
key = "prefix+m"
type = "plugin_action"
command = "herdr-memo.toggle"
description = "toggle memo"

[[keys.command]]
key = "prefix+e"
type = "plugin_action"
command = "herdr-memo.edit"
description = "edit memo"

[[keys.command]]
key = "prefix+o"
type = "plugin_action"
command = "herdr-memo.popup"
description = "memo popup"
```

Then run `herdr server reload-config`. `prefix+e` and `prefix+o` are Herdr's default keys for
`edit_scrollback` and `open_notification_target`; these bindings take their place. If you use those
actions, bind them to other keys in `[keys]`, or choose other keys here.

`prefix+e` moves the keyboard into the memo pane, opening it if it is closed. Pressed again in the
memo pane, it moves the keyboard back to the pane you came from, so one key goes back and forth.

| Action | What it does |
|---|---|
| `herdr-memo.toggle` | Show or hide the memo pane of the current tab |
| `herdr-memo.edit` | Show the memo pane and move the keyboard into it; in the memo pane, move it back to your pane |
| `herdr-memo.show` / `herdr-memo.hide` | Show / hide only |
| `herdr-memo.popup` | Show the memo in a popup, whatever the width |

## Editing

Typing inserts text. `Enter`, `Backspace`, `Delete` (also `Ctrl-D`), arrow keys (also `Ctrl-B` /
`Ctrl-F` / `Ctrl-P` / `Ctrl-N`), `Home` / `End` (also `Ctrl-A` / `Ctrl-E`) and `PageUp` /
`PageDown` work as usual; `Tab` inserts two spaces. Pasted letters, line breaks and tabs go in as
they are; other control keys in a paste are dropped. Headings are drawn bold and checked items
(`- [x]`) dim; control characters are drawn as symbols such as `␛`; everything else is shown as
written.

`Esc`, or the key bound to `herdr-memo.edit`, ends editing: the memo pane stays and the keyboard goes
back to the pane you came from. A popup closes on `Esc` or on any key you bound to `herdr-memo.toggle`, `herdr-memo.popup`,
`herdr-memo.hide` or `herdr-memo.edit`; a key bound to `herdr-memo.show` does nothing there. Herdr
gives a popup every key, so the popup reads your `config.toml` to recognize those keys. A prefix
key followed by a key bound to none of them goes to the memo as typed.

Each change is written to the file a moment after you make it, in the background. When the memo
changes from outside while it is open, for example with `append`, the screen shows the new text.
If you were typing at that moment, both are kept: lines appended at the end go after your text, and
any other change is added below a `## Changed outside herdr-memo` heading, with a note on the
bottom row until your next key. If the memo was cleared from outside while you typed, your text is
kept, and the bottom row says so. If a save fails, the bottom row says so and the memo keeps trying every second. While the
memo cannot be saved, a popup stays open on `Esc`; closing it again keeps your text in a copy beside
the memo. A memo pane closed by Herdr in that state leaves the same copy. `list` shows where each
copy is.

Text from an input method is inserted at the terminal cursor, which sits where you type.

## Width

The memo pane is 36 columns wide until you resize it with Herdr's resize keys. The tab then keeps
that width and uses it the next time the pane opens. A width that would leave the neighbor fewer
than 40 columns is not kept, and neither is a width the pane gets because its neighbor closed.

The pane opens to the right of the rightmost pane on the rows you are on. If that would leave the neighbor with fewer than 40 columns, the memo
opens as a popup instead.

A popup is 60% of the screen wide and 70% high. On a narrow screen it is as wide as the memo pane
would be instead, so the lines wrap where they do in the pane.

Showing or hiding the pane resizes the neighbor once, as resizing a terminal window would.

## Command line

The binary is `bin/herdr-memo` in the plugin folder. Run it from a Herdr pane, where it acts on that
pane's tab, or pass `--tab <tab_id>`.

| Command | What it does |
|---|---|
| `toggle`, `show`, `hide`, `edit`, `popup` | Same as the actions |
| `append <text>` | Add a line at the end of the memo, for example from an agent hook. Text after `--` is taken as written |
| `clear` | Empty the memo |
| `list` | List the memos of this Herdr session: tab, last change, first line. Each copy of a memo that could not be saved gets a line of its own: tab, `unsaved copy`, file path |
| `path` | Print the memo's file path, to open it in another editor |
| `purge` | Delete every memo of every session, with the copies of unsaved text; asks first, `--yes` skips the question |

## Where memos live

```
$XDG_STATE_HOME/herdr/plugins/herdr-memo/   (default ~/.local/state/herdr/plugins/herdr-memo/)
  memos/<session>/<workspace>_<tab>.md      the memo, as you wrote it
  memos/<session>/.<workspace>_<tab>.unsaved-*.md   text that could not be saved as the memo
  tabs/<session>/<workspace>_<tab>.json     the memo pane's id and width
```

`<session>` is `default` or the name of a named Herdr session, so sessions never share memos.
Files are created `0600` and folders `0700`. Every save writes a temporary file and renames it over
the memo, so a crash leaves the previous or the new text, never a broken file.

## When a memo is deleted

- When you close its tab, or the workspace that holds the tab
- When Herdr starts and the tab was not restored (for example, Herdr crashed and could not restore
  the session). If Herdr cannot tell herdr-memo which tabs exist, nothing is deleted
- With `clear` (empties it) or `purge`

The copies of text that could not be saved go with the memo, except on `clear`.

Quitting and restarting Herdr keeps memos of restored tabs.

## Uninstall

Herdr keeps a plugin's state folder after uninstalling, so delete the memos first if you want them
gone. `purge` keeps the record of a memo pane that may be open (its pane id and width), so hide the
memo panes first to leave nothing behind:

```sh
bin/herdr-memo purge
herdr plugin uninstall herdr-memo
```

Remove the key bindings from `config.toml`.

## Limitations

- A popup always appears in the middle of the screen; Herdr 0.9.5 has no way to place it.
- Herdr reuses the ids of closed tabs after a restart. herdr-memo forgets memos of tabs that are gone
  at startup and when a new tab appears, but if Herdr loses its saved session and starts from scratch,
  the old first tab's memo can appear in the new first tab: Herdr has no tab identity that survives a
  restart.
- Windows is not supported.

## Development

```sh
go test ./...
```

`scripts/` holds checks that drive an isolated Herdr server (its own `XDG_CONFIG_HOME` and
`XDG_STATE_HOME`) with a terminal client attached: one SIGWINCH per show and hide, remembered width,
editing, popup, restart, crash and rapid toggling. Each script's header says how to run it. A script
does nothing unless the wrapper it is given keeps the server's socket inside the wrapper's own folder.

## License

MIT
