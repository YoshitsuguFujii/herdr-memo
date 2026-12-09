# Types into the memo through a TUI client attached to an isolated Herdr server and checks that every
# keystroke is saved, full-width text survives, and Esc hands the keyboard back to the user's pane.
# usage: check_edit.py <herdr wrapper> <plugin state dir> <client key fifo>
#   The fifo belongs to a client that types the bytes written to it: scripts/client.py.
import json, os, subprocess, sys, time

import isolated

herdr, state_dir, fifo = sys.argv[1:4]
isolated.require(herdr)


def h(*args):
    r = subprocess.run([herdr, *args], capture_output=True, text=True)
    return json.loads(r.stdout)["result"] if r.stdout.startswith("{") else r.stdout


def type_bytes(data, pause=0.05):
    with open(fifo, "wb") as f:
        f.write(data)
    time.sleep(pause)


def memo_text(tab):
    path = os.path.join(state_dir, "memos", "default", tab.replace(":", "_") + ".md")
    try:
        return open(path, encoding="utf-8").read()
    except FileNotFoundError:
        return None


ws = h("workspace", "create", "--focus", "--label", "edit")
root, tab = ws["root_pane"]["pane_id"], ws["tab"]["tab_id"]
time.sleep(0.5)
h("plugin", "action", "invoke", "herdr-memo.edit")
time.sleep(1.0)
memo_pane = json.load(open(os.path.join(state_dir, "tabs", "default", tab.replace(":", "_") + ".json")))["pane_id"]
focus_in_memo = h("pane", "get", memo_pane)["pane"]["focused"]

# Committed IME text arrives as UTF-8 text; type it a character at a time like fast typing.
for ch in "作業: 全角を続けて入力する":
    type_bytes(ch.encode(), 0.01)
type_bytes(b"\r")
for ch in "次: テストを書くx":
    type_bytes(ch.encode(), 0.01)
type_bytes(b"\x7f")  # backspace removes the x
time.sleep(0.5)
saved_before_esc = memo_text(tab)

type_bytes(b"\x1b", 0.8)
result = {
    "focus_moved_into_memo": focus_in_memo,
    "saved_before_esc": saved_before_esc,
    "focus_back_on_user_pane": h("pane", "get", root)["pane"]["focused"],
    "memo_still_open": memo_pane in [p["pane_id"] for p in h("pane", "list", "--workspace", ws["workspace"]["workspace_id"])["panes"]],
    "screen": h("pane", "read", memo_pane, "--source", "visible").splitlines()[:3],
}
h("workspace", "close", ws["workspace"]["workspace_id"])
print(json.dumps(result, ensure_ascii=False, indent=1))
