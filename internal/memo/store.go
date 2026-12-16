package memo

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"time"
)

// An instance is a Herdr session: the default one or a named one. Tab and workspace ids repeat
// across instances, so the instance is part of the key.
type Key struct {
	Instance    string
	WorkspaceID string
	TabID       string
}

func KeyFor(instance, tabID string) (Key, error) {
	if err := checkInstance(instance); err != nil {
		return Key{}, err
	}
	ws, tab, ok := strings.Cut(tabID, ":")
	if !ok || !validWord(ws, false) || !validWord(tab, false) {
		return Key{}, fmt.Errorf("invalid tab id %q", tabID)
	}
	return Key{Instance: instance, WorkspaceID: ws, TabID: tabID}, nil
}

// The instance is a folder name; glob characters in it would reach other instances' files.
func checkInstance(instance string) error {
	if !validWord(instance, true) {
		return fmt.Errorf("invalid session name %q", instance)
	}
	return nil
}

// Herdr ids are short ASCII words; anything else must not reach a file name. Tab ids may not hold
// '_', which stands for their ':' in file names, so every file name reads back as the id it came from.
// A leading dot would hide the file among scratch files.
func validWord(word string, underscore bool) bool {
	if word == "" || word[0] == '.' {
		return false
	}
	for _, r := range word {
		ok := r == '-' || r == '.' || r == '_' && underscore || r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z'
		if !ok {
			return false
		}
	}
	return true
}

func (k Key) stem() string { return strings.ReplaceAll(k.TabID, ":", "_") }

func keyFromStem(instance, stem string) (Key, bool) {
	ws, tab, ok := strings.Cut(stem, "_")
	if !ok {
		return Key{}, false
	}
	k, err := KeyFor(instance, ws+":"+tab)
	return k, err == nil
}

type TabState struct {
	// 0 means the default.
	Cols int `json:"cols,omitempty"`
	// PaneID is the memo pane last opened in this tab. After a restart it may point at a leftover shell.
	PaneID     string `json:"pane_id,omitempty"`
	ReturnPane string `json:"return_pane,omitempty"`
	// TaskSessions are the agent sessions whose first prompt the task hook wrote, the latest last.
	TaskSessions []string `json:"task_sessions,omitempty"`
}

type Store struct {
	Root string
	Now  func() time.Time
}

func (s Store) MemoPath(k Key) string {
	return filepath.Join(s.Root, "memos", k.Instance, k.stem()+".md")
}

func (s Store) statePath(k Key) string {
	return filepath.Join(s.Root, "tabs", k.Instance, k.stem()+".json")
}

func (s Store) Load(k Key) (string, error) {
	data, err := os.ReadFile(s.MemoPath(k))
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return string(data), nil
}

func (s Store) Save(k Key, body string) error {
	return s.Update(k, func(string, bool) (string, error) { return body, nil })
}

// Runs under the store lock, so no other write lands between reading the memo and writing it.
// exists is false when there is no memo file; it stays missing when change returns "". An error from
// change leaves the memo as it is and is returned.
func (s Store) Update(k Key, change func(cur string, exists bool) (string, error)) error {
	return s.withLock(k, func() error {
		data, err := os.ReadFile(s.MemoPath(k))
		exists := err == nil
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		next, err := change(string(data), exists)
		if err != nil {
			return err
		}
		if next == string(data) {
			return nil
		}
		return writeAtomic(s.MemoPath(k), []byte(next))
	})
}

func (s Store) Append(k Key, text string) error {
	return s.Update(k, func(body string, _ bool) (string, error) {
		if body != "" && !strings.HasSuffix(body, "\n") {
			body += "\n"
		}
		return body + strings.TrimRight(text, "\n") + "\n", nil
	})
}

// taskHeading starts the block at the top of a memo that says what the tab is working on. A heading
// followed by ": " and a directory is read as a block too.
const taskHeading = "## Task"

