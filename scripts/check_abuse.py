# Abuse checks on an isolated Herdr server: toggles fired faster than they finish, and the memo
# process killed. Afterwards the memo text must be intact, no memo pane or process left behind,
# and the neighbor back at its width. Exits 1 when any of that fails.
# usage: check_abuse.py <herdr wrapper> <plugin state dir> <toggles>
#   Counts memo processes in the whole isolated server, so close other memo panes there first.
import json, os, signal, subprocess, sys, threading, time

import isolated

herdr, state_dir, toggles = sys.argv[1], sys.argv[2], int(sys.argv[3])
isolated.require(herdr)


def h(*args):
    r = subprocess.run([herdr, *args], capture_output=True, text=True)
    return json.loads(r.stdout)["result"] if r.stdout.startswith("{") else r.stdout


def memo_panes(ws):
    return [p["pane_id"] for p in h("pane", "list", "--workspace", ws)["panes"] if p.get("label") == "herdr-memo"]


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


def width(pane):
    return {p["pane_id"]: p["rect"]["width"] for p in h("pane", "layout", "--pane", pane)["layout"]["panes"]}[pane]


def memo_body(tab):
    return open(os.path.join(state_dir, "memos", "default", tab.replace(":", "_") + ".md")).read()


def settle():
    time.sleep(1.5)


ws_info = h("workspace", "create", "--focus", "--label", "abuse")
ws, tab, root = ws_info["workspace"]["workspace_id"], ws_info["tab"]["tab_id"], ws_info["root_pane"]["pane_id"]
text = "残す内容\n- [ ] 連打のあとも消えない\n"
h("plugin", "action", "invoke", "herdr-memo.toggle")
settle()
memo_pane = memo_panes(ws)[0]
for line in text.splitlines():
    subprocess.run([herdr, "pane", "send-text", memo_pane, line], capture_output=True)
    subprocess.run([herdr, "pane", "send-keys", memo_pane, "enter"], capture_output=True)
time.sleep(0.5)
h("plugin", "action", "invoke", "herdr-memo.toggle")
settle()
base_width = width(root)
results = {"typed_text_saved": memo_body(tab) == text}

# Toggles as fast as a held key: each starts before the previous one finishes.
threads = []
for i in range(toggles):
    th = threading.Thread(target=h, args=("plugin", "action", "invoke", "herdr-memo.toggle"))
    th.start()
    threads.append(th)
    time.sleep(0.01)
for th in threads:
    th.join()
settle()
panes = memo_panes(ws)
# The memo starts closed, so an odd number of toggles leaves it open.
results["after_rapid_toggles"] = {"memo_panes": len(panes), "memo_processes": len(memo_processes()),
                                  "open_as_the_count_says": len(panes) == toggles % 2}
if panes:  # close it to compare widths
    h("plugin", "action", "invoke", "herdr-memo.toggle")
    settle()
results["after_rapid_toggles"]["neighbor_width_restored"] = width(root) == base_width

# Kill the memo process while it is open.
h("plugin", "action", "invoke", "herdr-memo.toggle")
settle()
for proc in h("pane", "process-info", "--pane", memo_panes(ws)[0])["process_info"]["foreground_processes"]:
    os.kill(proc["pid"], signal.SIGKILL)
settle()
results["after_kill"] = {"memo_panes": len(memo_panes(ws)), "memo_processes": len(memo_processes()),
                         "neighbor_width_restored": width(root) == base_width}
h("plugin", "action", "invoke", "herdr-memo.toggle")
settle()
results["after_kill"]["reopens"] = len(memo_panes(ws)) == 1
h("plugin", "action", "invoke", "herdr-memo.toggle")
settle()
results["text_intact"] = memo_body(tab) == text
results["final"] = {"memo_panes": len(memo_panes(ws)), "memo_processes": len(memo_processes()),
                    "neighbor_width": [base_width, width(root)]}
h("workspace", "close", ws)
print(json.dumps(results, ensure_ascii=False, indent=1))

after_toggles, after_kill, final = results["after_rapid_toggles"], results["after_kill"], results["final"]
failed = [name for name, ok in {
    "typed text saved": results["typed_text_saved"],
    "open or closed as the toggle count says": after_toggles["open_as_the_count_says"],
    "one memo process per open memo pane": after_toggles["memo_processes"] == after_toggles["memo_panes"],
    "neighbor width after toggles": after_toggles["neighbor_width_restored"],
    "no memo pane or process after kill": after_kill["memo_panes"] + after_kill["memo_processes"] == 0,
    "neighbor width after kill": after_kill["neighbor_width_restored"],
    "reopens after kill": after_kill["reopens"],
    "text intact": results["text_intact"],
    "nothing left at the end": final["memo_panes"] + final["memo_processes"] == 0,
}.items() if not ok]
if failed:
    print("FAILED: " + ", ".join(failed), file=sys.stderr)
    sys.exit(1)
