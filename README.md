# herdr-memo

A scratch memo for each [Herdr](https://herdr.dev) tab. One key shows a narrow memo pane on the
right of the tab, the same key hides it. Keep what you are doing and what comes next beside your
coding agents without getting in their way.

- One memo per tab, stored as a plain Markdown file
- Opens without taking the keyboard from your pane
- Type straight into it; every keystroke is saved; `Esc` returns you to your pane
- Remembers, per tab, whether it was shown and how wide you made it, across Herdr restarts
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
key = "prefix+shift+m"
type = "plugin_action"
command = "herdr-memo.edit"
description = "edit memo"
```

Then run `herdr server reload-config`. Neither key is bound by default in Herdr 0.9.5.

| Action | What it does |
|---|---|
| `herdr-memo.toggle` | Show or hide the memo pane of the current tab |
| `herdr-memo.edit` | Show the memo pane and move the keyboard into it |
| `herdr-memo.show` / `herdr-memo.hide` | Show / hide only |
| `herdr-memo.popup` | Show the memo in a popup, whatever the width |

## Editing

Typing inserts text. `Enter`, `Backspace`, `Delete`, arrow keys, `Home` / `End` (also `Ctrl-A` /
`Ctrl-E`) and `PageUp` / `PageDown` work as usual; `Tab` inserts two spaces. Headings are drawn
bold and checked items (`- [x]`) dim; everything else is shown as written.

`Esc` ends editing: the memo pane stays and the keyboard goes back to the pane you came from. A popup
closes on `Esc` or on the key you bound to toggle it. Herdr gives a popup every key, so the popup
reads your `config.toml` to recognize that key.

Text from an input method is inserted at the terminal cursor, which sits where you type.

## Width

The memo pane is 36 columns wide until you resize it with Herdr's resize keys. The tab then keeps
that width and uses it the next time the pane opens. The pane opens to the right of the rightmost
pane on the rows you are on. If that would leave the neighbor with fewer than 40 columns, the memo
opens as a popup instead.

Showing or hiding the pane resizes the neighbor once, as resizing a terminal window would. herdr-memo
sizes the pane before drawing anything, so the neighbor redraws once, not twice.

## Command line

The binary is `bin/herdr-memo` in the plugin folder. Run it from a Herdr pane, where it acts on that
pane's tab, or pass `--tab <tab_id>`.

| Command | What it does |
|---|---|
| `toggle`, `show`, `hide`, `edit`, `popup` | Same as the actions |
| `append <text>` | Add a line at the end of the memo, for example from an agent hook |
| `clear` | Empty the memo |
| `list` | List the memos of this Herdr session: tab, last change, first line |
| `path` | Print the memo's file path, to open it in another editor |
| `purge` | Delete every memo of every session; asks first, `--yes` skips the question |

## Where memos live

```
$XDG_STATE_HOME/herdr/plugins/herdr-memo/   (default ~/.local/state/herdr/plugins/herdr-memo/)
  memos/<session>/<workspace>_<tab>.md      the memo: front matter, then your Markdown
  tabs/<session>/<workspace>_<tab>.json     shown or hidden, width
```

`<session>` is `default` or the name of a named Herdr session, so sessions never share memos.
Files are created `0600` and folders `0700`. Every save writes a temporary file and renames it over
the memo, so a crash leaves the previous or the new text, never a broken file.

## When a memo is deleted

- When you close its tab, or the workspace that holds the tab
- When Herdr starts and the tab was not restored (for example, Herdr crashed and could not restore
  the session). If Herdr cannot tell herdr-memo which tabs exist, nothing is deleted
- With `clear` (empties it) or `purge`

Quitting and restarting Herdr keeps memos of restored tabs.

## Uninstall

Herdr keeps a plugin's state folder after uninstalling, so delete the memos first if you want them
gone:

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
editing, popup, restart, crash and rapid toggling. Each script's header says how to run it.

## License

MIT
