package ui

import (
	"errors"
	"sync"

	"herdr-memo/internal/memo"
)

// saver writes the memo off the screen's goroutine, so a slow disk never delays typing.
// Only the newest text is written; text replaced before it was written is skipped.
//
// A write goes through only while the file still holds base, the text the screen's text grew from.
// When someone else (append, clear, another editor) changed the file first, the typed text is held
// back and the change is reported through News, for the screen to merge on its own goroutine.
type saver struct {
	store memo.Store
	key   memo.Key
	wake  chan struct{}
	news  chan struct{}

	writing sync.Mutex
	mu      sync.Mutex
	pending *string
	base    string
	outside *string
	deleted bool
	failed  error
}

func newSaver(store memo.Store, key memo.Key, loaded string) *saver {
	s := &saver{store: store, key: key, base: loaded, wake: make(chan struct{}, 1), news: make(chan struct{}, 1)}
	go func() {
		for range s.wake {
			s.Flush()
		}
	}()
	return s
}

func (s *saver) Save(text string) {
	s.mu.Lock()
	s.pending = &text
	s.mu.Unlock()
	s.poke(s.wake)
}

// Retry writes again text whose last write failed.
func (s *saver) Retry() {
	s.mu.Lock()
	again := s.failed != nil && s.pending != nil
	s.mu.Unlock()
	if again {
		s.poke(s.wake)
	}
}

// With nothing queued nothing is written, so closing a pane whose memo was just deleted does not
// write it back.
func (s *saver) Flush() {
	s.writing.Lock()
	defer s.writing.Unlock()
	s.mu.Lock()
	text, base, held := s.pending, s.base, s.outside != nil
	s.mu.Unlock()
	if text == nil || held {
		return
	}
	now, gone, err := s.store.Replace(s.key, base, *text)
	s.mu.Lock()
	defer s.mu.Unlock()
	hadFailed := s.failed != nil
	s.failed = nil
	switch {
	case err == nil:
		s.base = *text
		if s.pending == text {
			s.pending = nil
		}
		if !hadFailed {
			return
		}
	case gone:
		// The tab was closed or the memo purged. The text stays on screen; the next key saves it anew.
		s.base, s.pending, s.deleted = "", nil, true
	case errors.Is(err, memo.ErrChanged):
		s.outside = &now
	default:
		s.failed = err
	}
	s.poke(s.news)
}

// Outside returns the change someone else made to the memo while text was waiting to be written.
func (s *saver) Outside() (base, theirs string, ok bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.outside == nil {
		return "", "", false
	}
	return s.base, *s.outside, true
}

// Resolve queues merged, which already holds the outside change theirs.
func (s *saver) Resolve(theirs, merged string) {
	s.mu.Lock()
	s.base, s.outside, s.pending = theirs, nil, &merged
	s.mu.Unlock()
	s.poke(s.wake)
}

// Deleted reports, once, that the memo file was deleted while text was waiting to be written.
func (s *saver) Deleted() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	deleted := s.deleted
	s.deleted = false
	return deleted
}

func (s *saver) Failed() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.failed
}

// Reload returns the memo when it changed on disk and nothing typed is waiting to be written.
func (s *saver) Reload() (string, bool) {
	s.writing.Lock()
	defer s.writing.Unlock()
	s.mu.Lock()
	busy := s.pending != nil || s.outside != nil
	known := s.base
	s.mu.Unlock()
	if busy {
		return "", false
	}
	body, err := s.store.Load(s.key)
	if err != nil || body == known {
		return "", false
	}
	s.mu.Lock()
	s.base = body
	s.mu.Unlock()
	return body, true
}

func (s *saver) News() <-chan struct{} { return s.news }

func (s *saver) poke(ch chan struct{}) {
	select {
	case ch <- struct{}{}:
	default:
	}
}