// taskEndLine ends the task block. It is a line nobody writes by hand, not a Markdown rule: a memo of the
// user's own that starts with the heading is then never taken for the block, and none of it is replaced.
const taskEndLine = "<!-- end of task -->"

const dirPrefix = "Dir: "

// task is the block read from the bottom up: everything below the dir line is the checklist, and
// without a dir line, the checklist lines at the end are.
type task struct {
	text      []string
	dir       string
	checklist []string
}

// SetTask replaces the text of the task block at the top of the memo and keeps its directory and
// checklist, or puts a block above the memo. The rest of the memo stays as it is.
func (s Store) SetTask(k Key, text string) error {
	return s.updateTask(k, func(t *task) { t.text = taskText(text) })
}

// StartTask replaces the whole block: the text, the directory, or no directory when dir is empty, and
// no checklist.
func (s Store) StartTask(k Key, dir, text string) error {
	return s.updateTask(k, func(t *task) {
		*t = task{text: taskText(text), dir: strings.NewReplacer("\n", " ", "\r", " ").Replace(dir)}
	})
}

// SetChecklist replaces the checklist of the task block with the checklist lines of tasklist, a
// Markdown file.
func (s Store) SetChecklist(k Key, tasklist string) error {
	var items []string
	inCode := false
	for _, line := range strings.Split(tasklist, "\n") {
		line = strings.TrimRight(line, "\r")
		switch {
		case strings.HasPrefix(line, "```"):
			inCode = !inCode
		case !inCode && isChecklistLine(line):
			items = append(items, line)
		}
	}
	return s.updateTask(k, func(t *task) { t.checklist = items })
}

// A block left with nothing in it is not written, so a tasklist without checklist lines puts no empty
// block on a memo that has none.
func (s Store) updateTask(k Key, change func(*task)) error {
	return s.Update(k, func(body string, _ bool) (string, error) {
		cur := strings.Split(body, "\n")
		var t task
		rest := body
		if end := TaskEnd(cur); end >= 0 {
			t, rest = readTask(cur[0], cur[1:end]), strings.Join(cur[end+1:], "\n")
		}
		change(&t)
		if len(t.text) == 0 && t.dir == "" && len(t.checklist) == 0 {
			return rest, nil
		}
		lines := append([]string{taskHeading}, t.text...)
		if t.dir != "" {
			lines = append(lines, dirPrefix+t.dir)
		}
		lines = append(append(lines, t.checklist...), taskEndLine)
		return strings.Join(lines, "\n") + "\n" + rest, nil
	})
}

func readTask(heading string, lines []string) task {
	var t task
	if dir, ok := strings.CutPrefix(heading, taskHeading+": "); ok {
		t.dir = dir
	}
	n := len(lines)
	for n > 0 && strings.TrimSpace(lines[n-1]) == "" {
		n--
	}
	lines = lines[:n]
	for i := n - 1; i >= 0; i-- {
		if dir, ok := strings.CutPrefix(lines[i], dirPrefix); ok {
			t.text, t.dir, t.checklist = lines[:i], dir, lines[i+1:]
			return t
		}
	}
	for n > 0 && isChecklistLine(lines[n-1]) {
		n--
	}
	t.text, t.checklist = lines[:n], lines[n:]
	return t
}

// taskText escapes the lines that would be read as the end of the block, the dir line or the checklist.
func taskText(text string) []string {
	lines := strings.Split(strings.TrimRight(text, "\n"), "\n")
	for i, line := range lines {
		if line == taskEndLine || strings.HasPrefix(line, dirPrefix) || isChecklistLine(line) {
			lines[i] = " " + line
		}
	}
	return lines
}

func isChecklistLine(line string) bool {
	for _, box := range []string{"- [ ]", "- [x]", "- [X]"} {
		if rest, ok := strings.CutPrefix(line, box); ok && (rest == "" || rest[0] == ' ') {
			return true
		}
	}
	return false
}

