package dock

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"herdr-memo/internal/herdr"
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
func (c Controller) HandleEvent(instance, name, eventJSON, contextTab string) error {
	var ev Event
	if err := json.Unmarshal([]byte(eventJSON), &ev); err != nil {
		return fmt.Errorf("%s: unreadable event: %w", name, err)
	}
	var id string
	var byTab, created bool
	switch name {
	case "pane.closed", "pane.exited":
		if ev.Data.WorkspaceID == "" {
			return fmt.Errorf("%s: event without an id", name)
		}
		return c.handlePaneGone(instance, name, ev.Data.WorkspaceID, contextTab)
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

// A tab that ends with its last pane gets no tab.closed, so the tabs Herdr still lists decide which
// memos go.
func (c Controller) handlePaneGone(instance, name, workspaceID, contextTab string) error {
	var onlyMemoErr error
	switch {
	case name == "pane.closed":
		onlyMemoErr = c.handleOnlyMemoLeft(workspaceID, "")
	// Herdr runs the pane.exited hook with the context of the exited pane's tab. Without it, the tab the
	// user is in may have been left with only its memo pane long before.
	case contextTab != "":
		onlyMemoErr = c.handleOnlyMemoLeft(workspaceID, contextTab)
	}
	forgetErr := c.Store.OneAtATime(instance, func() error {
		keys, tabs, err := c.memosAndTabs(instance)
		if err != nil {
			return err
		}
		_, closed := splitByListedTab(keys, tabs)
		return c.deleteAll(closed)
	})
	return errors.Join(onlyMemoErr, forgetErr)
}

// A tab elsewhere may have been left with only its memo pane long before. pane.closed comes after the pane
// is gone and does not say its tab, so paneTab is "" for it.
//
// The workspace is gone when its last pane closed, and the memo pane can close before its processes are
// asked for. Neither leaves a tab with only the memo pane.
func (c Controller) handleOnlyMemoLeft(workspaceID, paneTab string) error {
	panes, err := c.Client.Panes(workspaceID)
	if herdr.IsCode(err, "workspace_not_found") {
		return nil
	}
	if err != nil {
		return err
	}
	i := slices.IndexFunc(panes, func(p herdr.Pane) bool { return p.Focused })
	if i < 0 || slices.ContainsFunc(panes, func(p herdr.Pane) bool { return p.TabID == panes[i].TabID && p.PaneID != panes[i].PaneID }) {
		return nil
	}
	only := panes[i]
	if only.Label != PaneTitle || paneTab != "" && only.TabID != paneTab {
		return nil
	}
	foreground, err := c.foreground(only.PaneID)
	if herdr.IsCode(err, "pane_not_found") {
		return nil
	}
	if err != nil {
		return err
	}
	switch {
	case !slices.ContainsFunc(foreground.Argvs, runsMemo):
	case c.CloseTabWhenOnlyMemoLeft:
		return c.Client.CloseTab(only.TabID)
	default:
		c.tellOnlyMemoLeft()
	}
	return nil
}

func (c Controller) forget(instance string, match func(memo.Key) bool) error {
	keys, err := c.Store.Keys(instance)
	if err != nil {
		return err
	}
	return c.deleteAll(slices.DeleteFunc(keys, func(k memo.Key) bool { return !match(k) }))
}

func (c Controller) forgetStale(instance string, match func(memo.Key) bool) error {
	started, err := c.Client.ServerStarted()
	if err != nil {
		return nil
	}
	return c.forget(instance, func(k memo.Key) bool { return match(k) && c.Store.WrittenBefore(k, started) })
}

// Startup runs once after Herdr restores its session.
//
// Herdr answers API requests only after the restore, so a tab list it returns is the restored one.
func (c Controller) Startup(instance string) error {
	return c.Store.OneAtATime(instance, func() error { return c.startup(instance) })
}

func (c Controller) startup(instance string) error {
	keys, tabs, err := c.memosAndTabs(instance)
	if err != nil {
		return err
	}
	// A Herdr started by a client has a tab before plugins run, so no tabs is not every tab closed.
	if len(tabs) == 0 {
		return errors.New("tab.list answered no tabs, keeping every memo")
	}
	open, closed := splitByListedTab(keys, tabs)
	errs := []error{c.deleteAll(closed)}
	for _, k := range open {
		if c.Store.LoadState(k).PaneID != "" {
			errs = append(errs, c.run(Restore, k, ""))
		}
	}
	c.Store.RemoveStaleTemps(instance, time.Minute)
	return errors.Join(errs...)
}

// The memos are listed before the tabs: a tab made in between, with a memo written for it, would
// otherwise count as closed.
//
// A failed request does not mean the tabs are gone.
func (c Controller) memosAndTabs(instance string) ([]memo.Key, []string, error) {
	keys, err := c.Store.Keys(instance)
	if err != nil {
		return nil, nil, err
	}
	tabs, err := c.Client.TabIDs()
	if err != nil {
		return nil, nil, fmt.Errorf("tab list unavailable, keeping every memo: %w", err)
	}
	return keys, tabs, nil
}

func splitByListedTab(keys []memo.Key, tabs []string) (open, closed []memo.Key) {
	for _, k := range keys {
		if slices.Contains(tabs, k.TabID) {
			open = append(open, k)
		} else {
			closed = append(closed, k)
		}
	}
	return open, closed
}

func (c Controller) deleteAll(keys []memo.Key) error {
	var errs []error
	for _, k := range keys {
		errs = append(errs, c.Store.Delete(k))
	}
	return errors.Join(errs...)
}
