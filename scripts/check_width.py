# Checks that a width the user gives the memo pane is remembered for the tab and used at the next open.
# Resizes the memo the way Herdr's resize keys do (pane resize, 0.05 of the split per step).
# usage: check_width.py <herdr wrapper> <plugin state dir>
import json, os, subprocess, sys, time

import isolated

herdr, state_dir = sys.argv[1], sys.argv[2]
isolated.require(herdr)


def h(*args):
    r = subprocess.run([herdr, *args], capture_output=True, text=True)
    return json.loads(r.stdout)["result"] if r.stdout.startswith("{") else r.stdout


def widths(pane):
    return {p["pane_id"]: p["rect"]["width"] for p in h("pane", "layout", "--pane", pane)["layout"]["panes"]}


def state(tab):
    path = os.path.join(state_dir, "tabs", "default", tab.replace(":", "_") + ".json")
    return json.load(open(path))


ws = h("workspace", "create", "--focus", "--label", "width")
root, tab = ws["root_pane"]["pane_id"], ws["tab"]["tab_id"]
h("plugin", "action", "invoke", "herdr-memo.toggle")
time.sleep(1.0)
memo = state(tab)["pane_id"]
opened = widths(root)[memo]
for _ in range(2):
    h("pane", "resize", "--pane", memo, "--direction", "left", "--amount", "0.05")
    time.sleep(0.6)
resized = widths(root)[memo]
remembered = state(tab).get("cols")
h("plugin", "action", "invoke", "herdr-memo.toggle")
time.sleep(0.8)
h("plugin", "action", "invoke", "herdr-memo.toggle")
time.sleep(1.0)
reopened = widths(root)[state(tab)["pane_id"]]
h("workspace", "close", ws["workspace"]["workspace_id"])
print(json.dumps({"opened_rect": opened, "resized_rect": resized, "remembered_cols": remembered, "reopened_rect": reopened}))
