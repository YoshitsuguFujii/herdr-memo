# Checks that the memo survives losing its pane or the whole Herdr server, in two phases around a
# server kill (kill -9) and restart that the caller performs:
#   check_crash.py <herdr wrapper> <plugin state dir> <client key fifo> <work file> before
#   check_crash.py <herdr wrapper> <plugin state dir> <client key fifo> <work file> after
import json, os, subprocess, sys, time

import isolated

herdr, state_dir, fifo, work, phase = sys.argv[1:6]
isolated.require(herdr)


def h(*args):
    r = subprocess.run([herdr, *args], capture_output=True, text=True)
    return json.loads(r.stdout)["result"] if r.stdout.startswith("{") else r.stdout


def type_bytes(data, pause=0.0):
    with open(fifo, "wb") as f:
        f.write(data)
    time.sleep(pause)


def memo_body(tab):
    return open(os.path.join(state_dir, "memos", "default", tab.replace(":", "_") + ".md")).read()


def state(tab):
    return json.load(open(os.path.join(state_dir, "tabs", "default", tab.replace(":", "_") + ".json")))


def widths(pane):
    return {p["pane_id"]: p["rect"]["width"] for p in h("pane", "layout", "--pane", pane)["layout"]["panes"]}


def isolated_server_pids():
    status = subprocess.run([herdr, "status", "server"], capture_output=True, text=True).stdout
    socket_path = [l.split(": ", 1)[1] for l in status.splitlines() if l.startswith("socket:")][0]
    return subprocess.run(["lsof", "-t", socket_path], capture_output=True, text=True).stdout.split()


def memo_processes():
    # Only below the isolated server: the user's own Herdr may be running herdr-memo too.
    children = {}
    for line in subprocess.run(["ps", "-A", "-o", "pid=,ppid=,command="], capture_output=True, text=True).stdout.splitlines():
        pid, ppid, cmd = line.split(None, 2)
        children.setdefault(ppid, []).append((pid, cmd))
    found, todo = [], isolated_server_pids()
    while todo:
        for pid, cmd in children.get(todo.pop(), []):
            todo.append(pid)
            if "herdr-memo ui" in cmd:
                found.append(int(pid))
    return found


if phase == "before":
    ws = h("workspace", "create", "--focus", "--label", "crash")
    tab, root = ws["tab"]["tab_id"], ws["root_pane"]["pane_id"]
    time.sleep(0.5)
    # Type, then close the pane at once: the last keys reach the file through the hangup save.
    h("plugin", "action", "invoke", "herdr-memo.edit")
    time.sleep(1.0)
    type_bytes("閉じる直前に打った行".encode())
    h("plugin", "pane", "close", state(tab)["pane_id"])
    time.sleep(0.5)
    saved_on_close = memo_body(tab)
    h("plugin", "action", "invoke", "herdr-memo.toggle")
    time.sleep(1.0)
    before = widths(root)
    # Herdr saves the session 5 s after the last change; a kill before that loses this workspace.
    time.sleep(6.0)
    json.dump({"tab": tab, "root": root, "widths": before, "text": saved_on_close}, open(work, "w"))
    print(json.dumps({"saved_on_close": saved_on_close, "widths_before_kill": before,
                      "memo_processes": len(memo_processes())}, ensure_ascii=False, indent=1))
else:
    w = json.load(open(work))
    time.sleep(2.0)
    st = state(w["tab"])
    after = widths(w["root"])
    memo_in_tab = [p for p in h("pane", "list")["panes"] if p["tab_id"] == w["tab"] and p.get("label") == "herdr-memo"]
    print(json.dumps({
        "text_intact": memo_body(w["tab"]) == w["text"],
        "memo_panes_in_tab": len(memo_in_tab),
        "memo_processes": len(memo_processes()),
        "widths_before_kill": w["widths"], "widths_after_restart": after,
        "neighbor_width_same": after.get(w["root"]) == w["widths"][w["root"]],
        "memo_width_same": after.get(st["pane_id"]) == max(v for k, v in w["widths"].items() if k != w["root"]),
    }, ensure_ascii=False, indent=1))
