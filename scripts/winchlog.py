# Stand-in for a coding agent next to the memo: counts every SIGWINCH it receives (one byte per
# delivery through the wakeup fd, so two quick signals are not merged) and logs the tty size after each.
import fcntl, os, select, signal, struct, sys, termios

log = open(sys.argv[1], "a", buffering=1)


def size():
    rows, cols, _, _ = struct.unpack("HHHH", fcntl.ioctl(0, termios.TIOCGWINSZ, b"\0" * 8))
    return f"{rows} {cols}"


r, w = os.pipe()
os.set_blocking(w, False)
os.set_blocking(r, False)
signal.signal(signal.SIGWINCH, lambda *_: None)
signal.set_wakeup_fd(w)
signal.signal(signal.SIGHUP, lambda *_: sys.exit(0))
log.write(f"start {size()}\n")
while True:
    ready, _, _ = select.select([r], [], [], 1.0)
    if ready:
        for _ in os.read(r, 64):
            log.write(f"WINCH {size()}\n")
