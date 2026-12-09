# In a tab too narrow for the memo pane, the toggle key opens a popup; typing goes into the memo and the
# same toggle key (typed through the client, so it reaches the popup) closes it. Also checks Esc.
# usage: check_popup.py <herdr wrapper> <plugin state dir> <client key fifo>
#   Herdr's config must bind prefix+m (prefix ctrl+b) to herdr-memo.toggle.
import json, os, socket, subprocess, sys, time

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


def popup_open():
    # No API reports an open popup. popup.close fails with popup_not_open when none is open,
    # so success means it was still open (and closes it).
    socket_path = subprocess.run([herdr, "status", "server"], capture_output=True, text=True).stdout
    path = [l.split(": ", 1)[1] for l in socket_path.splitlines() if l.startswith("socket:")][0]
    s = socket.socket(socket.AF_UNIX)
    s.connect(path)
    s.sendall(b'{"id":"probe","method":"popup.close","params":{}}\n')
    reply = json.loads(s.makefile().readline())
    return "result" in reply  # closing succeeded, so it was open


def memo_text(tab):
    path = os.path.join(state_dir, "memos", "default", tab.replace(":", "_") + ".md")
    try:
        return open(path, encoding="utf-8").read()
    except FileNotFoundError:
        return None


ws = h("workspace", "create", "--focus", "--label", "popup")
tab, left = ws["tab"]["tab_id"], ws["root_pane"]["pane_id"]
right = h("pane", "split", left, "--direction", "right", "--ratio", "0.5", "--focus")["pane"]["pane_id"]
time.sleep(0.5)
panes_before = sorted(p["pane_id"] for p in h("pane", "list", "--workspace", ws["workspace"]["workspace_id"])["panes"])

type_bytes(b"\x02", 0.2)
type_bytes(b"m", 1.0)  # prefix+m: opens the memo as a popup (no room for the pane)
for ch in "ポップアップで編集":
    type_bytes(ch.encode(), 0.01)
time.sleep(0.4)
typed = memo_text(tab)
type_bytes(b"\x02", 0.2)
type_bytes(b"m", 1.0)  # prefix+m again: reaches the popup, which closes itself
closed_by_toggle_key = not popup_open()

h("plugin", "action", "invoke", "herdr-memo.popup")
time.sleep(1.0)
type_bytes(b"\x1b", 1.0)
closed_by_esc = not popup_open()

panes_after = sorted(p["pane_id"] for p in h("pane", "list", "--workspace", ws["workspace"]["workspace_id"])["panes"])
result = {
    "typed_in_popup_saved": typed,
    "closed_by_toggle_key": closed_by_toggle_key,
    "closed_by_esc": closed_by_esc,
    "layout_unchanged": panes_before == panes_after,
    "focus_back_on": [p["pane_id"] for p in h("pane", "list", "--workspace", ws["workspace"]["workspace_id"])["panes"] if p["focused"]],
}
h("workspace", "close", ws["workspace"]["workspace_id"])
print(json.dumps(result, ensure_ascii=False, indent=1))
