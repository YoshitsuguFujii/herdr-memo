package dock

import (
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"herdr-memo/internal/memo"
)

type Event struct {
	Event string `json:"event"`
	Data  struct {
		TabID       string `json:"tab_id"`
		WorkspaceID string `json:"workspace_id"`
		Tab         struct {
			TabID string `json:"tab_id"`
		} `json:"tab"`
		Workspace struct {
			WorkspaceID string `json:"workspace_id"`
		} `json:"workspace"`
	} `json:"data"`
}

// HandleEvent forgets the memo of a closed tab or workspace. For a created tab or workspace it forgets
// memos left under the same id before this server started: Herdr reuses the ids of closed tabs after
// a restart, and a memo of a closed tab whose close went unnoticed must not appear in the new tab.
// Memos written after the start belong to the new tab already (the hook runs a moment after creation).
func (c Controller) HandleEvent(instance, name, eventJSON string) error {
	var ev Event
	if err := json.Unmarshal([]byte(eventJSON), &ev); err != nil {
		return fmt.Errorf("%s: unreadable event: %w", name, err)
	}
	// Inside the lock commands run in, so a command's last state write cannot bring back what this deletes.
	return c.Store.OneAtATime(instance, func() error { return c.handle(instance, name, ev) })
}

func (c Controller) handle(instance, name string, ev Event) error {
	switch name {
	case "tab.closed":
		return c.forget(instance, func(k memo.Key) bool { return k.TabID == ev.Data.TabID })
	case "workspace.closed":
		return c.forget(instance, func(k memo.Key) bool { return k.WorkspaceID == ev.Data.WorkspaceID })
	case "tab.created":
		return c.forgetStale(instance, func(k memo.Key) bool { return k.TabID == ev.Data.Tab.TabID })
	case "workspace.created":
		return c.forgetStale(instance, func(k memo.Key) bool { return k.WorkspaceID == ev.Data.Workspace.WorkspaceID })
	}
	return fmt.Errorf("unknown event %q", name)
}

func (c Controller) forget(instance string, match func(memo.Key) bool) error {
	keys, err := c.Store.Keys(instance)
	if err != nil {
		return err
	}
	var errs []error
	for _, k := range keys {
		if match(k) {
			errs = append(errs, c.Store.Delete(k))
		}
	}
	return errors.Join(errs...)
}

// forgetStale needs the start time the startup hook recorded; without it nothing is old enough to forget.
func (c Controller) forgetStale(instance string, match func(memo.Key) bool) error {
	started, ok := c.Store.ServerStart(instance)
	if !ok {
		return nil
	}
	return c.forget(instance, func(k memo.Key) bool { return match(k) && c.Store.WrittenBefore(k, started) })
}

// Startup runs once after Herdr restores its session.
//
// Herdr answers API requests only after the restore, so a tab list it returns is the restored one.
// When the list cannot be read, nothing is deleted: a failed request does not mean the tabs are gone.
func (c Controller) Startup(instance string, started time.Time) error {
	return c.Store.OneAtATime(instance, func() error { return c.startup(instance, started) })
}

func (c Controller) startup(instance string, started time.Time) error {
	if err := c.Store.MarkServerStart(instance, started); err != nil {
		return err
	}
	tabs, err := c.Client.TabIDs()
	if err != nil {
		return fmt.Errorf("tab list unavailable, keeping every memo: %w", err)
	}
	keys, err := c.Store.Keys(instance)
	if err != nil {
		return err
	}
	live := map[string]bool{}
	for _, t := range tabs {
		live[t] = true
	}
	var errs []error
	for _, k := range keys {
		if !live[k.TabID] {
			errs = append(errs, c.Store.Delete(k))
			continue
		}
		if c.Store.LoadState(k).PaneID != "" {
			errs = append(errs, c.run(Restore, k, ""))
		}
	}
	c.Store.RemoveStaleTemps(instance, time.Minute)
	return errors.Join(errs...)
}
