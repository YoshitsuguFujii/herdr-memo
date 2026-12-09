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

// A created tab or workspace forgets memos left under its id before this server started: Herdr reuses
// the ids of closed tabs after a restart, and a memo of a closed tab whose close went unnoticed must not
// appear in the new tab. Memos written after the start belong to the new tab already (the hook runs a
// moment after creation).
func (c Controller) HandleEvent(instance, name, eventJSON string) error {
	var ev Event
	if err := json.Unmarshal([]byte(eventJSON), &ev); err != nil {
		return fmt.Errorf("%s: unreadable event: %w", name, err)
	}
	var id string
	var byTab, created bool
	switch name {
	case "tab.closed":
		id, byTab = ev.Data.TabID, true
	case "workspace.closed":
		id = ev.Data.WorkspaceID
	case "tab.created":
		id, byTab, created = ev.Data.Tab.TabID, true, true
	case "workspace.created":
		id, created = ev.Data.Workspace.WorkspaceID, true
	default:
		return fmt.Errorf("unknown event %q", name)
	}
	if id == "" {
		return fmt.Errorf("%s: event without an id", name)
	}
	match := func(k memo.Key) bool { return byTab && k.TabID == id || !byTab && k.WorkspaceID == id }
	// Inside the lock commands run in, so a command's last state write cannot bring back what this deletes.
	return c.Store.OneAtATime(instance, func() error {
		if created {
			return c.forgetStale(instance, match)
		}
		return c.forget(instance, match)
	})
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
