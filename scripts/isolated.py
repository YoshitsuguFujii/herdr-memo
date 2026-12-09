# The checks close workspaces, kill memo processes and restart servers. They must never reach the
# user's own Herdr, so each one first makes sure the wrapper it was given drives an isolated server.
import os, subprocess, sys


def require(herdr, *session_args):
    """Exits, having done nothing, unless the server's socket lies inside the wrapper's own folder and
    outside the user's Herdr config folder."""
    status = subprocess.run([herdr, *session_args, "status", "server"], capture_output=True, text=True).stdout
    sockets = [line.split(": ", 1)[1] for line in status.splitlines() if line.startswith("socket:")]
    if not sockets:
        sys.exit(f"refusing to run: `{herdr} status server` names no socket")
    socket = os.path.realpath(sockets[0])
    wrapper_dir = os.path.realpath(os.path.dirname(os.path.abspath(herdr)))
    user_config = os.path.realpath(os.path.join(os.environ.get("XDG_CONFIG_HOME") or os.path.expanduser("~/.config"), "herdr"))
    if not inside(socket, wrapper_dir) or inside(socket, user_config):
        sys.exit(f"refusing to run: socket {socket} is not an isolated server's (it must be inside {wrapper_dir}, outside {user_config})")


def inside(path, folder):
    return os.path.commonpath([path, folder]) == folder
