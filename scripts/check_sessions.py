# Two named Herdr sessions run at once and both have a tab with the same id. Checks that their memos
# and tab states stay apart, and that closing the tab in one session leaves the other's memo alone.
# usage: check_sessions.py <herdr wrapper that accepts --session> <plugin state dir> <session a> <session b>
import json, os, subprocess, sys, time

import isolated

herdr, state_dir, a, b = sys.argv[1:5]
isolated.require(herdr, "--session", a)
isolated.require(herdr, "--session", b)
binary = os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", "bin", "herdr-memo")


def h(session, *args):
    r = subprocess.run([herdr, "--session", session, *args], capture_output=True, text=True)
    return json.loads(r.stdout)["result"] if r.stdout.startswith("{") else r.stdout


def files(session, kind):
    d = os.path.join(state_dir, kind, session)
    return sorted(f for f in os.listdir(d) if not f.startswith(".")) if os.path.isdir(d) else []


tabs = {}
for s in (a, b):
    ws = h(s, "workspace", "create", "--focus", "--label", s)
    tabs[s] = (ws["workspace"]["workspace_id"], ws["tab"]["tab_id"], ws["root_pane"]["pane_id"])
    h(s, "pane", "run", tabs[s][2], f"{binary} append 'memo of {s}'")
time.sleep(1.0)
for s in (a, b):
    h(s, "plugin", "action", "invoke", "herdr-memo.toggle")
time.sleep(1.0)


def memo(s):
    path = os.path.join(state_dir, "memos", s, tabs[s][1].replace(":", "_") + ".md")
    return open(path).read() if os.path.exists(path) else None


before = {s: {"tab": tabs[s][1], "memo": memo(s), "memos": files(s, "memos"), "states": files(s, "tabs")} for s in (a, b)}
h(a, "workspace", "close", tabs[a][0])
time.sleep(1.0)
after = {s: memo(s) for s in (a, b)}
h(b, "workspace", "close", tabs[b][0])
print(json.dumps({"before": before, "after_closing_in_" + a: after}, indent=1))
