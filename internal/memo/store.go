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

// Tab and workspace ids repeat across instances (the default session and named sessions),
// so the instance is part of the key.
type Key struct {
	Instance    string
	WorkspaceID string
	TabID       string
}

func KeyFor(instance, tabID string) (Key, error) {
	ws, tab, ok := strings.Cut(tabID, ":")
	if !ok || !validWord(ws, false) || !validWord(tab, false) || !validWord(instance, true) {
		return Key{}, fmt.Errorf("invalid tab id %q", tabID)
	}
	return Key{Instance: instance, WorkspaceID: ws, TabID: tabID}, nil
}

// Herdr ids are short ASCII words; anything else must not reach a file name. Tab ids may not hold
// '_', which stands for their ':' in file names, so every file name reads back as the id it came from.
func validWord(word string, underscore bool) bool {
	if word == "" || word == "." || word == ".." {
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
	// Cols is the remembered inner width of the memo pane; 0 means the default.
	Cols int `json:"cols,omitempty"`
	// PaneID is the memo pane last opened in this tab. After a restart it may point at a leftover shell.
	PaneID     string `json:"pane_id,omitempty"`
	ReturnPane string `json:"return_pane,omitempty"`
}

// Store keeps memos under <root>/memos/<instance>/ and tab states under <root>/tabs/<instance>/.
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

// Update replaces the memo with what change makes of it, under the store lock, so no other write
// lands between reading the memo and writing it. exists is false when there is no memo file; it stays
// missing when change returns "". An error from change leaves the memo as it is and is returned.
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

// Rescue writes text that could not be saved as the memo to a new file beside it and returns its path.
// The name starts with a dot, so the file is never taken for a tab's memo, listed or purged.
func (s Store) Rescue(k Key, text string) (string, error) {
	dir := filepath.Dir(s.MemoPath(k))
	if err := ensureDir(dir); err != nil {
		return "", err
	}
	f, err := os.CreateTemp(dir, "."+k.stem()+".unsaved-*.md")
	if err != nil {
		return "", err
	}
	_, err = f.WriteString(text)
	if err == nil {
		err = syscall.Fsync(int(f.Fd()))
	}
	return f.Name(), errors.Join(err, f.Close())
}

func (s Store) Delete(k Key) error {
	return s.withLock(k, func() error {
		return errors.Join(removeIfExists(s.MemoPath(k)), removeIfExists(s.statePath(k)))
	})
}

func (s Store) Keys(instance string) ([]Key, error) {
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
			if strings.HasPrefix(name, ".") || e.IsDir() {
				continue
			}
			if k, ok := keyFromStem(instance, strings.TrimSuffix(name, filepath.Ext(name))); ok {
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

// AllKeys lists the tabs with a memo or a state in every instance.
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

func (s Store) MarkServerStart(instance string, t time.Time) error {
	k := Key{Instance: instance}
	return s.withLock(k, func() error {
		return writeAtomic(s.startPath(instance), []byte(t.Format(time.RFC3339Nano)+"\n"))
	})
}

func (s Store) ServerStart(instance string) (t time.Time, ok bool) {
	data, err := os.ReadFile(s.startPath(instance))
	if err != nil {
		return time.Time{}, false
	}
	t, err = time.Parse(time.RFC3339Nano, strings.TrimSpace(string(data)))
	return t, err == nil
}

func (s Store) startPath(instance string) string {
	return filepath.Join(s.Root, "tabs", instance, ".server-started")
}

func (s Store) WrittenBefore(k Key, t time.Time) bool {
	for _, path := range []string{s.MemoPath(k), s.statePath(k)} {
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

// Existing directories are tightened too, not only new ones.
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
