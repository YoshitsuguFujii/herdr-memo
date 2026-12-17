package ui

import (
	"bytes"

	"github.com/gdamore/tcell/v2"
	"github.com/gdamore/tcell/v2/terminfo"
)

var closeLink = []byte("\x1b]8;;\x1b\\")

// linkClosingTty closes a link tcell leaves open at the end of a write. tcell starts each frame as if no link
// were open, so it does not close one before the next frame's unlinked cells, and the terminal would link
// those too. tcell writes all the cells of a frame in one write, so the end of a write is the end of the frame's
// links. Frames tcell draws by itself, when the terminal says its size changed, come this way as well.
// Once tcell closes the link at the end of its frame, this goes.
type linkClosingTty struct {
	tcell.Tty
}

// A nil ti takes the one TERM names.
func newLinkClosingScreen(tty tcell.Tty, ti *terminfo.Terminfo) (tcell.Screen, error) {
	return tcell.NewTerminfoScreenFromTtyTerminfo(linkClosingTty{tty}, ti)
}

func (t linkClosingTty) Write(b []byte) (int, error) {
	n, err := t.Tty.Write(b)
	if err == nil && leavesLinkOpen(b) {
		_, err = t.Tty.Write(closeLink)
	}
	return n, err
}

// tcell opens a link with the URL after the second semicolon and closes it with none, so the last link
// sequence written is open unless it is the closing one.
func leavesLinkOpen(b []byte) bool {
	last := bytes.LastIndex(b, []byte("\x1b]8;"))
	return last >= 0 && !bytes.HasPrefix(b[last:], closeLink)
}
