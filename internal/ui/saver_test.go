package ui

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/gdamore/tcell/v2"

	"herdr-memo/internal/memo"
)

func savedMemo(t *testing.T, body string) (memo.Store, memo.Key) {
	t.Helper()
	store := memo.Store{Root: t.TempDir()}
	k, err := memo.KeyFor("default", "w1:t1")
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Save(k, body); err != nil {
		t.Fatal(err)
	}
	return store, k
}

func onDisk(t *testing.T, store memo.Store, k memo.Key) string {
	t.Helper()
	body, err := store.Load(k)
	if err != nil {
		t.Fatal(err)
	}
	return body
}

func TestAWriteThatMeetsAnOutsideChangeSavesBothInThatWrite(t *testing.T) {
	store, k := savedMemo(t, "a\n")
	s, _ := openScreen(t, store, k, 40, 10)
	press(s, tcell.KeyDown)
	typeInto(s, "typed")
	if err := store.Append(k, "from the agent"); err != nil {
		t.Fatal(err)
	}
	s.saver.Flush()
	if got := onDisk(t, store, k); got != "a\ntyped\nfrom the agent\n" {
		t.Fatalf("memo = %q", got)
	}
}

// The screen takes in a merged memo a moment after it was written; typing in that moment must not
// add the outside change a second time.
func TestTypingBeforeTheScreenShowsAMergedMemoAddsTheOutsideChangeOnce(t *testing.T) {
	store, k := savedMemo(t, "a\n")
	s, _ := openScreen(t, store, k, 40, 10)
	press(s, tcell.KeyDown)
	typeInto(s, "x")
	if err := store.Append(k, "from the agent"); err != nil {
		t.Fatal(err)
	}
	s.saver.Flush()
	typeInto(s, "y")
	settle(s)
	if got := onDisk(t, store, k); got != "a\nxy\nfrom the agent\n" {
		t.Fatalf("memo = %q", got)
	}
	if got := s.buf.String(); got != "a\nxy\nfrom the agent\n" {
		t.Fatalf("screen shows %q", got)
	}
	typeInto(s, "z")
	settle(s)
	if got := onDisk(t, store, k); got != "a\nxyz\nfrom the agent\n" {
		t.Fatalf("memo after typing on = %q", got)
	}
}

func TestWithNothingTypedAnOutsideChangeIsShown(t *testing.T) {
	store, k := savedMemo(t, "a\n")
	s, _ := openScreen(t, store, k, 40, 10)
	if err := store.Append(k, "b"); err != nil {
		t.Fatal(err)
	}
	settle(s)
	if got := s.buf.String(); got != "a\nb\n" {
		t.Fatalf("screen shows %q", got)
	}
	typeInto(s, "c")
	settle(s)
	if got := onDisk(t, store, k); got != "ca\nb\n" {
		t.Fatalf("memo = %q", got)
	}
}

func TestAFailedSaveKeepsTheTextAndWritesItOnRetry(t *testing.T) {
	root := filepath.Join(t.TempDir(), "state")
	if err := os.WriteFile(root, nil, 0o600); err != nil { // a file where the folder should be
		t.Fatal(err)
	}
	store := memo.Store{Root: root}
	k, _ := memo.KeyFor("default", "w1:t1")
	sv := newSaver(store, k, "")
	sv.Save("typed")
	sv.Flush()
	if sv.Failed() == nil {
		t.Fatal("the failed save was not reported")
	}
	if err := os.Remove(root); err != nil {
		t.Fatal(err)
	}
	sv.Flush()
	if got := onDisk(t, store, k); got != "typed" {
		t.Fatalf("memo after retry = %q", got)
	}
	if err := sv.Failed(); err != nil {
		t.Fatalf("still reported as failed: %v", err)
	}
}
