// Package memo stores one Markdown memo and one display state per Herdr tab.
package memo

import (
	"bytes"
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

// Key identifies the memo of one tab in one Herdr instance (the default session or a named session).
// Tab and workspace ids repeat across instances, so the instance is part of the key.
type Key struct {
	Instance    string
	WorkspaceID string
	TabID       string
}

// KeyFor builds the key of a tab id such as "w1:t3".
func KeyFor(instance, tabID string) (Key, error) {
	ws, _, ok := strings.Cut(tabID, ":")
	if !ok || ws == "" || !validID(tabID) || !validID(instance) {
		return Key{}, fmt.Errorf("invalid tab id %q", tabID)
	}
	return Key{Instance: instance, WorkspaceID: ws, TabID: tabID}, nil
}

// Herdr ids are short ASCII words joined by ':'; anything else must not reach a file name.
func validID(id string) bool {
	if id == "" || id == "." || id == ".." {
		return false
	}
	for _, r := range id {
		ok := r == ':' || r == '-' || r == '_' || r == '.' || r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z'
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

// TabState is what a tab remembers about its memo pane, apart from the memo text.
type TabState struct {
	// Visible is the user's choice to keep the memo pane open in this tab; it survives restarts.
	Visible bool `json:"visible"`
	// Cols is the remembered inner width of the memo pane; 0 means the default.
	Cols int `json:"cols,omitempty"`
	// PaneID is the memo pane last opened in this tab. After a restart it may point at a leftover shell.
	PaneID string `json:"pane_id,omitempty"`
	// ReturnPane is the pane to focus again when editing ends.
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

// Load returns the memo body without its front matter; a missing memo is an empty body.
func (s Store) Load(k Key) (string, error) {
	data, err := os.ReadFile(s.MemoPath(k))
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	_, body := splitFrontMatter(data)
	return body, nil
}

// Save replaces the memo body, keeping the creation time recorded in the front matter.
func (s Store) Save(k Key, body string) error {
	return s.withLock(k, func() error { return s.saveLocked(k, body) })
}

// Append adds text as new lines at the end of the memo.
func (s Store) Append(k Key, text string) error {
	return s.withLock(k, func() error {
		body, err := s.Load(k)
		if err != nil {
			return err
		}
		if body != "" && !strings.HasSuffix(body, "\n") {
			body += "\n"
		}
		body += strings.TrimRight(text, "\n") + "\n"
		return s.saveLocked(k, body)
	})
}

// Delete removes the memo and the tab state of one tab.
func (s Store) Delete(k Key) error {
	return s.withLock(k, func() error {
		return errors.Join(removeIfExists(s.MemoPath(k)), removeIfExists(s.statePath(k)))
	})
}

// Keys lists the tabs of one instance that have a memo or a tab state.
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

// Instances lists the instances that have any memo or tab state.
func (s Store) Instances() ([]string, error) {
	seen := map[string]bool{}
	for _, dir := range []string{"memos", "tabs"} {
		entries, err := os.ReadDir(filepath.Join(s.Root, dir))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		for _, e := range entries {
			if !e.IsDir() || !validID(e.Name()) {
				continue
			}
			if keys, err := s.Keys(e.Name()); err == nil && len(keys) > 0 {
				seen[e.Name()] = true
			}
		}
	}
	names := make([]string, 0, len(seen))
	for n := range seen {
		names = append(names, n)
	}
	sort.Strings(names)
	return names, nil
}

// LoadState returns the tab state; a missing or unreadable state is the zero state.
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
	return s.withLock(k, func() error {
		st := s.LoadState(k)
		change(&st)
		data, err := json.Marshal(st)
		if err != nil {
			return err
		}
		return writeAtomic(s.statePath(k), append(data, '\n'))
	})
}

// MarkServerStart records when the Herdr server of an instance started.
func (s Store) MarkServerStart(instance string, t time.Time) error {
	k := Key{Instance: instance}
	return s.withLock(k, func() error {
		return writeAtomic(s.startPath(instance), []byte(t.Format(time.RFC3339Nano)+"\n"))
	})
}

// ServerStart returns the time MarkServerStart recorded; ok is false when there is none.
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

// WrittenBefore reports whether the memo and the tab state of k, where they exist, last changed before t.
func (s Store) WrittenBefore(k Key, t time.Time) bool {
	for _, path := range []string{s.MemoPath(k), s.statePath(k)} {
		if info, err := os.Stat(path); err == nil && !info.ModTime().Before(t) {
			return false
		}
	}
	return true
}

// ModTime reports when the memo file last changed; the zero time means there is no memo.
func (s Store) ModTime(k Key) time.Time {
	info, err := os.Stat(s.MemoPath(k))
	if err != nil {
		return time.Time{}
	}
	return info.ModTime()
}

// RemoveStaleTemps deletes temporary files left by a writer that died before renaming them.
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

func (s Store) saveLocked(k Key, body string) error {
	created := s.now()
	if data, err := os.ReadFile(s.MemoPath(k)); err == nil {
		if fm, _ := splitFrontMatter(data); !fm.Created.IsZero() {
			created = fm.Created
		}
	}
	fm := frontMatter{Instance: k.Instance, WorkspaceID: k.WorkspaceID, TabID: k.TabID, Created: created}
	return writeAtomic(s.MemoPath(k), append(fm.render(), body...))
}

// withLock serializes writers of the same instance (memo pane, CLI, hooks).
func (s Store) withLock(k Key, fn func() error) error {
	return lockFile(filepath.Join(s.Root, "memos", k.Instance, ".lock"), fn)
}

// OneAtATime runs fn while no other caller of OneAtATime for the instance runs. It is a separate lock
// from the one around writes, so fn may save memos and tab states.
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

// writeAtomic leaves either the old or the new content at path, even if the process dies midway.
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

// ensureDir creates every missing directory as 0700 and tightens existing ones under the root.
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

type frontMatter struct {
	Instance, WorkspaceID, TabID string
	Created                      time.Time
}

func (fm frontMatter) render() []byte {
	return fmt.Appendf(nil, "---\nherdr_memo: 1\ninstance: %s\nworkspace_id: %s\ntab_id: %q\ncreated: %s\n---\n",
		fm.Instance, fm.WorkspaceID, fm.TabID, fm.Created.Format(time.RFC3339))
}

// splitFrontMatter separates the leading front matter; text without a closed front matter is all body.
func splitFrontMatter(data []byte) (frontMatter, string) {
	var fm frontMatter
	if !bytes.HasPrefix(data, []byte("---\n")) {
		return fm, string(data)
	}
	head, body, ok := bytes.Cut(data[4:], []byte("\n---\n"))
	if !ok {
		return fm, string(data)
	}
	for _, line := range strings.Split(string(head), "\n") {
		name, value, _ := strings.Cut(line, ":")
		value = strings.Trim(strings.TrimSpace(value), `"`)
		switch strings.TrimSpace(name) {
		case "instance":
			fm.Instance = value
		case "workspace_id":
			fm.WorkspaceID = value
		case "tab_id":
			fm.TabID = value
		case "created":
			fm.Created, _ = time.Parse(time.RFC3339, value)
		}
	}
	return fm, string(body)
}
