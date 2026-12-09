package ui

import (
	"errors"
	"sync"

	"herdr-memo/internal/memo"
)

// saver reads and writes the memo off the screen's goroutine, so a slow disk never delays typing.
// Only the newest text is written; text replaced before it was written is skipped.
//
// The memo can change from outside (append, clear, another editor) at any moment. A write merges such a
// change into the typed text under the store lock, so one write saves both. The screen takes in what
// was written through News and Take.
type saver struct {
	store memo.Store
	key   memo.Key
	wake  chan struct{}
	news  chan struct{}

	writing sync.Mutex
	mu      sync.Mutex
	pending *string
	// base is the screen text the memo on disk grew from.
	base string
	// adopted counts the memos the screen took in; a write that started before one leaves base alone.
	adopted int
	update  *update
	failed  error
}

// update is news for the screen: the memo now holds to, grown from the screen text from, or the
// memo is gone (to is nil). notice is for the bottom row.
type update struct {
	from   string
	to     *string
	notice string
}

var errDeleted = errors.New("memo deleted")

func newSaver(store memo.Store, key memo.Key, loaded string) *saver {
	return &saver{store: store, key: key, base: loaded, wake: make(chan struct{}, 1), news: make(chan struct{}, 1)}
}

// run writes, retries and looks for outside changes whenever woken, until the process ends.
func (s *saver) run() {
	for range s.wake {
		s.Flush()
	}
}

func (s *saver) Save(text string) {
	s.mu.Lock()
	s.pending = &text
	s.mu.Unlock()
	s.poke(s.wake)
}

// Poll retries a failed write, or looks for an outside change when nothing is waiting to be written.
func (s *saver) Poll() { s.poke(s.wake) }

// Flush writes the newest text. With nothing to write it looks for an outside change instead, and
// writes nothing, so closing a pane whose memo was just deleted does not write it back.
func (s *saver) Flush() {
	s.writing.Lock()
	defer s.writing.Unlock()
	s.mu.Lock()
	text, base, adopted := s.pending, s.base, s.adopted
	s.mu.Unlock()
	if text == nil {
		s.look(base, adopted)
		return
	}
	var wrote, notice string
	err := s.store.Update(s.key, func(cur string, exists bool) (string, error) {
		if !exists && base != "" {
			return "", errDeleted
		}
		wrote = *text
		if cur != base {
			wrote, notice = merge(base, *text, cur)
		}
		return wrote, nil
	})
	s.mu.Lock()
	defer s.mu.Unlock()
	hadFailed := s.failed != nil
	s.failed = nil
	if err != nil && !errors.Is(err, errDeleted) {
		s.failed = err
		s.poke(s.news)
		return
	}
	if s.pending == text {
		s.pending = nil
	}
	switch {
	case s.adopted != adopted:
		// The screen took in a memo while this was written; base follows that memo already.
	case errors.Is(err, errDeleted):
		// The tab was closed or the memo purged. The text stays on screen; the next key saves it anew.
		s.base = ""
		s.update = &update{from: *text, notice: "Deleted outside; typing saves it again"}
	case wrote != *text || notice != "":
		s.base = *text
		s.update = &update{from: *text, to: &wrote, notice: notice}
	default:
		s.base = *text
		if !hadFailed {
			return
		}
	}
	s.poke(s.news)
}

func (s *saver) look(base string, adopted int) {
	body, err := s.store.Load(s.key)
	if err != nil || body == base {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.pending != nil || s.adopted != adopted {
		return
	}
	s.update = &update{from: base, to: &body}
	s.poke(s.news)
}

// Take returns the newest update, once.
func (s *saver) Take() (update, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	u := s.update
	s.update = nil
	if u == nil {
		return update{}, false
	}
	return *u, true
}

// Adopt records that the screen, which showed from, now shows the memo to.
func (s *saver) Adopt(from, to string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.pending != nil && *s.pending == from {
		s.pending = nil
	}
	s.base = to
	s.adopted++
}

func (s *saver) Failed() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.failed
}

func (s *saver) News() <-chan struct{} { return s.news }

func (s *saver) poke(ch chan struct{}) {
	select {
	case ch <- struct{}{}:
	default:
	}
}
