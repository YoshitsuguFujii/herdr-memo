# Opens and closes the memo pane through the plugin action on an isolated Herdr server and reports,
# per toggle, the SIGWINCH count and widths seen by the neighbor pane, the memo pane's width, and
# whether the keyboard stayed in the neighbor.
# usage: check_dock.py <herdr wrapper> <out dir> <trials> [split]
#   The wrapper runs herdr against the isolated server; a TUI client must be attached so panes have a size.
#   With "split", the tab starts as two side-by-side panes and the memo opens beside the right one.
import json, os, subprocess, sys, time

import isolated

herdr, out, trials = sys.argv[1], sys.argv[2], int(sys.argv[3])
two_panes = len(sys.argv) > 4 and sys.argv[4] == "split"
isolated.require(herdr)
here = os.path.dirname(os.path.abspath(__file__))
os.makedirs(out, exist_ok=True)


def h(*args):
    r = subprocess.run([herdr, *args], capture_output=True, text=True)
    return json.loads(r.stdout)["result"] if r.stdout.startswith("{") else r.stdout


def lines(path):
    try:
        return open(path).read().splitlines()
    except FileNotFoundError:
        return []


def widths(pane):
    lay = h("pane", "layout", "--pane", pane)["layout"]
    return {p["pane_id"]: p["rect"]["width"] for p in lay["panes"]}


def toggle_and_measure(neighbor, log):
    before = len(lines(log))
    h("plugin", "action", "invoke", "herdr-memo.toggle")
    time.sleep(1.5)
    winch = [l for l in lines(log)[before:] if l.startswith("WINCH")]
    return winch, widths(neighbor)


results = []
for i in range(trials):
    ws = h("workspace", "create", "--focus", "--label", f"check{i}")
    neighbor = ws["root_pane"]["pane_id"]
    if two_panes:
        neighbor = h("pane", "split", neighbor, "--direction", "right", "--ratio", "0.5", "--focus")["pane"]["pane_id"]
    log = os.path.join(out, f"winch-{ws['workspace']['workspace_id']}-{i}.log")
    h("pane", "run", neighbor, f"python3 -I {here}/winchlog.py {log}")
    time.sleep(1.0)
    start = widths(neighbor)
    opened, at_open = toggle_and_measure(neighbor, log)
    focus_kept = h("pane", "get", neighbor)["pane"]["focused"]
    closed, at_close = toggle_and_measure(neighbor, log)
    memo = [p for p in at_open if p not in start]
    results.append({
        "neighbor_width": [start[neighbor], at_open[neighbor], at_close[neighbor]],
        "memo_rect": at_open[memo[0]] if memo else None,
        "winch_open": opened, "winch_close": closed, "focus_kept": focus_kept,
        "panes_after_close": sorted(at_close) == sorted(start),
    })
    h("workspace", "close", ws["workspace"]["workspace_id"])
    print(json.dumps(results[-1], ensure_ascii=False), flush=True)

print(json.dumps({
    "trials": trials,
    "one_winch_on_open": sum(len(r["winch_open"]) == 1 for r in results),
    "one_winch_on_close": sum(len(r["winch_close"]) == 1 for r in results),
    "width_restored": sum(r["neighbor_width"][0] == r["neighbor_width"][2] for r in results),
    "no_leftover_pane": sum(r["panes_after_close"] for r in results),
    "focus_kept_on_open": sum(r["focus_kept"] for r in results),
}))
