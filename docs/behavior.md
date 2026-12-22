# How herdr-memo behaves

[日本語はこちら](behavior_jp.md)

Details the [README](../README.md) leaves out.

## Typing and pasting

- Pasted letters, line breaks and tabs go in as they are. Other control keys in a paste are dropped
- Control characters already in the memo are drawn as symbols such as `␛`

## Mouse

- The wheel scrolls three rows at a time. The cursor moves only as far as it takes to stay on the screen
- With vim keys, a click past the end of a line in normal mode puts the cursor on its last character. A
  click in visual mode goes back to normal mode; in insert mode the cursor moves and insert mode stays
- While a search is typed after `/`, clicks and the wheel do nothing, as the arrow keys do
- A path linked to its file is made of ASCII letters, digits and `._-+@%=,~/#`, so it ends before a space, a
  bracket, a quote or any text that is not ASCII, such as Japanese. It is not linked when it goes on from what
  is written right before it: a word in any language, as `/tmp` in `~/仕事/tmp`, a mark such as `.` in a
  relative path or `=` in `KEY=/etc/hosts`, a closing bracket, as in `$(pwd)/tmp`, or a URL. Nor is a path
  ending in `/` right before a word (not punctuation such as `、` or `」`), or what names only the root or the
  home directory, such as `// TODO` or `~/...`

## Vim keys

- The memo is in normal mode also when you come back to it from another app. `Esc` goes back to normal
  mode from insert mode or visual mode, and closes a search being typed
- Moves after an operator include `dw` `de` `db` `d$` `dG` `dt)`. `>>` and `<<` indent by two spaces
- In visual mode, moves widen the selection, and `d` `x` `y` `c` `>` `<` act on it; on a rectangle,
  `d` `x` `y` `>` `<`
- `.` repeats an insert with the text typed in it. After an arrow key or a click that moves the cursor in
  insert mode, it repeats only the text typed after that
- `.` after a change in visual mode takes as much text again: as many lines, and as many characters on
  one line
- With nothing typed, `Enter` after `/` finds the last text searched again, and `Backspace` closes the
  search. A search that finds nothing says so on the bottom row
- Text deleted or changed (`d`, `x`, `c`) does not go to the clipboard. A whole-line yank goes to the
  clipboard without a line break at the end, so pasting it in a shell
  does not run it. A yank of no text, such as `yy` on an empty line, leaves the clipboard as it was
- `Ctrl-A` and `Ctrl-X` change the number under the cursor, or the first one after it on its line, and
  only decimal numbers. They take a `-` right before the digits as a minus even after other digits, as vim
  does: on the `09` of `2026-01-09`, `Ctrl-A` makes `2026-01-08`. A number that starts with `0` keeps its
  width, so `007` becomes `008`, and the cursor goes to the number's last digit
- `>` and `<` in visual mode keep the selection, as vim's `vnoremap > >gv` does. The ends stay on their
  lines, and move onto the last character of a line that `<` has made shorter
- A rectangle takes the same screen columns of each line, and a wide character (such as Japanese) that its
  edge cuts through is taken whole. `>` and `<` on it indent its lines. Its `y` copies its lines joined with
  line breaks. Its screen columns run from the leftmost to the rightmost cell of the characters at its two
  corners. `.` after a change on a rectangle takes a rectangle as many lines tall and as many columns wide
  from the cursor. `u` that takes back a change on a rectangle puts the cursor at its top left
- `gv` takes up the last selection after every way out of visual mode, coming back into the memo
  included. An end left outside text that has changed since moves onto the last line, or onto the last
  character of its line
- `/` goes round past either end of the memo. The text searched for is lit wherever it is in the memo, as
  you type it after `/` and after `Enter`, `n`, `N` or `*`, and stays lit until the text changes, a change
  from outside included. Coming back into the memo puts them out as well, and `n` or `N` lights them
  again. A match the selection covers is drawn reversed, not lit
- The quit commands are `:q` `:quit` `:wq` `:x` `:qa` `:qall` `:wqa` `:wqall` `:xa` `:xall`, each also with
  `!`. `:w!` does nothing either
- In a memo pane you moved to another tab, `:q!` only gives the keyboard back
- If Herdr's prefix is `Ctrl-A`, `Ctrl-A` in the memo pane goes to Herdr. Press it twice to send it to the
  memo. In a popup, `Ctrl-A` waits for the next key, and when the two are not a key binding, `Ctrl-A` goes
  to the memo, where in normal mode it changes a number (`u` takes it back)
- A key typed with Alt, or with Option where the terminal sends Option as Meta, reads as `Esc` followed
  by that key: the terminal sends the two the same way
- Not supported: `Ctrl-A` and `Ctrl-X` in visual mode, and on hexadecimal, octal or binary numbers; on a
  rectangle, `c`, and `I` `A` on each of its lines; putting a yanked rectangle back as a rectangle (`p`
  puts its lines as text)
- Unlike vim, `>` and `<` on a rectangle indent its whole lines rather than shift the text from its left
  edge, and `$` does not stretch a rectangle to the end of each line

