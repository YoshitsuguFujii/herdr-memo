# How herdr-memo behaves

[日本語はこちら](behavior_jp.md)

Details the [README](../README.md) leaves out: what happens in less common cases.

## Typing and pasting

- Pasted letters, line breaks and tabs go in as they are. Other control keys in a paste are dropped
- Control characters already in the memo are drawn as symbols such as `␛`

## Keys in a popup

Herdr gives a popup every key, so the popup reads your `config.toml` to recognize the herdr-memo keys
that close it.

- A key bound to `herdr-memo.show` does nothing there
- A prefix key followed by a key bound to no herdr-memo action goes to the memo as typed

## Changes from outside

When the memo changes from outside while it is open, for example with `append`, the screen shows the
new text. If you were typing at that moment, both are kept:

- Lines appended at the end go after your text
- Any other change is added below a `## Changed outside herdr-memo` heading
- The bottom row says so until your next key

If the memo was cleared from outside while you typed, your text is kept, and the bottom row says so.

## When a save fails

- The bottom row says so, and the memo keeps trying every second
- While the memo cannot be saved, a popup stays open on `Esc`. Closing it again keeps your text in a
  backup beside the memo
- A memo pane closed by Herdr in that state leaves the same backup
- `list` shows where each backup is

## Width

- A width that would leave the neighbor fewer than 40 columns is not kept, and neither is a width
  the pane gets because its neighbor closed
- On a narrow screen, a popup's text area is as wide as the memo pane's, so lines wrap where they do
  in the pane
- Showing or hiding the pane resizes the neighbor once, as resizing a terminal window would

## The last pane of a tab

When your other panes have closed and the memo pane is the last pane of its tab, hiding it does
nothing: Herdr would close the tab with it, and the memo with the tab. The reason goes to the plugin's
log (`herdr plugin log`). When that last pane is the plain shell a memo pane leaves after a restart, it
stays open and becomes one of your panes. Show, toggle and edit open a new memo pane beside it, hide does
nothing, and the restore after the restart opens the memo pane beside it. The popup key opens the
popup, as in any other tab.

## Restart

A memo pane open when Herdr quits is open again after Herdr restores the tab.
