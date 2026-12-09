package ui

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"

	"herdr-memo/internal/memo"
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

const savingRootVar = "HERDR_MEMO_TEST_SAVING_ROOT"

// A SIGTERM that arrives while the memo is being saved waits for the save, then ends the process
// without a third one, even when the teardown hangs.
func TestASecondSIGTERMDuringTheSaveEndsTheProcessAfterTheSave(t *testing.T) {
	k, err := memo.KeyFor("default", "w1:t1")
	if err != nil {
		t.Fatal(err)
	}
	if root := os.Getenv(savingRootVar); root != "" {
		s := &Screen{Placement: Popup, Key: k, Store: memo.Store{Root: root}}
		if err := s.load(); err != nil {
			t.Fatal(err)
		}
		s.buf.Insert("typed ")
		s.saver.Save(s.buf.String())
		_ = s.show(&stuckTeardown{SimulationScreen: tcell.NewSimulationScreen("UTF-8")})
		return
	}
	store := memo.Store{Root: t.TempDir()}
	if err := store.Save(k, "memo"); err != nil {
		t.Fatal(err)
	}
	// Holding the store lock keeps the save waiting until the signals are sent.
	lock, err := os.OpenFile(filepath.Join(store.Root, "memos", "default", ".lock"), os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestASecondSIGTERMDuringTheSaveEndsTheProcessAfterTheSave$")
	cmd.Env = append(os.Environ(), savingRootVar+"="+store.Root)
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	lines := bufio.NewScanner(out)
	for lines.Scan() && lines.Text() != "drawn" {
	}
	// The first SIGTERM ends the screen; those after it arrive while the save waits for the lock.
	for range 25 {
		if err := cmd.Process.Signal(syscall.SIGTERM); err != nil {
			t.Fatal(err)
		}
		time.Sleep(20 * time.Millisecond)
	}
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_UN); err != nil {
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
		t.Fatal("the process waited for a third SIGTERM after the save")
	}
	if got := onDisk(t, store, k); got != "typed memo" {
		t.Fatalf("memo on disk = %q, want the typed text saved", got)
	}
}
