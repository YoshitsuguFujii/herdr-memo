# Abuse checks on an isolated Herdr server: toggles fired faster than they finish, and the memo
# process killed. Afterwards the memo text must be intact, no memo pane or process left behind,
# and the neighbor back at its width.
# usage: check_abuse.py <herdr wrapper> <plugin state dir> <toggles>
import json, os, subprocess, sys, threading, time

herdr, state_dir, toggles = sys.argv[1], sys.argv[2], int(sys.argv[3])


def h(*args):
    r = subprocess.run([herdr, *args], capture_output=True, text=True)
    return json.loads(r.stdout)["result"] if r.stdout.startswith("{") else r.stdout


def memo_panes(ws):
    return [p["pane_id"] for p in h("pane", "list", "--workspace", ws)["panes"] if p.get("label") == "herdr-memo"]


def memo_processes():
    r = subprocess.run(["pgrep", "-f", "herdr-memo ui"], capture_output=True, text=True)
    return len(r.stdout.split())


def width(pane):
    return {p["pane_id"]: p["rect"]["width"] for p in h("pane", "layout", "--pane", pane)["layout"]["panes"]}[pane]


def memo_body(tab):
    return open(os.path.join(state_dir, "memos", "default", tab.replace(":", "_") + ".md")).read().split("---\n", 2)[-1]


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
results["after_rapid_toggles"] = {"memo_panes": len(panes), "memo_processes": memo_processes()}
if panes:  # an odd number of toggles leaves it open; close it to compare widths
    h("plugin", "action", "invoke", "herdr-memo.toggle")
    settle()
results["after_rapid_toggles"]["neighbor_width_restored"] = width(root) == base_width

# Kill the memo process while it is open.
h("plugin", "action", "invoke", "herdr-memo.toggle")
settle()
subprocess.run(["pkill", "-KILL", "-f", "herdr-memo ui dock"])
settle()
results["after_kill"] = {"memo_panes": len(memo_panes(ws)), "memo_processes": memo_processes(),
                         "neighbor_width_restored": width(root) == base_width}
h("plugin", "action", "invoke", "herdr-memo.toggle")
settle()
results["after_kill"]["reopens"] = len(memo_panes(ws)) == 1
h("plugin", "action", "invoke", "herdr-memo.toggle")
settle()
results["text_intact"] = memo_body(tab) == text
results["final"] = {"memo_panes": len(memo_panes(ws)), "memo_processes": memo_processes(),
                    "neighbor_width": [base_width, width(root)]}
h("workspace", "close", ws)
print(json.dumps(results, ensure_ascii=False, indent=1))