## Keys in a popup

Herdr gives a popup every key, so the popup reads Herdr's `config.toml` to recognize the herdr-memo keys
that close it.

- A key bound to `herdr-memo.show` does nothing there
- A prefix key followed by a key bound to no herdr-memo action goes to the memo as typed

## Changes from outside

When the memo changes from outside while it is open, for example with `append` or `pin`, the screen shows
the new text, with the lines that changed on a green background for a few seconds. If you were typing at
that moment, both are kept:

- Lines appended at the end go after your text
- A change to the pinned area alone, while you typed below it, takes the new area and keeps your text
- Any other change is added below a `## Changed outside herdr-memo` heading
- The bottom row says so until your next key

If the memo was cleared from outside while you typed, your text is kept, and the bottom row says so.

## When a save fails

- The bottom row says so, and the memo keeps trying every second
- While the memo cannot be saved, a popup stays open on `Esc`, and a memo pane beside your panes on
  `:q!`. Closing it again keeps your text in a backup beside the memo, and the memo pane stays open if no
  backup can be written
- A memo pane closed by Herdr in that state leaves the same backup
- `list` shows where each backup is

## Width

- The memo pane starts 36 columns wide. Resize it with Herdr's resize keys and the tab keeps that width
  for the next time
- It opens to the right of the rightmost pane on the rows you are on. If that would leave the neighbor
  fewer than 40 columns, the memo opens as a popup instead
- A popup is 60% of the screen wide and 70% high, but never narrower than the memo pane
- A width that would leave the neighbor fewer than 40 columns is not kept, and neither is a width
  the pane gets because its neighbor closed
- On a narrow screen, a popup's text area is as wide as the memo pane's, so lines wrap where they do
  in the pane
- Showing or hiding the pane resizes the neighbor once, as resizing a terminal window would

## The last pane of a tab

When your other panes have closed and the memo pane is the last pane of its tab, hiding it does
nothing: Herdr would close the tab with it, and the memo with the tab. The reason goes to the plugin's
log (`herdr plugin log`).

- When you try to hide the memo pane, Herdr notifies "Only the memo is left in this tab" without a
  sound. While the tab you are looking at has only the memo pane left, it notifies the same when a shell
  in that tab exits, or when a pane of the workspace you are in closes. The pane that closed may be in
  another tab of the workspace; a shell exiting in another tab gives no notification. The notification
  says to split a pane to keep working in the tab, or to close the tab, which deletes the memo too
- Whether and where the notification appears follows Herdr's `[ui.toast] delivery` setting, which is
  off by default. Herdr's in-app toast shows in the corner set by `[ui.toast.herdr] position`. When
  Herdr answers that it did not show it, the reason Herdr gives goes to the plugin's log. A notification
  Herdr hands to an attached client counts as shown even when the client drops it because `delivery` is
  off, so it leaves nothing in the log
- While the memo pane is the last pane of its tab, its bottom row shows "Closing this tab deletes the
  memo. Split a pane to keep working.", whatever the delivery setting. A search being typed or another
  message, such as a failed save, takes the row instead. The line clears once another pane opens in
  the tab
- The right end of the top row has a `[x] Close tab` button. It gives way while the text or the cursor
  reaches there. The first click turns it into `Click again to close`; the second closes the tab, and the
  memo with it. The second click of a double click does not count. A key, a click on the text, or a few
  seconds without the second click turn it back. The tab does not close while another pane is in it.
  With vim keys on, `:q!` closes the tab the same way, and `:q` only says that `:q!` closes it. If Herdr
  refuses, for example because closing the tab would close a worktree group, the bottom row says why.
  When the tab is the last tab of its workspace, Herdr closes the workspace with it

When that last pane is the plain shell a memo pane leaves after a restart, it
stays open and becomes one of your panes. Show, toggle and edit open a new memo pane beside it, hide does
nothing, and the restore after the restart opens the memo pane beside it. The popup key opens the
popup, as in any other tab.

With `close_tab_when_only_memo_left = true`, the memo pane closes its tab, and the memo with it, right after
your last pane in the tab closes or its shell exits. The notifications above for a pane closing or
a shell exiting do not come. A tab that had only the memo pane before, such as one left so while the
setting was off or one whose close Herdr refused, stays open, with the hint on the bottom row. So does a
tab whose last pane you moved to another tab, or one the memo pane could not read Herdr's panes for at the
moment. Hiding the memo pane does nothing and notifies.

## When memos are kept

If Herdr cannot tell herdr-memo which tabs exist when a pane closes or Herdr starts, nothing is deleted then.

## Restart

A memo pane open when Herdr quits is open again after Herdr restores the tab.

If it cannot be opened again then, the plain shell Herdr restores in its place stays until the next show,
toggle, edit or hide, which closes it. While a program you started in that shell runs in the foreground,
the shell stays instead, as one of your panes, and the memo pane opens beside it. A program stopped with
Ctrl-Z, or run in the background with `&`, does not keep the shell.
