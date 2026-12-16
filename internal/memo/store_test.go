package memo

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

func newStore(t *testing.T) Store {
	t.Helper()
	return Store{Root: t.TempDir()}
}

func mustKey(t *testing.T, instance, tab string) Key {
	t.Helper()
	k, err := KeyFor(instance, tab)
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func TestSavedMemoIsPlainMarkdownReadableOnlyByOwner(t *testing.T) {
	s := newStore(t)
	k := mustKey(t, "default", "w1:t1")
	if err := s.Save(k, "## Next\n- [ ] 日本語のメモ\n"); err != nil {
		t.Fatal(err)
	}

	body, err := s.Load(k)
	if err != nil || body != "## Next\n- [ ] 日本語のメモ\n" {
		t.Fatalf("Load = %q, %v", body, err)
	}
	raw, _ := os.ReadFile(s.MemoPath(k))
	if string(raw) != "## Next\n- [ ] 日本語のメモ\n" {
		t.Fatalf("file holds more than the memo:\n%s", raw)
	}
	assertMode(t, s.MemoPath(k), 0o600)
	assertMode(t, filepath.Dir(s.MemoPath(k)), 0o700)
	assertMode(t, filepath.Join(s.Root, "memos"), 0o700)
}

func TestAppendAddsTextAsTheLastLine(t *testing.T) {
	cases := []struct{ before, text, want string }{
		{"", "first", "first\n"},
		{"line\n", "next", "line\nnext\n"},
		{"no newline", "next", "no newline\nnext\n"},
		{"a\n", "全角の行\n", "a\n全角の行\n"},
	}
	for _, c := range cases {
		s := newStore(t)
		k := mustKey(t, "default", "w1:t1")
		if c.before != "" {
			if err := s.Save(k, c.before); err != nil {
				t.Fatal(err)
			}
		}
		if err := s.Append(k, c.text); err != nil {
			t.Fatal(err)
		}
		if got, _ := s.Load(k); got != c.want {
			t.Errorf("before %q append %q: got %q, want %q", c.before, c.text, got, c.want)
		}
	}
}

// A memo cleared from outside is an empty file; one deleted with its tab is no file. Update tells them apart.
func TestUpdateTellsAClearedMemoFromADeletedOne(t *testing.T) {
	s := newStore(t)
	k := mustKey(t, "default", "w1:t1")
	seen := func() (string, bool) {
		t.Helper()
		var cur string
		var exists bool
		if err := s.Update(k, func(c string, e bool) (string, error) {
			cur, exists = c, e
			return c, nil
		}); err != nil {
			t.Fatal(err)
		}
		return cur, exists
	}
	if err := s.Save(k, "a\n"); err != nil {
		t.Fatal(err)
	}
	if err := s.Save(k, ""); err != nil {
		t.Fatal(err)
	}
	if cur, exists := seen(); cur != "" || !exists {
		t.Errorf("cleared memo seen as %q, exists %v", cur, exists)
	}
	if err := s.Delete(k); err != nil {
		t.Fatal(err)
	}
	if cur, exists := seen(); cur != "" || exists {
		t.Errorf("deleted memo seen as %q, exists %v", cur, exists)
	}
	if _, err := os.Stat(s.MemoPath(k)); !os.IsNotExist(err) {
		t.Errorf("looking at a deleted memo created it again: %v", err)
	}
}

func TestAnUpdateThatGivesUpLeavesTheMemoAsItWas(t *testing.T) {
	s := newStore(t)
	k := mustKey(t, "default", "w1:t1")
	if err := s.Save(k, "kept\n"); err != nil {
		t.Fatal(err)
	}
	stop := errors.New("stop")
	if err := s.Update(k, func(string, bool) (string, error) { return "replaced", stop }); !errors.Is(err, stop) {
		t.Fatalf("Update = %v", err)
	}
	if got, _ := s.Load(k); got != "kept\n" {
		t.Fatalf("memo = %q", got)
	}
}

func TestMissingMemoLoadsAsEmpty(t *testing.T) {
	s := newStore(t)
	body, err := s.Load(mustKey(t, "default", "w1:t1"))
	if err != nil || body != "" {
		t.Fatalf("Load = %q, %v", body, err)
	}
}

func TestAHandWrittenMemoKeepsAllItsTextThroughALoadAndSave(t *testing.T) {
	s := newStore(t)
	k := mustKey(t, "default", "w1:t1")
	for _, text := range []string{"just text\n", "---\nunclosed rule\n", "---\ntitle: notes\n---\nbody\n"} {
		if err := writeAtomic(s.MemoPath(k), []byte(text)); err != nil {
			t.Fatal(err)
		}
		got, _ := s.Load(k)
		if got != text {
			t.Errorf("Load = %q, want %q", got, text)
		}
		if err := s.Save(k, got); err != nil {
			t.Fatal(err)
		}
		if raw, _ := os.ReadFile(s.MemoPath(k)); string(raw) != text {
			t.Errorf("saved file = %q, want %q", raw, text)
		}
	}
}

func TestDeleteRemovesOnlyThatTab(t *testing.T) {
	s := newStore(t)
	closed := mustKey(t, "default", "w1:t1")
	kept := mustKey(t, "default", "w1:t2")
	for _, k := range []Key{closed, kept} {
		if err := s.Save(k, "memo"); err != nil {
			t.Fatal(err)
		}
		if err := s.UpdateState(k, func(st *TabState) { *st = TabState{PaneID: "w1:p2", Cols: 40} }); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.Delete(closed); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.Load(closed); got != "" {
		t.Errorf("closed tab memo = %q", got)
	}
	if s.HasState(closed) {
		t.Errorf("closed tab state = %+v", s.LoadState(closed))
	}
	if got, _ := s.Load(kept); got != "memo" {
		t.Errorf("other tab memo = %q", got)
	}
	if st := s.LoadState(kept); st.PaneID != "w1:p2" || st.Cols != 40 {
		t.Errorf("other tab state = %+v", st)
	}
}

func TestInstancesWithTheSameTabIDKeepSeparateMemos(t *testing.T) {
	s := newStore(t)
	work := mustKey(t, "work", "w1:t1")
	other := mustKey(t, "default", "w1:t1")
	if err := s.Save(work, "work memo"); err != nil {
		t.Fatal(err)
	}
	if err := s.Save(other, "default memo"); err != nil {
		t.Fatal(err)
	}
	if err := s.Delete(other); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.Load(work); got != "work memo" {
		t.Fatalf("work memo = %q", got)
	}
	if all, _ := s.AllKeys(); len(all) != 1 || all[0] != work {
		t.Fatalf("tabs left = %v", all)
	}
}

func TestKeysListTabsWithAMemoOrAStateAndIgnoreScratchFiles(t *testing.T) {
	s := newStore(t)
	if err := s.Save(mustKey(t, "default", "w1:t1"), "memo"); err != nil {
		t.Fatal(err)
	}
	if err := s.UpdateState(mustKey(t, "default", "w2:t3"), func(st *TabState) { st.Cols = 40 }); err != nil {
		t.Fatal(err)
	}
	leftover := filepath.Join(s.Root, "memos", "default", ".w9_t9.md.tmp-123")
	if err := os.WriteFile(leftover, []byte("half"), 0o600); err != nil {
		t.Fatal(err)
	}
	keys, err := s.Keys("default")
	if err != nil {
		t.Fatal(err)
	}
	if got := tabIDs(keys); got != "w1:t1 w2:t3" {
		t.Fatalf("keys = %q", got)
	}
}

func TestStaleTemporaryFilesAreRemovedButFreshOnesStay(t *testing.T) {
	now := time.Now()
	s := Store{Root: t.TempDir(), Now: func() time.Time { return now }}
	dir := filepath.Join(s.Root, "memos", "default")
	if err := ensureDir(dir); err != nil {
		t.Fatal(err)
	}
	old := filepath.Join(dir, ".w1_t1.md.tmp-1")
	fresh := filepath.Join(dir, ".w1_t1.md.tmp-2")
	for _, p := range []string{old, fresh} {
		if err := os.WriteFile(p, nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Chtimes(old, now.Add(-2*time.Minute), now.Add(-2*time.Minute)); err != nil {
		t.Fatal(err)
	}
	s.RemoveStaleTemps("default", time.Minute)
	if _, err := os.Stat(old); !os.IsNotExist(err) {
		t.Errorf("stale temp file still exists")
	}
	if _, err := os.Stat(fresh); err != nil {
		t.Errorf("fresh temp file was removed: %v", err)
	}
}

func TestTabIDsThatCouldEscapeTheMemoFolderAreRejected(t *testing.T) {
	for _, tab := range []string{"", "w1", "../w1:t1", "w1/t1:x", "w1:t1/../../x", ":t1", "w1:"} {
		if _, err := KeyFor("default", tab); err == nil {
			t.Errorf("KeyFor(%q) accepted", tab)
		}
	}
	if _, err := KeyFor("..", "w1:t1"); err == nil {
		t.Errorf("instance \"..\" accepted")
	}
}

// Names starting with a dot are skipped as scratch files, so a memo under one would never be listed or forgotten.
func TestIDsStartingWithADotAreRejected(t *testing.T) {
	for _, tab := range []string{".w1:t1", "w1:.t1"} {
		if _, err := KeyFor("default", tab); err == nil || !strings.Contains(err.Error(), "tab id") {
			t.Errorf("KeyFor(%q) = %v", tab, err)
		}
	}
	if _, err := KeyFor(".work", "w1:t1"); err == nil || !strings.Contains(err.Error(), "session") {
		t.Errorf("session \".work\" = %v", err)
	}
}

// A session name is a folder name. One with glob characters must not reach another session's files.
func TestASessionNameThatCouldReachAnotherSessionIsRejected(t *testing.T) {
	s := newStore(t)
	other := filepath.Join(s.Root, "memos", "default", ".w1_t1.md.tmp-1")
	if err := ensureDir(filepath.Dir(other)); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(other, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-time.Hour)
	if err := os.Chtimes(other, old, old); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"*", "def?ult", "[d]efault"} {
		if _, err := KeyFor(name, "w1:t1"); err == nil {
			t.Errorf("KeyFor accepted session %q", name)
		}
		if _, err := s.Keys(name); err == nil {
			t.Errorf("Keys accepted session %q", name)
		}
		if err := s.OneAtATime(name, func() error { return nil }); err == nil {
			t.Errorf("OneAtATime accepted session %q", name)
		}
		s.RemoveStaleTemps(name, time.Minute)
	}
	if _, err := os.Stat(other); err != nil {
		t.Fatalf("another session's file was removed: %v", err)
	}
}

// Keys come back from file names, where ':' is written as '_'. An id that would read back as another
// tab's id is refused, or startup would take a live tab's memo for a closed tab's.
func TestATabIDIsAcceptedOnlyWhenItComesBackFromTheFileNameUnchanged(t *testing.T) {
	for _, tab := range []string{"w_1:t1", "w1:t_1", "w1:t1:x"} {
		if _, err := KeyFor("default", tab); err == nil {
			t.Errorf("KeyFor(%q) accepted", tab)
		}
	}
	s := newStore(t)
	for _, tab := range []string{"w1:t1", "wA:t10", "w1X:t2", "w.1:t-1"} {
		if err := s.Save(mustKey(t, "a-b_1", tab), "memo"); err != nil {
			t.Fatal(err)
		}
	}
	keys, err := s.Keys("a-b_1")
	if err != nil {
		t.Fatal(err)
	}
	if got := tabIDs(keys); got != "w.1:t-1 w1:t1 w1X:t2 wA:t10" {
		t.Fatalf("keys = %q", got)
	}
}

// A process killed at any moment while saving leaves the previous or the new memo, never a broken one.
func TestKillingAWriterMidSaveLeavesAWholeMemo(t *testing.T) {
	if testing.Short() {
		t.Skip("spawns writer processes")
	}
	root := t.TempDir()
	s := Store{Root: root}
	k := mustKey(t, "default", "w1:t1")
	if err := s.Save(k, versionA); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 15; i++ {
		cmd := exec.Command(os.Args[0], "-test.run=^TestHelperWriterLoop$")
		cmd.Env = append(os.Environ(), "HERDR_MEMO_WRITER_ROOT="+root)
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		time.Sleep(time.Duration(20+i*7) * time.Millisecond)
		_ = cmd.Process.Signal(syscall.SIGKILL)
		_ = cmd.Wait()
		got, err := s.Load(k)
		if err != nil {
			t.Fatal(err)
		}
		if got != versionA && got != versionB {
			t.Fatalf("round %d: memo is neither version (len %d)", i, len(got))
		}
	}
}

var (
	versionA = strings.Repeat("A 全角の行\n", 20000)
	versionB = strings.Repeat("B 全角の行\n", 30000)
)

// TestHelperWriterLoop is the writer process of TestKillingAWriterMidSaveLeavesAWholeMemo.
func TestHelperWriterLoop(t *testing.T) {
	root := os.Getenv("HERDR_MEMO_WRITER_ROOT")
	if root == "" {
		t.Skip("helper process only")
	}
	s := Store{Root: root}
	k, _ := KeyFor("default", "w1:t1")
	for {
		_ = s.Save(k, versionB)
		_ = s.Save(k, versionA)
	}
}

func assertMode(t *testing.T, path string, want os.FileMode) {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := info.Mode().Perm(); got != want {
		t.Errorf("%s mode = %o, want %o", path, got, want)
	}
}

func tabIDs(keys []Key) string {
	ids := make([]string, len(keys))
	for i, k := range keys {
		ids[i] = k.TabID
	}
	return strings.Join(ids, " ")
}

func TestDeleteRemovesTheTabsUnsavedCopiesButNotAnotherTabs(t *testing.T) {
	s := newStore(t)
	closed := mustKey(t, "default", "w1:t1")
	// Their copies' names start with the closed tab's: .w1_t1.unsaved-x.unsaved-<n>.md, .w1_t10.unsaved-<n>.md
	others := []Key{mustKey(t, "default", "w1:t1.unsaved-x"), mustKey(t, "default", "w1:t10")}
	for _, k := range append([]Key{closed, closed}, others...) {
		if _, err := s.Rescue(k, "unsaved"); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.Delete(closed); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.UnsavedCopies(closed); len(got) != 0 {
		t.Errorf("copies of the closed tab left: %v", got)
	}
	for _, k := range others {
		if got, _ := s.UnsavedCopies(k); len(got) != 1 {
			t.Errorf("copies of %s: %v", k.TabID, got)
		}
	}
}

func TestSetTaskPutsTheTaskAboveTheMemoAndReplacesOnlyThatBlockLater(t *testing.T) {
	s := newStore(t)
	k := mustKey(t, "default", "w1:t1")
	if err := s.Save(k, "- [ ] my own note\n---\nbelow a rule of my own\n"); err != nil {
		t.Fatal(err)
	}
	if err := s.SetTask(k, "fix the login bug\nand add a test"); err != nil {
		t.Fatal(err)
	}
	first := "## Task\nfix the login bug\nand add a test\n<!-- end of task -->\n- [ ] my own note\n---\nbelow a rule of my own\n"
	if body, _ := s.Load(k); body != first {
		t.Fatalf("after the first task: %q", body)
	}
	if err := s.SetTask(k, "login bug: retry the token refresh"); err != nil {
		t.Fatal(err)
	}
	second := "## Task\nlogin bug: retry the token refresh\n<!-- end of task -->\n- [ ] my own note\n---\nbelow a rule of my own\n"
	if body, _ := s.Load(k); body != second {
		t.Fatalf("after the second task: %q", body)
	}
}

func TestSetTaskOnAnEmptyMemoWritesOnlyTheTask(t *testing.T) {
	s := newStore(t)
	k := mustKey(t, "default", "w1:t1")
	if err := s.SetTask(k, "write the README\n"); err != nil {
		t.Fatal(err)
	}
	if body, _ := s.Load(k); body != "## Task\nwrite the README\n<!-- end of task -->\n" {
		t.Fatalf("memo = %q", body)
	}
}

// The block's end line inside the task would otherwise end the block early, and the next task would
// leave the rest behind.
func TestTheEndLineInsideTheTaskTextIsReplacedWithTheNextTask(t *testing.T) {
	s := newStore(t)
	k := mustKey(t, "default", "w1:t1")
	if err := s.SetTask(k, "before\n<!-- end of task -->\nafter"); err != nil {
		t.Fatal(err)
	}
	if err := s.SetTask(k, "summary"); err != nil {
		t.Fatal(err)
	}
	if body, _ := s.Load(k); body != "## Task\nsummary\n<!-- end of task -->\n" {
		t.Fatalf("memo = %q", body)
	}
}

// A heading of the memo's own, or a block whose end line was deleted, cannot be told from text the user
// wrote, so all of it is kept below the new task.
func TestAMemoStartingWithATaskHeadingButNoEndLineIsKeptWholeBelowTheTask(t *testing.T) {
	s := newStore(t)
	k := mustKey(t, "default", "w1:t1")
	own := "## Task\n- [ ] step one\n---\n## Notes\nkeep this\n"
	if err := s.Save(k, own); err != nil {
		t.Fatal(err)
	}
	if err := s.SetTask(k, "new task"); err != nil {
		t.Fatal(err)
	}
	if body, _ := s.Load(k); body != "## Task\nnew task\n<!-- end of task -->\n"+own {
		t.Fatalf("memo = %q", body)
	}
}

func TestTheTaskShowsItsDirectoryBelowTheTextAndKeepsItWhenOnlyTheTextChanges(t *testing.T) {
	s := newStore(t)
	k := mustKey(t, "default", "w1:t1")
	if err := s.Save(k, "my note\n"); err != nil {
		t.Fatal(err)
	}
	if err := s.StartTask(k, "~/source/app", "fix the login bug"); err != nil {
		t.Fatal(err)
	}
	if body, _ := s.Load(k); body != "## Task\nfix the login bug\nDir: ~/source/app\n<!-- end of task -->\nmy note\n" {
		t.Fatalf("with a directory: %q", body)
	}
	if err := s.SetTask(k, "login bug: retry the token refresh"); err != nil {
		t.Fatal(err)
	}
	if body, _ := s.Load(k); body != "## Task\nlogin bug: retry the token refresh\nDir: ~/source/app\n<!-- end of task -->\nmy note\n" {
		t.Fatalf("text only: %q", body)
	}
	if err := s.StartTask(k, "~/source/api", "add the endpoint"); err != nil {
		t.Fatal(err)
	}
	if body, _ := s.Load(k); body != "## Task\nadd the endpoint\nDir: ~/source/api\n<!-- end of task -->\nmy note\n" {
		t.Fatalf("another directory: %q", body)
	}
}

func TestStartingATaskWithoutADirectoryDropsTheDirLineAndALineBreakInTheDirectoryIsASpace(t *testing.T) {
	s := newStore(t)
	k := mustKey(t, "default", "w1:t1")
	if err := s.StartTask(k, "/tmp/a\nb", "first"); err != nil {
		t.Fatal(err)
	}
	if body, _ := s.Load(k); body != "## Task\nfirst\nDir: /tmp/a b\n<!-- end of task -->\n" {
		t.Fatalf("a directory with a line break: %q", body)
	}
	if err := s.StartTask(k, "", "second"); err != nil {
		t.Fatal(err)
	}
	if body, _ := s.Load(k); body != "## Task\nsecond\n<!-- end of task -->\n" {
		t.Fatalf("no directory: %q", body)
	}
}

func TestTheChecklistOfATasklistGoesBelowTheDirectoryAndOnlyStartingATaskDropsIt(t *testing.T) {
	s := newStore(t)
	k := mustKey(t, "default", "w1:t1")
	if err := s.StartTask(k, "~/source/app", "fix the login bug"); err != nil {
		t.Fatal(err)
	}
	tasklist := "# Login bug\n\n## Done when\n\n```\n- [ ] an example in a code block\n```\n\n" +
		"- [x] 1-1 reproduce it\n  - [ ] an indented step\n  details of 1-1\n- [ ] 1-2 fix it\r\n- [X] 1-3 review\n- [ ]\n- [ ]not a box\n"
	if err := s.SetChecklist(k, ChecklistLines(tasklist)); err != nil {
		t.Fatal(err)
	}
	withList := "## Task\nfix the login bug\nDir: ~/source/app\n- [x] 1-1 reproduce it\n- [ ] 1-2 fix it\n- [X] 1-3 review\n- [ ]\n<!-- end of task -->\n"
	if body, _ := s.Load(k); body != withList {
		t.Fatalf("with the checklist: %q", body)
	}
	if err := s.SetTask(k, "login bug: retry the token refresh"); err != nil {
		t.Fatal(err)
	}
	if body, _ := s.Load(k); body != strings.Replace(withList, "fix the login bug", "login bug: retry the token refresh", 1) {
		t.Fatalf("after the summary: %q", body)
	}
	if err := s.SetChecklist(k, ChecklistLines("- [x] 2-1 another tasklist\n")); err != nil {
		t.Fatal(err)
	}
	if body, _ := s.Load(k); body != "## Task\nlogin bug: retry the token refresh\nDir: ~/source/app\n- [x] 2-1 another tasklist\n<!-- end of task -->\n" {
		t.Fatalf("another tasklist: %q", body)
	}
	if err := s.StartTask(k, "~/source/app", "write the release notes"); err != nil {
		t.Fatal(err)
	}
	if body, _ := s.Load(k); body != "## Task\nwrite the release notes\nDir: ~/source/app\n<!-- end of task -->\n" {
		t.Fatalf("a new task: %q", body)
	}
}

func TestLinesOfThePromptThatLookLikeTheDirLineOrTheChecklistStayInTheTextWithoutADirectory(t *testing.T) {
	s := newStore(t)
	k := mustKey(t, "default", "w1:t1")
	if err := s.StartTask(k, "", "do these\n- [ ] one\nDir: elsewhere"); err != nil {
		t.Fatal(err)
	}
	if err := s.SetChecklist(k, ChecklistLines("- [ ] 1-1 step\n")); err != nil {
		t.Fatal(err)
	}
	if body, _ := s.Load(k); body != "## Task\ndo these\n - [ ] one\n Dir: elsewhere\n- [ ] 1-1 step\n<!-- end of task -->\n" {
		t.Fatalf("with the checklist: %q", body)
	}
	if err := s.SetTask(k, "two steps"); err != nil {
		t.Fatal(err)
	}
	if body, _ := s.Load(k); body != "## Task\ntwo steps\n- [ ] 1-1 step\n<!-- end of task -->\n" {
		t.Fatalf("after the summary: %q", body)
	}
}

func TestABlockEditedByHandKeepsItsDirectoryAndEverythingBelowItWhenTheTextChanges(t *testing.T) {
	s := newStore(t)
	k := mustKey(t, "default", "w1:t1")
	if err := s.Save(k, "## Task\nold\nDir: ~/source/app\n- [ ] 1-1 step\nmy note in the block\n\n<!-- end of task -->\n"); err != nil {
		t.Fatal(err)
	}
	if err := s.SetTask(k, "new summary"); err != nil {
		t.Fatal(err)
	}
	if body, _ := s.Load(k); body != "## Task\nnew summary\nDir: ~/source/app\n- [ ] 1-1 step\nmy note in the block\n<!-- end of task -->\n" {
		t.Fatalf("after the summary: %q", body)
	}
	if err := s.SetChecklist(k, ChecklistLines("- [x] 1-1 step\n")); err != nil {
		t.Fatal(err)
	}
	if body, _ := s.Load(k); body != "## Task\nnew summary\nDir: ~/source/app\n- [x] 1-1 step\n<!-- end of task -->\n" {
		t.Fatalf("after the checklist: %q", body)
	}
}

func TestABlockWithNothingInItIsNeitherPutOnTheMemoNorKept(t *testing.T) {
	s := newStore(t)
	k := mustKey(t, "default", "w1:t1")
	if err := s.Save(k, "my note\n"); err != nil {
		t.Fatal(err)
	}
	if err := s.SetChecklist(k, ChecklistLines("# Draft\n\nno steps yet\n")); err != nil {
		t.Fatal(err)
	}
	if err := s.SetTask(k, "\n"); err != nil {
		t.Fatal(err)
	}
	if body, _ := s.Load(k); body != "my note\n" {
		t.Fatalf("on a memo without a block: %q", body)
	}
	if err := s.Save(k, "## Task\n\n<!-- end of task -->\nmy note\n"); err != nil {
		t.Fatal(err)
	}
	if err := s.SetChecklist(k, nil); err != nil {
		t.Fatal(err)
	}
	if body, _ := s.Load(k); body != "my note\n" {
		t.Fatalf("an empty block: %q", body)
	}
}

func TestAChecklistOnAMemoWithoutATaskPutsABlockOfOnlyTheChecklistAboveIt(t *testing.T) {
	s := newStore(t)
	k := mustKey(t, "default", "w1:t1")
	if err := s.Save(k, "my note\n"); err != nil {
		t.Fatal(err)
	}
	if err := s.SetChecklist(k, ChecklistLines("- [ ] 1-1 step\n")); err != nil {
		t.Fatal(err)
	}
	if body, _ := s.Load(k); body != "## Task\n- [ ] 1-1 step\n<!-- end of task -->\nmy note\n" {
		t.Fatalf("memo = %q", body)
	}
}

func TestABlockWithTheDirectoryInItsHeadingKeepsTheDirectoryOnTheDirLine(t *testing.T) {
	s := newStore(t)
	k := mustKey(t, "default", "w1:t1")
	if err := s.Save(k, "## Task: ~/source/app\nold task\n<!-- end of task -->\nmy note\n"); err != nil {
		t.Fatal(err)
	}
	if err := s.SetTask(k, "new summary"); err != nil {
		t.Fatal(err)
	}
	if body, _ := s.Load(k); body != "## Task\nnew summary\nDir: ~/source/app\n<!-- end of task -->\nmy note\n" {
		t.Fatalf("memo = %q", body)
	}
	if err := s.Save(k, "## Task: ~/source/app\nthe log\nDir: /var/log is full\nmore text\n<!-- end of task -->\n"); err != nil {
		t.Fatal(err)
	}
	if err := s.SetChecklist(k, ChecklistLines("- [ ] 1-1 step\n")); err != nil {
		t.Fatal(err)
	}
	if body, _ := s.Load(k); body != "## Task\nthe log\nDir: /var/log is full\nmore text\nDir: ~/source/app\n- [ ] 1-1 step\n<!-- end of task -->\n" {
		t.Fatalf("a line of the text like the dir line: %q", body)
	}
}

func TestOnlyTheTaskHeadingWithOrWithoutADirectoryStartsATaskBlock(t *testing.T) {
	cases := map[string]struct {
		first string
		want  int
	}{
		"plain heading":          {"## Task", 2},
		"heading with directory": {"## Task: ~/source/app", 2},
		"another heading":        {"## Tasks", -1},
		"no space after colon":   {"## Task:~/source/app", -1},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			if got := TaskEnd([]string{c.first, "text", "<!-- end of task -->", "my note"}); got != c.want {
				t.Fatalf("TaskEnd = %d, want %d", got, c.want)
			}
		})
	}
}

func TestAMemoStartingWithAHeadingWithADirectoryButNoEndLineIsKeptWholeBelowTheTask(t *testing.T) {
	s := newStore(t)
	k := mustKey(t, "default", "w1:t1")
	own := "## Task: ~/source/app\n- [ ] step one\n---\nkeep this\n"
	if err := s.Save(k, own); err != nil {
		t.Fatal(err)
	}
	if err := s.SetTask(k, "new task"); err != nil {
		t.Fatal(err)
	}
	if body, _ := s.Load(k); body != "## Task\nnew task\n<!-- end of task -->\n"+own {
		t.Fatalf("memo = %q", body)
	}
}
