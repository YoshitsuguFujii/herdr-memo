package memo

import (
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
	if !strings.HasPrefix(string(raw), "---\n") || !strings.HasSuffix(string(raw), "---\n## Next\n- [ ] 日本語のメモ\n") {
		t.Fatalf("file is not front matter + Markdown body:\n%s", raw)
	}
	assertMode(t, s.MemoPath(k), 0o600)
	assertMode(t, filepath.Dir(s.MemoPath(k)), 0o700)
	assertMode(t, filepath.Join(s.Root, "memos"), 0o700)
}

func TestSavingAgainKeepsTheCreationTime(t *testing.T) {
	first := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	now := first
	s := Store{Root: t.TempDir(), Now: func() time.Time { return now }}
	k := mustKey(t, "default", "w1:t1")
	if err := s.Save(k, "a"); err != nil {
		t.Fatal(err)
	}
	now = first.Add(48 * time.Hour)
	if err := s.Save(k, "b"); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(s.MemoPath(k))
	if !strings.Contains(string(raw), "created: 2026-12-01T09:00:00Z") {
		t.Fatalf("creation time changed:\n%s", raw)
	}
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

func TestMissingMemoLoadsAsEmpty(t *testing.T) {
	s := newStore(t)
	body, err := s.Load(mustKey(t, "default", "w1:t1"))
	if err != nil || body != "" {
		t.Fatalf("Load = %q, %v", body, err)
	}
}

func TestHandWrittenFileWithoutFrontMatterKeepsAllItsText(t *testing.T) {
	s := newStore(t)
	k := mustKey(t, "default", "w1:t1")
	for _, text := range []string{"just text\n", "---\nunclosed front matter\n"} {
		if err := writeAtomic(s.MemoPath(k), []byte(text)); err != nil {
			t.Fatal(err)
		}
		if got, _ := s.Load(k); got != text {
			t.Errorf("Load = %q, want %q", got, text)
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
		if err := s.UpdateState(k, func(st *TabState) { *st = TabState{Visible: true, Cols: 40} }); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.Delete(closed); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.Load(closed); got != "" {
		t.Errorf("closed tab memo = %q", got)
	}
	if st := s.LoadState(closed); st != (TabState{}) {
		t.Errorf("closed tab state = %+v", st)
	}
	if got, _ := s.Load(kept); got != "memo" {
		t.Errorf("other tab memo = %q", got)
	}
	if st := s.LoadState(kept); !st.Visible || st.Cols != 40 {
		t.Errorf("other tab state = %+v", st)
	}
}

func TestDeleteWorkspaceRemovesOnlyThatWorkspacesTabs(t *testing.T) {
	s := newStore(t)
	for _, tab := range []string{"w1:t1", "w1:t2", "w1X:t1", "w2:t1"} {
		if err := s.Save(mustKey(t, "default", tab), tab); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.DeleteWorkspace("default", "w1"); err != nil {
		t.Fatal(err)
	}
	keys, _ := s.Keys("default")
	if got := tabIDs(keys); got != "w1X:t1 w2:t1" {
		t.Fatalf("remaining tabs = %q", got)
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
	if names, _ := s.Instances(); strings.Join(names, " ") != "work" {
		t.Fatalf("instances with memos = %v", names)
	}
}

func TestKeysListTabsWithAMemoOrAStateAndIgnoreScratchFiles(t *testing.T) {
	s := newStore(t)
	if err := s.Save(mustKey(t, "default", "w1:t1"), "memo"); err != nil {
		t.Fatal(err)
	}
	if err := s.UpdateState(mustKey(t, "default", "w2:t3"), func(st *TabState) { st.Visible = true }); err != nil {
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
	for _, tab := range []string{"", "w1", "../w1:t1", "w1/t1:x", "w1:t1/../../x", ":t1"} {
		if _, err := KeyFor("default", tab); err == nil {
			t.Errorf("KeyFor(%q) accepted", tab)
		}
	}
	if _, err := KeyFor("..", "w1:t1"); err == nil {
		t.Errorf("instance \"..\" accepted")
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
	versionA := strings.Repeat("A 全角の行\n", 20000)
	versionB := strings.Repeat("B 全角の行\n", 30000)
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

// TestHelperWriterLoop is the writer process of TestKillingAWriterMidSaveLeavesAWholeMemo.
func TestHelperWriterLoop(t *testing.T) {
	root := os.Getenv("HERDR_MEMO_WRITER_ROOT")
	if root == "" {
		t.Skip("helper process only")
	}
	s := Store{Root: root}
	k, _ := KeyFor("default", "w1:t1")
	versionA := strings.Repeat("A 全角の行\n", 20000)
	versionB := strings.Repeat("B 全角の行\n", 30000)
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