// TaskEnd returns the index of the line that ends the task block at the top of the memo, or -1 when the
// memo has no task block.
func TaskEnd(lines []string) int {
	if len(lines) == 0 || lines[0] != taskHeading && !strings.HasPrefix(lines[0], taskHeading+": ") {
		return -1
	}
	for i, line := range lines[1:] {
		if line == taskEndLine {
			return i + 1
		}
	}
	return -1
}

// The name starts with a dot, so the file is never taken for a tab's memo.
func (s Store) Rescue(k Key, text string) (string, error) {
	dir := filepath.Dir(s.MemoPath(k))
	if err := ensureDir(dir); err != nil {
		return "", err
	}
	f, err := os.CreateTemp(dir, "."+k.stem()+copyMark+"*.md")
	if err != nil {
		return "", err
	}
	_, err = f.WriteString(text)
	if err == nil {
		err = syscall.Fsync(int(f.Fd()))
	}
	return f.Name(), errors.Join(err, f.Close())
}

func (s Store) UnsavedCopies(k Key) ([]string, error) {
	dir := filepath.Dir(s.MemoPath(k))
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	var paths []string
	for _, e := range entries {
		if stem, ok := copyStem(e.Name()); ok && stem == k.stem() {
			paths = append(paths, filepath.Join(dir, e.Name()))
		}
	}
	return paths, err
}

const copyMark = ".unsaved-"

// copyStem returns the stem of the tab whose unsaved copy the file is. A stem may hold copyMark too, so
// the mark is the last one, followed only by the number os.CreateTemp put in.
func copyStem(name string) (string, bool) {
	rest, dot := strings.CutPrefix(name, ".")
	rest, md := strings.CutSuffix(rest, ".md")
	i := strings.LastIndex(rest, copyMark)
	if !dot || !md || i < 0 {
		return "", false
	}
	n := rest[i+len(copyMark):]
	if n == "" || strings.Trim(n, "0123456789") != "" {
		return "", false
	}
	return rest[:i], true
}

// Delete removes the tab's memo, its unsaved copies and its state.
func (s Store) Delete(k Key) error {
	return s.withLock(k, func() error { return errors.Join(s.removeMemo(k), removeIfExists(s.statePath(k))) })
}

// DeleteMemo removes the tab's memo and its unsaved copies, and keeps its state.
func (s Store) DeleteMemo(k Key) error {
	return s.withLock(k, func() error { return s.removeMemo(k) })
}

func (s Store) removeMemo(k Key) error {
	copies, err := s.UnsavedCopies(k)
	errs := []error{err, removeIfExists(s.MemoPath(k))}
	for _, path := range copies {
		errs = append(errs, removeIfExists(path))
	}
	return errors.Join(errs...)
}

func (s Store) Keys(instance string) ([]Key, error) {
	if err := checkInstance(instance); err != nil {
		return nil, err
	}
	seen := map[Key]bool{}
	for _, dir := range []string{"memos", "tabs"} {
		entries, err := os.ReadDir(filepath.Join(s.Root, dir, instance))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		for _, e := range entries {
			name := e.Name()
			if e.IsDir() {
				continue
			}
			stem, ok := copyStem(name)
			if !ok {
				if strings.HasPrefix(name, ".") {
					continue
				}
				stem = strings.TrimSuffix(name, filepath.Ext(name))
			}
			if k, ok := keyFromStem(instance, stem); ok {
				seen[k] = true
			}
		}
	}
	keys := make([]Key, 0, len(seen))
	for k := range seen {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool { return keys[i].TabID < keys[j].TabID })
	return keys, nil
}

