# Checks what happens to memos when tabs close, when Herdr restarts, and when Herdr reuses tab ids.
# Two phases around a server restart that the caller performs:
#   check_lifecycle.py <herdr wrapper> <plugin state dir> <work file> before   (then stop and start the server)
#   check_lifecycle.py <herdr wrapper> <plugin state dir> <work file> after
import json, os, subprocess, sys, time

import isolated

herdr, state_dir, work, phase = sys.argv[1:5]
isolated.require(herdr)


def h(*args):
    r = subprocess.run([herdr, *args], capture_output=True, text=True)
    return json.loads(r.stdout)["result"] if r.stdout.startswith("{") else r.stdout


def memo_path(tab):
    return os.path.join(state_dir, "memos", "default", tab.replace(":", "_") + ".md")


def state(tab):
    try:
        return json.load(open(os.path.join(state_dir, "tabs", "default", tab.replace(":", "_") + ".json")))
    except FileNotFoundError:
        return None


def isolated_socket():
    status = subprocess.run([herdr, "status", "server"], capture_output=True, text=True).stdout
    return [l.split(": ", 1)[1] for l in status.splitlines() if l.startswith("socket:")][0]


def append(tab, text):
    env = {k: v for k, v in os.environ.items() if not k.startswith("HERDR_")}
    env.update(HERDR_SOCKET_PATH=isolated_socket(), HERDR_PLUGIN_STATE_DIR=state_dir)
    subprocess.run([os.path.join(os.path.dirname(__file__), "..", "bin", "herdr-memo"), "append", "--tab", tab, text],
                   env=env, check=True)


def toggle_in(tab_pane):
    # Actions act on the focused tab, as the key binding does.
    h("pane", "focus", tab_pane)
    h("plugin", "action", "invoke", "herdr-memo.toggle")
    time.sleep(1.0)


def tabs():
    return {t["tab_id"] for t in h("tab", "list")["tabs"]}


if phase == "before":
    a = h("workspace", "create", "--focus", "--label", "keep")
    shown, shown_pane = a["tab"]["tab_id"], a["root_pane"]["pane_id"]
    hidden = h("tab", "create", "--workspace", a["workspace"]["workspace_id"], "--label", "hidden")["tab"]["tab_id"]
    closing = h("tab", "create", "--workspace", a["workspace"]["workspace_id"], "--label", "closing")["tab"]["tab_id"]
    b = h("workspace", "create", "--label", "closing-ws")
    for tab, text in [(shown, "shown memo"), (hidden, "hidden memo"), (closing, "closing tab memo"), (b["tab"]["tab_id"], "closing ws memo")]:
        append(tab, text)
    toggle_in(shown_pane)
    h("pane", "focus", shown_pane)
    h("tab", "close", closing)
    h("workspace", "close", b["workspace"]["workspace_id"])
    # A workspace closed while the plugin is disabled: its close hook never runs.
    missed = h("workspace", "create", "--label", "missed")
    append(missed["tab"]["tab_id"], "memo whose close event was missed")
    h("plugin", "disable", "herdr-memo")
    h("workspace", "close", missed["workspace"]["workspace_id"])
    h("plugin", "enable", "herdr-memo")
    time.sleep(1.0)
    json.dump({"shown": shown, "hidden": hidden, "closing": closing, "closing_ws": b["tab"]["tab_id"],
               "missed": missed["tab"]["tab_id"], "missed_ws": missed["workspace"]["workspace_id"]}, open(work, "w"))
    print(json.dumps({
        "closed_tab_memo_deleted": not os.path.exists(memo_path(closing)),
        "closed_workspace_memo_deleted": not os.path.exists(memo_path(b["tab"]["tab_id"])),
        "missed_close_memo_still_there": os.path.exists(memo_path(missed["tab"]["tab_id"])),
        "shown_state_before_restart": state(shown),
    }, indent=1))
else:
    w = json.load(open(work))
    time.sleep(1.5)  # the startup hook runs right after the restore
    st = state(w["shown"])
    pane = h("pane", "get", st["pane_id"])["pane"] if st and st.get("pane_id") else None
    fg = h("pane", "process-info", "--pane", st["pane_id"])["process_info"]["foreground_processes"] if pane else []
    memo_panes = [p for p in h("pane", "list")["panes"] if p.get("label") == "herdr-memo"]
    # The missed workspace's id is free again; the next new workspace may get it.
    new = h("workspace", "create", "--label", "reuse")
    reused = new["tab"]["tab_id"]
    # A memo from before the restart, planted under the id the next tab will get.
    nxt = h("tab", "create", "--workspace", new["workspace"]["workspace_id"], "--label", "probe")["tab"]["tab_id"]
    h("tab", "close", nxt)
    planted = nxt.split(":")[0] + ":t" + str(int(nxt.split(":t")[1]) + 1)
    append(planted, "stale memo under a future tab id")
    old = time.time() - 3600  # as if written before the restart
    os.utime(memo_path(planted), (old, old))
    created = h("tab", "create", "--workspace", new["workspace"]["workspace_id"], "--label", "fresh")["tab"]["tab_id"]
    time.sleep(1.0)
    print(json.dumps({
        "restored_tabs_present": {t: t in tabs() for t in (w["shown"], w["hidden"])},
        "memos_kept": {t: open(memo_path(t)).read().endswith(text) for t, text in ((w["shown"], "shown memo\n"), (w["hidden"], "hidden memo\n"))},
        "shown_memo_pane_reopened_running": [f["argv"][1:] for f in fg],
        "memo_panes_in_session": [(p["pane_id"], p["tab_id"]) for p in memo_panes],
        "hidden_tab_state": state(w["hidden"]),
        "missed_memo_deleted_at_startup": not os.path.exists(memo_path(w["missed"])),
        "new_workspace_tab": reused, "same_id_as_missed": reused == w["missed"],
        "reused_tab_has_no_memo": not os.path.exists(memo_path(reused)),
        "planted": planted, "created": created,
        "stale_memo_under_new_tab_deleted": created != planted or not os.path.exists(memo_path(planted)),
    }, indent=1, ensure_ascii=False))
    h("workspace", "close", new["workspace"]["workspace_id"])
