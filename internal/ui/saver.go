package ui

import (
	"sync"

	"herdr-memo/internal/memo"
)

// saver writes the memo off the screen's goroutine, so a slow disk never delays typing.
// Only the newest text is written; text replaced before it was written is skipped.
type saver struct {
	store memo.Store
	key   memo.Key

	mu      sync.Mutex
	pending *string
	// onDisk is the text last read from or written to the file.
	onDisk  string
	wake    chan struct{}
	writing sync.Mutex
}

func newSaver(store memo.Store, key memo.Key, loaded string) *saver {
	s := &saver{store: store, key: key, onDisk: loaded, wake: make(chan struct{}, 1)}
	go func() {
		for range s.wake {
			s.Flush()
		}
	}()
	return s
}

// Save queues text to be written.
func (s *saver) Save(text string) {
	s.mu.Lock()
	s.pending = &text
	s.mu.Unlock()
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

// Flush writes the queued text now. It does nothing when nothing is queued, so closing a pane
// whose memo was just deleted does not write it back.
func (s *saver) Flush() {
	s.writing.Lock()
	defer s.writing.Unlock()
	s.mu.Lock()
	text := s.pending
	s.pending = nil
	s.mu.Unlock()
	if text == nil {
		return
	}
	if err := s.store.Save(s.key, *text); err == nil {
		s.mu.Lock()
		s.onDisk = *text
		s.mu.Unlock()
	}
}

// Changed returns the file's text when something other than this screen changed it.
func (s *saver) Changed() (string, bool) {
	s.writing.Lock()
	defer s.writing.Unlock()
	s.mu.Lock()
	busy := s.pending != nil
	known := s.onDisk
	s.mu.Unlock()
	if busy {
		return "", false
	}
	body, err := s.store.Load(s.key)
	if err != nil || body == known {
		return "", false
	}
	s.mu.Lock()
	s.onDisk = body
	s.mu.Unlock()
	return body, true
}
