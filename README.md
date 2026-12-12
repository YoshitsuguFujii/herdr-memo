# herdr-memo

[日本語はこちら](README_jp.md)

A sticky note for each [Herdr](https://herdr.dev) tab. A shortcut key shows a narrow memo pane on the
right, the same key hides it. Keep what you are doing and what comes next beside your coding agents without
getting in their way.

![Showing and hiding the memo pane with prefix+m](docs/images/toggle.gif)

herdr-memo is an unofficial plugin made by an individual, not affiliated with the Herdr project.

## Features

- One memo per tab, stored as a plain Markdown file
- Show and hide it with a shortcut key; hiding gives the tab its layout back
- Opens without taking focus from your pane
- Saves as you type, and comes back after Herdr restarts
- Remembers the width you resize it to, per tab
- Popup view too, switched to automatically when the screen is too narrow
- Built-in [vim keys](#vim-keys) (optional): moves, operators and text objects, visual mode with
  rectangles, search, `Ctrl-A` / `Ctrl-X` on numbers, undo, redo and `.`. No Vim or Neovim needed
- `append` adds lines from the command line, for example from an agent hook
- No background process: it starts only when needed

## Install

Requires Herdr 0.9.5 or later on macOS or Linux, and Go 1.24 or later.

```sh
herdr plugin install YoshitsuguFujii/herdr-memo
```

Herdr clones the repository and runs `go build`. To use a local checkout instead:

```sh
git clone https://github.com/YoshitsuguFujii/herdr-memo
cd herdr-memo
go build -o bin/herdr-memo ./cmd/herdr-memo
herdr plugin link .
```

### Key bindings

`prefix` is Herdr's prefix key, `Ctrl-B` by default.

Run `init` once, with Herdr running. It adds `prefix+m`, `prefix+i` and `prefix+f` to Herdr's
`config.toml`, backs an existing file up first, and reloads Herdr's config. A key already in use is
skipped.

```sh
herdr plugin action invoke init --plugin herdr-memo
```

`init` runs as a plugin action: the command returns at once, and what `init` did goes to the plugin's
log, which Herdr keeps in memory. To read it:

```sh
herdr plugin log list --plugin herdr-memo --limit 200 | jq -r '[.result.logs[] | select(.action_id == "init")] | last | .status, (.error, .stdout, .stderr | values)'
```

The first line is the status. `running` means `init` has not finished yet; read again. `succeeded` is
followed by the keys it added and skipped and where the backup is; `failed` by the reason. `null` means
the log has no run of `init`.

To change a key later, edit `~/.config/herdr/config.toml`. The bindings `init` adds look like this:

```toml
[[keys.command]]
key = "prefix+m"
type = "plugin_action"
command = "herdr-memo.toggle"
description = "toggle memo"

[[keys.command]]
key = "prefix+i"
type = "plugin_action"
command = "herdr-memo.edit"
description = "edit memo"

[[keys.command]]
key = "prefix+f"
type = "plugin_action"
command = "herdr-memo.popup"
description = "memo popup"
```

To remember them: `m` for memo, `i` for insert, `f` for floating.

## Usage

| Key | Action | What it does |
|---|---|---|
| `prefix+m` | `herdr-memo.toggle` | Show or hide the memo pane of the current tab |
| `prefix+i` | `herdr-memo.edit` | Show the memo pane and move focus into it. In the memo pane, move focus back to your pane |
| `Esc` | | In the memo pane, move focus back to your pane; in a popup, close it. With vim keys on, both happen only from normal mode |
| `prefix+f` | `herdr-memo.popup` | Show the memo in a popup, whatever the width |
| | `herdr-memo.show` / `herdr-memo.hide` | Show only / hide only |

![Editing the memo with prefix+i and going back with Esc](docs/images/edit.gif)

![Opening the memo as a popup with prefix+f](docs/images/popup.gif)

### Editing

- Typing inserts text, and the memo saves a moment later in the background
- `Enter`, `Backspace`, `Delete` (`Ctrl-D`), arrow keys (`Ctrl-B` / `Ctrl-F` / `Ctrl-P` / `Ctrl-N`),
  `Home` / `End` (`Ctrl-A` / `Ctrl-E`) and `PageUp` / `PageDown` work as usual. `Tab` inserts two spaces.
  With [vim keys](#vim-keys), `Ctrl-D` scrolls half a screen in normal and visual mode, where `Ctrl-A` is
  not `Home`
- In the memo pane, a key set as Herdr's prefix (`Ctrl-B` by default) goes to Herdr, not to the memo. Press
  it twice to send it to the memo
- Headings are drawn bold in your terminal theme's blue, and checked items (`- [x]`) dim. Everything else
  is shown as written
- Click to move the cursor, and scroll with the wheel, in the memo pane and in a popup. To select text with
  a drag, or to paste with a middle click in a Linux terminal, hold the key your terminal uses to get past
  mouse reporting, such as Shift (Option in iTerm2)
- Input methods (IME) work: the terminal cursor sits where you type
- A popup closes on `Esc` or on the keys bound to `toggle`, `popup`, `hide` or `edit`

When the memo changes from outside while you type, or a save fails, nothing you typed is lost:
see [docs/behavior.md](docs/behavior.md).

### Vim keys

The memo can be edited with vim keys. They are off by default. To turn them on, put `vim = true` in
`config.toml` in the folder `herdr plugin config-dir herdr-memo` prints. It applies the next time the memo
pane or popup opens.

- The memo starts in normal mode, also when you come back to it from another app. `Esc` goes back to
  normal mode from insert mode or visual mode, and closes a search; `Esc` in normal mode goes back to your
  pane, or closes a popup
- `Ctrl-C` goes back to normal mode as `Esc` does, but never leaves the memo
- The bottom row shows `-- INSERT --`, `-- VISUAL --`, `-- VISUAL LINE --` or `-- VISUAL BLOCK --`

| Kind | Keys |
|---|---|
| Insert | `i` `a` `I` `A` `o` `O` `s` `S` `C` |
| Move | `h` `j` `k` `l` `w` `b` `e` `0` `^` `$` `gg` `G`, `f` `F` `t` `T` and `;` `,` to find a character again, `Ctrl-D` `Ctrl-U` for half a screen |
| Search | `/`, then the text and `Enter`; `n` `N` for the next and previous, `*` for the word under the cursor |
| Operators | `d` `c` `y` `>` `<`, followed by a move (`dw` `de` `db` `d$` `dG` `dt)`), by a text object, or by themselves for whole lines (`dd` `cc` `yy` `>>` `<<`) |
| Text objects | `iw` `aw` `iW` `aW` `i"` `a"` `i'` `a'` `i(` `a(` `i[` `a[` `i{` `a{` |
| Edit | `x` `X` `D` `Y` `p` `P` `r` `J` `~`, `Ctrl-A` `Ctrl-X` to add 1 to or take 1 from a number |
| Undo | `u`, `Ctrl-R` to redo, `.` to repeat the last change |
| Visual mode | `v` for characters, `V` for lines, `Ctrl-V` for a rectangle. Moves widen the selection; `d` `x` `y` `c` `>` `<` act on it, and on a rectangle `d` `x` `y` `>` `<`. `gv` from normal mode selects the last selection again |
| Command line | `:q` (or `:quit` `:wq` `:x` `:qa` `:wqa` `:xa`) leaves the memo as `Esc` in normal mode does, and `:q!` (or any of them with `!`) hides the memo pane as well when your panes are beside it. With only the memo left in the tab, `:q!` closes the tab and `:q` only tells you so. `:w` and `:w!` do nothing: the memo is saved as you type |

- Counts work: `3j`, `2dd`, `d2w`, `3.`
- `>>` and `<<` indent by two spaces
- `>` and `<` in visual mode keep the selection, so another `>` indents one step more
- A rectangle takes the same screen columns of each line, and a wide character (such as Japanese) that its
  edge cuts through is taken whole. `>` and `<` on it indent its lines. Its `y` copies its lines joined with
  line breaks
- `Ctrl-A` and `Ctrl-X` change the number under the cursor, or the first one after it on its line. Only
  decimal numbers; as in vim, a `-` right before the digits makes the number negative
- If Herdr's prefix is `Ctrl-A`, `Ctrl-A` in the memo pane goes to Herdr. Press it twice to send it to the
  memo. In a popup, `Ctrl-A` waits for the next key, and when the two are not a key binding, `Ctrl-A` goes
  to the memo, where in normal mode it changes a number (`u` takes it back)
- `/` finds the text as typed, not a pattern, and goes round past either end of the memo
- The text searched for stays lit wherever it is in the memo: as you type it after `/`, and after `Enter`,
  `n`, `N` or `*`. A change to the text puts the matches out, and `n` lights them again
- A yank (`y`, `yy`, `Y`, `y` in visual mode) also copies the text to your system clipboard through the
  terminal (OSC 52), which Herdr passes on. Text deleted or changed (`d`, `x`, `c`) is not copied
- Not supported: `:` commands, named registers, macros and marks; `Ctrl-A` and `Ctrl-X` in visual mode,
  and on hexadecimal, octal or binary numbers; on a rectangle, `c`, and `I` `A` on each of its lines, and
  putting a yanked rectangle back as a rectangle (`p` puts its lines as text). Unlike vim, `>` and `<` on a
  rectangle indent its whole lines rather than shift the text from its left edge, and `$` does not stretch
  a rectangle to the end of each line
- `O`, `^` or `[` typed right after `Esc` can be read as the start of a terminal control code, and
  then it and the keys typed after it do not arrive. Leave a moment after `Esc`
- A key typed with Alt, or with Option where the terminal sends Option as Meta, reads as `Esc` followed
  by that key: the terminal sends the two the same way

### Width

- The memo pane starts 36 columns wide. Resize it with Herdr's resize keys and the tab keeps that
  width for the next time
- It opens to the right of the rightmost pane on the rows you are on. If that would leave the neighbor
  fewer than 40 columns, the memo opens as a popup instead
- A popup is 60% of the screen wide and 70% high, but never narrower than the memo pane

### When only the memo is left

When your other panes close and only the memo pane is left in the tab, hiding it does nothing: Herdr
would close the tab, and the memo with it. The memo pane's bottom row gives a short hint, and Herdr
notifies you: split a pane to keep working in the tab, or close the tab, which deletes the memo too.
To close it from the memo, click the `[x] Close tab` button at the top right twice, or type `:q!` with
vim keys on.
Whether and where the notification appears follows Herdr's `[ui.toast]` settings, and `delivery` is off
by default; the bottom row shows the hint regardless of the delivery setting. See
[the last pane of a tab](docs/behavior.md#the-last-pane-of-a-tab).

The memo pane stays so that closing your last pane does not delete the memo by surprise. To close the
tab instead once your last pane in it closes, put `close_tab_when_only_memo_left = true` in `config.toml`
in the folder `herdr plugin config-dir herdr-memo` prints. It applies as soon as it is saved.

> [!WARNING]
> With this setting on, closing your last pane in a tab deletes the tab's memo too, with no question and
> no notification. Move what you want to keep out of the memo first.

![Closing the tab left with only the memo, with :q!](docs/images/close.gif)

## Command line

The binary is `bin/herdr-memo` in the plugin folder. Run it from a Herdr pane, where it acts on that
pane's tab, or pass `--tab <tab_id>`.

`herdr plugin list --json` shows the plugin folder. An alias lets you run it from anywhere:

```sh
alias herdr-memo="$(herdr plugin list --json --plugin herdr-memo | jq -r '.result.plugins[0].plugin_root')/bin/herdr-memo"
herdr-memo append "waiting for review"
herdr-memo list
herdr-memo clear
```

| Command | What it does |
|---|---|
| `toggle`, `show`, `hide`, `edit`, `popup` | Same as the actions |
| `append <text>` | Add a line at the end of the memo. Text after `--` is taken as written |
| `clear` | Empty the memo |
| `list` | List the memos of this Herdr session: tab, last modified, first line. Each backup of unsaved text gets a line of its own: tab, `unsaved copy`, file path |
| `path` | Print the memo's file path, to open it in another editor |
| `purge` | Delete every memo of every session, with the backups of unsaved text. Asks first; `--yes` skips the question |

![Adding a line from the command line with append](docs/images/append.gif)

## Data

```
$XDG_STATE_HOME/herdr/plugins/herdr-memo/   (default ~/.local/state/herdr/plugins/herdr-memo/)
  memos/<session>/<workspace>_<tab>.md      the memo, as you wrote it
  memos/<session>/.<workspace>_<tab>.unsaved-*.md   backup of text that could not be saved as the memo
  tabs/<session>/<workspace>_<tab>.json     the memo pane's id and width
```

- `<session>` is `default` or the name of a named Herdr session, so sessions never share memos
- Files are created `0600` and folders `0700`
- A crash while saving never leaves a broken file: the memo keeps the previous or the new text

A memo is deleted:

- When its tab or the workspace holding it closes, including when the tab's last pane is closed
  or the shell in it exits
- When Herdr starts and the tab was not restored (for example, Herdr crashed and could not restore
  the session)
- With `clear` (empties it) or `purge`

The backups of unsaved text go with the memo, except on `clear`. Quitting and restarting Herdr keeps
the memos of restored tabs. If Herdr cannot tell herdr-memo which tabs exist when a pane closes or
Herdr starts, nothing is deleted then.

## Limitations

- A popup always appears in the middle of the screen; Herdr 0.9.5 has no way to place it.
- Herdr reuses the ids of closed tabs after a restart. herdr-memo forgets memos of tabs that are gone
  at startup and when a new tab appears, but if Herdr loses its saved session and starts from scratch,
  the old first tab's memo can appear in the new first tab: Herdr has no tab identity that survives a
  restart.
- Windows is not supported.

## Uninstall

Herdr keeps a plugin's state folder after uninstalling, so delete the memos first if you want them
gone. `purge` keeps the record of a memo pane that may be open (its pane id and width), so hide the
memo panes first to leave nothing behind:

```sh
bin/herdr-memo purge
herdr plugin uninstall herdr-memo
```

Remove the key bindings from `config.toml`.

## Development

```sh
go test ./...
```

`scripts/` holds checks that drive an isolated Herdr server; each script's header says how to run it.
A script does nothing unless the wrapper it is given keeps the server's socket inside the wrapper's
own folder.

## License

MIT
