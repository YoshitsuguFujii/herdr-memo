package ui

import (
	"os"
	"path/filepath"
	"testing"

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

func TestTypingDoesNotOverwriteALineAppendedFromOutside(t *testing.T) {
	store, k := savedMemo(t, "a\n")
	sv := newSaver(store, k, "a\n")
	if err := store.Append(k, "from the agent"); err != nil {
		t.Fatal(err)
	}
	sv.Save("a\ntyped")
	sv.Flush()
	if got := onDisk(t, store, k); got != "a\nfrom the agent\n" {
		t.Fatalf("memo = %q", got)
	}
	if _, theirs, ok := sv.Outside(); !ok || theirs != "a\nfrom the agent\n" {
		t.Fatalf("outside change not reported: %q %v", theirs, ok)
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
	sv.Retry()
	sv.Flush()
	if got := onDisk(t, store, k); got != "typed" {
		t.Fatalf("memo after retry = %q", got)
	}
	if err := sv.Failed(); err != nil {
		t.Fatalf("still reported as failed: %v", err)
	}
}

func TestUnsavedTextIsNotReplacedByTheFileOnDisk(t *testing.T) {
	store, k := savedMemo(t, "a\n")
	sv := newSaver(store, k, "a\n")
	if err := store.Save(k, "rewritten outside\n"); err != nil {
		t.Fatal(err)
	}
	sv.Save("a\ntyped")
	sv.Flush() // finds the outside change and holds the typed text back
	if body, changed := sv.Reload(); changed {
		t.Fatalf("reloaded %q over unsaved text", body)
	}
}

func TestWithNothingUnsavedAnOutsideChangeIsReloaded(t *testing.T) {
	store, k := savedMemo(t, "a\n")
	sv := newSaver(store, k, "a\n")
	if err := store.Append(k, "b"); err != nil {
		t.Fatal(err)
	}
	if body, changed := sv.Reload(); !changed || body != "a\nb\n" {
		t.Fatalf("reload = %q %v", body, changed)
	}
}
