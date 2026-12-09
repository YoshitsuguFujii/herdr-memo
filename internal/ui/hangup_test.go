package ui

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"syscall"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
)

// stuckTeardown is a terminal whose teardown never returns, as when the terminal is gone. It tells the
// parent test on stdout when the screen is drawn and when the teardown starts.
type stuckTeardown struct {
	tcell.SimulationScreen
	drawn bool
}

func (s *stuckTeardown) Show() {
	if !s.drawn {
		s.drawn = true
		fmt.Println("drawn")
	}
	s.SimulationScreen.Show()
}

func (s *stuckTeardown) Fini() {
	fmt.Println("teardown")
	select {}
}

const stuckTeardownVar = "HERDR_MEMO_TEST_STUCK_TEARDOWN"

// After a SIGTERM or a hangup ends the screen, the memo is saved and the terminal torn down. When the
// teardown hangs, another SIGTERM ends the process instead of leaving it until a SIGKILL.
func TestASecondSIGTERMEndsTheProcessWhenTheTeardownHangs(t *testing.T) {
	if os.Getenv(stuckTeardownVar) != "" {
		store, k := savedMemo(t, "memo")
		s := &Screen{Placement: Popup, Key: k, Store: store}
		if err := s.load(); err != nil {
			t.Fatal(err)
		}
		_ = s.show(&stuckTeardown{SimulationScreen: tcell.NewSimulationScreen("UTF-8")})
		return
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestASecondSIGTERMEndsTheProcessWhenTheTeardownHangs$")
	cmd.Env = append(os.Environ(), stuckTeardownVar+"=1")
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	lines := bufio.NewScanner(out)
	waitFor := func(want string) {
		t.Helper()
		for lines.Scan() {
			if lines.Text() == want {
				return
			}
		}
		_ = cmd.Process.Kill()
		t.Fatalf("the screen never printed %q", want)
	}
	waitFor("drawn")
	if err := cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	waitFor("teardown")
	if err := cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	exited := make(chan struct{})
	go func() {
		_ = cmd.Wait()
		close(exited)
	}()
	select {
	case <-exited:
	case <-time.After(5 * time.Second):
		_ = cmd.Process.Kill()
		t.Fatal("the process outlived a second SIGTERM")
	}
}
