# Attach a Herdr TUI client through a pty of a fixed size. Bytes written to the FIFO argv[3] are typed into the client.
# usage: client.py <rows> <cols> <fifo> <herdr argv...>
import os, pty, sys, fcntl, termios, struct, select, signal
rows, cols, fifo = int(sys.argv[1]), int(sys.argv[2]), sys.argv[3]
if not os.path.exists(fifo): os.mkfifo(fifo)
pid, fd = pty.fork()
if pid == 0:
    os.environ["TERM"] = "xterm-256color"
    os.execv(sys.argv[4], sys.argv[4:])
fcntl.ioctl(fd, termios.TIOCSWINSZ, struct.pack("HHHH", rows, cols, 0, 0))
os.kill(pid, signal.SIGWINCH)
ff = os.open(fifo, os.O_RDONLY | os.O_NONBLOCK)
keep = os.open(fifo, os.O_WRONLY)  # keeps the FIFO open between writers
def stop(*_):
    try: os.kill(pid, signal.SIGTERM)
    except ProcessLookupError: pass
    sys.exit(0)
signal.signal(signal.SIGTERM, stop)
while True:
    r, _, _ = select.select([fd, ff], [], [], 1.0)
    if fd in r:
        try:
            if not os.read(fd, 65536): break
        except OSError:
            break
    if ff in r:
        data = os.read(ff, 4096)
        if data: os.write(fd, data)
