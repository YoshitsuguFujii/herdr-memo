# herdr-memo

[日本語はこちら](README_jp.md)

A sticky note for each [Herdr](https://herdr.dev) tab. A shortcut key shows a narrow memo pane on the
right, the same key hides it. Keep what you are doing and what comes next beside your coding agents.

![Showing and hiding the memo pane with prefix+m](docs/images/toggle.gif)

herdr-memo is an unofficial plugin made by an individual, not affiliated with the Herdr project.

## Features

- One memo per tab, stored as a plain Markdown file
- Opens without taking focus from your pane; hiding gives the tab its layout back
- Saves as you type, and comes back after Herdr restarts
- Remembers its width per tab, and opens as a popup when the screen is too narrow
- Optional [vim keys](#vim-keys), built in: no Vim or Neovim needed
- `append` adds lines from the command line, for example from an agent hook
- No background process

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

Run `init` once, with Herdr running. It adds `prefix+m`, `prefix+i` and `prefix+f` to Herdr's
`config.toml` and reloads it, backing an existing file up first. A key already in use is skipped. `prefix` is
Herdr's prefix key, `Ctrl-B` by default.

```sh
herdr plugin action invoke init --plugin herdr-memo
```

<details>
<summary>Check that it worked</summary>

The result goes to the plugin's log:

```sh
herdr plugin log list --plugin herdr-memo --limit 200 | jq -r '[.result.logs[] | select(.action_id == "init")] | last | .status, (.error, .stdout, .stderr | values)'
```

The first line is the status. `succeeded` is followed by the keys added and skipped and where the backup
is, `failed` by the reason. `running` means it has not finished yet: read again. `null` means
the log has no run of `init`.

</details>

<details>
<summary>The bindings <code>init</code> adds (edit <code>~/.config/herdr/config.toml</code> to change a key)</summary>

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

</details>

## Usage

| Key | Action | What it does |
|---|---|---|
| `prefix+m` | `herdr-memo.toggle` | Show or hide the memo pane |
| `prefix+i` | `herdr-memo.edit` | Show the memo pane and move focus into it. In the memo pane, move focus back to your pane |
| `prefix+f` | `herdr-memo.popup` | Show the memo in a popup, whatever the width |
| `Esc` | | In the memo pane, go back to your pane; in a popup, close it (with vim keys on, only from normal mode) |
| | `herdr-memo.show` / `herdr-memo.hide` | Show only / hide only |

A popup also closes on the keys bound to `toggle`, `popup`, `hide` or `edit` (`prefix+m`, `prefix+f` and
`prefix+i` by default).

![Editing the memo with prefix+i and going back with Esc](docs/images/edit.gif)

![Opening the memo as a popup with prefix+f](docs/images/popup.gif)

### Editing

- `Enter`, `Backspace`, `Delete`, arrow keys, `Home` / `End` and `PageUp` / `PageDown` work, and so do
  the Emacs-style `Ctrl-A` `Ctrl-E` `Ctrl-B` `Ctrl-F` `Ctrl-P` `Ctrl-N` `Ctrl-D`. `Tab` inserts two spaces.
  With [vim keys](#vim-keys), `Ctrl-D` scrolls half a screen in normal and visual mode, where `Ctrl-A` is
  not `Home`
- In the memo pane, Herdr's prefix key goes to Herdr. Press it twice to send it to the memo
- Headings are drawn in bold blue, and checked items (`- [x]`) dim
- Click to move the cursor, and scroll with the wheel. To select text with a drag, or to paste with a
  middle click in a Linux terminal, hold the key your terminal uses to get past mouse reporting, such as
  Shift (Option in iTerm2)
- Input methods (IME) work

When the memo changes from outside while you type, or a save fails, nothing you typed is lost. The
details are in [docs/behavior.md](docs/behavior.md).

## Vim keys

Turn them on with `vim = true` in the [settings](#settings).

- The memo starts in normal mode, and the bottom row shows the mode, such as `-- INSERT --`
- `Esc` and `Ctrl-C` go back to normal mode. `Esc` in normal mode goes back to your pane, or closes a
  popup; `Ctrl-C` never leaves the memo

| Kind | Keys |
|---|---|
| Insert | `i` `a` `I` `A` `o` `O` `s` `S` `C` |
| Move | `h` `j` `k` `l` `w` `b` `e` `0` `^` `$` `gg` `G`, `f` `F` `t` `T` and `;` `,`, `Ctrl-D` `Ctrl-U` for half a screen |
| Search | `/`, then the text and `Enter`; `n` `N` for the next and previous, `*` for the word under the cursor |
| Operators | `d` `c` `y` `>` `<`, followed by a move or a text object, or by themselves for whole lines (`dd` `cc` `yy` `>>` `<<`) |
| Text objects | `iw` `aw` `iW` `aW` `i"` `a"` `i'` `a'` `i(` `a(` `i[` `a[` `i{` `a{` |
| Edit | `x` `X` `D` `Y` `p` `P` `r` `J` `~`, `Ctrl-A` `Ctrl-X` to add to or take from a number |
| Undo | `u`, `Ctrl-R` to redo, `.` to repeat the last change |
| Visual mode | `v` for characters, `V` for lines, `Ctrl-V` for a rectangle; `gv` selects the last selection again |
| Command line | `:q` leaves the memo (with only the memo pane left, it only says that `:q!` closes the tab). `:q!` hides the memo pane when your panes are beside it, and closes the tab when only the memo pane is left. `:wq`, `:x`, `:qa` and the like work as `:q`, and as `:q!` with `!`. `:w` does nothing: the memo is saved as you type |

- Counts work: `3j`, `2dd`, `d2w`, `3.`
- `/` finds the text as typed, not a pattern
- A yank also copies the text to your system clipboard (OSC 52)
- Not supported: `:` commands other than quitting and `:w`, named registers, macros and marks
- `O`, `^` or `[` typed right after `Esc`, and the keys typed after it, may not arrive. Leave a moment
  after `Esc`

How they differ from vim, and more details, are in [docs/behavior.md](docs/behavior.md#vim-keys).

## When only the memo is left

When your other panes close and only the memo pane is left in the tab, hiding it does nothing: Herdr
would close the tab, and the memo with it. The memo pane's bottom row gives a hint.

- To keep working in the tab, split a pane
- To close the tab, click the `[x] Close tab` button at the top right twice, or type `:q!` with vim keys.
  The memo is deleted too
- To close the tab by itself when your last pane closes, turn on `close_tab_when_only_memo_left` in the
  [settings](#settings)

![Closing the tab left with only the memo, with :q!](docs/images/close.gif)

Herdr also notifies you, if its `[ui.toast] delivery` setting lets it (off by default). With
`close_tab_when_only_memo_left` on, a pane closing gives no notification. See
[the last pane of a tab](docs/behavior.md#the-last-pane-of-a-tab).

## What the tab is working on

`task` keeps a block at the top of the memo that says what the tab is working on, so with several agent
sessions open you can tell them apart. Opening the memo shows it first, and its last line is drawn as a
rule across the pane.

```
## Task
Login bug: retry the token refresh
Dir: ~/source/app
- [x] 1-1 reproduce it
- [ ] 1-2 fix it
<!-- end of task -->
(the rest of your memo, which task never changes)
```

Only a memo whose first line is `## Task` (or `## Task: <directory>`, which earlier versions wrote), and
that has the `<!-- end of task -->` line, counts as having the block.
Otherwise the block goes above the memo, and none of it is replaced.

With Claude Code hooks, the block follows the session:

- `UserPromptSubmit`: the first prompt of each session goes there as written, with the session's working
  directory on the `Dir:` line below it, and Claude is asked to replace it with a one- or two-line summary.
  Later prompts of the same session leave it alone; a new session, including after `/clear`, replaces the
  whole block.
- `PostToolUse` on `Edit`, `Write` and `MultiEdit`: when Claude changes a file named `tasklist.md`, its
  checklist goes below the directory. That is the `- [ ]` and `- [x]` lines, without the indented ones and
  those in code blocks, so checking an item off in the file checks it off in the memo.

`task` changes only the text and keeps the directory and the checklist. Add this to
`~/.claude/settings.json`:

```json
{
  "hooks": {
    "UserPromptSubmit": [
      {
        "hooks": [
          {
            "type": "command",
            "command": "[ -z \"$HERDR_PANE_ID\" ] || \"$(herdr plugin list --json --plugin herdr-memo | jq -r '.result.plugins[0].plugin_root')/bin/herdr-memo\" task-hook || exit 1"
          }
        ]
      }
    ],
    "PostToolUse": [
      {
        "matcher": "Edit|Write|MultiEdit",
        "hooks": [
          {
            "type": "command",
            "command": "[ -z \"$HERDR_PANE_ID\" ] || \"$(herdr plugin list --json --plugin herdr-memo | jq -r '.result.plugins[0].plugin_root')/bin/herdr-memo\" task-hook || exit 1"
          }
        ]
      }
    ]
  }
}
```

Outside Herdr the hook does nothing. `|| exit 1` keeps a failing hook from holding back your prompt:
Claude Code drops the prompt when a hook exits with 2, which herdr-memo does for a command it does not know.

## Settings

herdr-memo's settings go in `config.toml` in the folder `herdr plugin config-dir herdr-memo` prints.

```toml
vim = true
close_tab_when_only_memo_left = true
```

| Setting | Default | What it does | Applies |
|---|---|---|---|
| `vim` | `false` | Edit with [vim keys](#vim-keys) | The next time the memo pane or popup opens |
| `close_tab_when_only_memo_left` | `false` | When your last pane in a tab closes, the memo pane closes the tab ([when only the memo is left](#when-only-the-memo-is-left)) | As soon as it is saved |

> [!WARNING]
> With `close_tab_when_only_memo_left = true`, closing your last pane in a tab deletes the tab's memo
> too, with no question and no notification, even while the memo pane is shown.

Key bindings ([key bindings](#key-bindings)) and how notifications appear (`[ui.toast]`) are set in
Herdr's `config.toml`.

## Command line

The binary is `bin/herdr-memo` in the plugin folder. Run it from a Herdr pane, where it acts on that
pane's tab, or pass `--tab <tab_id>`.

```sh
alias herdr-memo="$(herdr plugin list --json --plugin herdr-memo | jq -r '.result.plugins[0].plugin_root')/bin/herdr-memo"
herdr-memo append "waiting for review"
```

| Command | What it does |
|---|---|
| `toggle`, `show`, `hide`, `edit`, `popup` | Same as the actions |
| `append <text>` | Add a line at the end of the memo. Text after `--` is taken as written |
| `task <text>` | Replace the [task at the top of the memo](#what-the-tab-is-working-on). Text after `--` is taken as written |
| `task-hook` | Read a Claude Code hook event on stdin: put the first prompt of each session, or the checklist of an edited `tasklist.md`, in the task |
| `clear` | Empty the memo |
| `list` | List the memos of this Herdr session with their first line (the task, when there is one), and the backups of unsaved text |
| `path` | Print the memo's file path, to open it in another editor |
| `purge` | Delete every memo of every session, with the backups. Asks first; `--yes` skips the question |

![Adding a line from the command line with append](docs/images/append.gif)

## Where the data is

```
$XDG_STATE_HOME/herdr/plugins/herdr-memo/   (default ~/.local/state/herdr/plugins/herdr-memo/)
  memos/<session>/<workspace>_<tab>.md      the memo
  memos/<session>/.<workspace>_<tab>.unsaved-*.md   backup of text that could not be saved
  tabs/<session>/<workspace>_<tab>.json     the memo pane's id and width
```

- `<session>` is `default` or the name of a named Herdr session
- Files are created `0600` and folders `0700`. A crash while saving never leaves a broken file

A memo is deleted, with its backups of unsaved text (except on `clear`):

- When its tab, or the workspace holding it, closes. This includes closing the tab's last pane, or its
  shell exiting, while the memo pane is hidden
- When Herdr starts and the tab was not restored
- With `clear` or `purge`

Quitting and restarting Herdr keeps the memos of restored tabs.

## Limitations

- A popup always appears in the middle of the screen; Herdr 0.9.5 has no way to place it
- If Herdr loses its saved session and starts from scratch, the old first tab's memo can appear in the
  new first tab: Herdr has no tab identity that survives a restart
- Windows is not supported

## Uninstall

Herdr keeps a plugin's state folder after uninstalling, so delete the memos first if you want them gone.
`purge` keeps the record of a memo pane that may be open (its pane id and width), so hide the memo panes
before it to leave nothing behind.

```sh
bin/herdr-memo purge
herdr plugin uninstall herdr-memo
```

Then remove the key bindings from Herdr's `config.toml`.

## Development

```sh
go test ./...
```

`scripts/` holds checks that drive an isolated Herdr server; each script's header says how to run it.
A script does nothing unless the wrapper it is given keeps the server's socket inside the wrapper's
own folder.

## License

MIT