// AllKeys lists the tabs with a memo, an unsaved copy or a state in every instance.
func (s Store) AllKeys() ([]Key, error) {
	seen := map[string]bool{}
	var all []Key
	for _, dir := range []string{"memos", "tabs"} {
		entries, err := os.ReadDir(filepath.Join(s.Root, dir))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		for _, e := range entries {
			if !e.IsDir() || !validWord(e.Name(), true) || seen[e.Name()] {
				continue
			}
			seen[e.Name()] = true
			keys, err := s.Keys(e.Name())
			if err != nil {
				return nil, err
			}
			all = append(all, keys...)
		}
	}
	return all, nil
}

func (s Store) LoadState(k Key) TabState {
	var st TabState
	data, err := os.ReadFile(s.statePath(k))
	if err == nil {
		_ = json.Unmarshal(data, &st)
	}
	return st
}

// UpdateState changes the tab state under the store lock, so the memo pane and an action
// changing different fields at the same moment do not undo each other.
func (s Store) UpdateState(k Key, change func(*TabState)) error {
	return s.updateState(k, true, change)
}

// UpdateExistingState is UpdateState for a tab whose state was written already; a deleted state
// stays deleted.
func (s Store) UpdateExistingState(k Key, change func(*TabState)) error {
	return s.updateState(k, false, change)
}

func (s Store) updateState(k Key, create bool, change func(*TabState)) error {
	return s.withLock(k, func() error {
		if _, err := os.Stat(s.statePath(k)); !create && errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		st := s.LoadState(k)
		change(&st)
		data, err := json.Marshal(st)
		if err != nil {
			return err
		}
		return writeAtomic(s.statePath(k), append(data, '\n'))
	})
}

func (s Store) WrittenBefore(k Key, t time.Time) bool {
	copies, _ := s.UnsavedCopies(k)
	for _, path := range append([]string{s.MemoPath(k), s.statePath(k)}, copies...) {
		if info, err := os.Stat(path); err == nil && !info.ModTime().Before(t) {
			return false
		}
	}
	return true
}

func (s Store) HasState(k Key) bool {
	_, err := os.Stat(s.statePath(k))
	return err == nil
}

// The zero time means there is no memo.
func (s Store) ModTime(k Key) time.Time {
	info, err := os.Stat(s.MemoPath(k))
	if err != nil {
		return time.Time{}
	}
	return info.ModTime()
}

func (s Store) RemoveStaleTemps(instance string, olderThan time.Duration) {
	if checkInstance(instance) != nil {
		return
	}
	for _, dir := range []string{"memos", "tabs"} {
		matches, _ := filepath.Glob(filepath.Join(s.Root, dir, instance, ".*.tmp-*"))
		for _, m := range matches {
			if info, err := os.Stat(m); err == nil && s.now().Sub(info.ModTime()) > olderThan {
				_ = os.Remove(m)
			}
		}
	}
}

func (s Store) withLock(k Key, fn func() error) error {
	return lockFile(filepath.Join(s.Root, "memos", k.Instance, ".lock"), fn)
}

// A separate lock from the one around writes, so fn may save memos and tab states.
func (s Store) OneAtATime(instance string, fn func() error) error {
	if err := checkInstance(instance); err != nil {
		return err
	}
	return lockFile(filepath.Join(s.Root, "tabs", instance, ".lock"), fn)
}

func lockFile(path string, fn func() error) error {
	if err := ensureDir(filepath.Dir(path)); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
		return err
	}
	defer syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
	return fn()
}

func (s Store) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

func writeAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := ensureDir(dir); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, "."+filepath.Base(path)+".tmp-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	// Plain fsync, not File.Sync: on macOS File.Sync is F_FULLFSYNC, which flushes the drive cache and
	// makes every toggle noticeably slow. A process crash cannot tear the file either way.
	if err := syscall.Fsync(int(tmp.Fd())); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

// MkdirAll leaves the mode of an existing directory as it is, so it is set here as well.
func ensureDir(dir string) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	return os.Chmod(dir, 0o700)
}

func removeIfExists(path string) error {
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}
