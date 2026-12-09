package herdr

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"time"
)

// Client sends one newline-delimited JSON request per connection to the Herdr socket.
type Client struct {
	SocketPath string
	Timeout    time.Duration
}

// APIError is an error answer from Herdr. Any other error means the answer never arrived.
type APIError struct {
	Method  string
	Code    string
	Message string
}

func (e *APIError) Error() string { return fmt.Sprintf("%s: %s (%s)", e.Method, e.Message, e.Code) }

// IsCode reports whether err is an answer from Herdr with the given error code.
func IsCode(err error, code string) bool {
	var apiErr *APIError
	return errors.As(err, &apiErr) && apiErr.Code == code
}

func (c Client) call(method string, params any, result any) error {
	timeout := c.Timeout
	if timeout == 0 {
		timeout = 3 * time.Second
	}
	if params == nil {
		params = struct{}{}
	}
	req, err := json.Marshal(map[string]any{"id": "herdr-memo", "method": method, "params": params})
	if err != nil {
		return err
	}
	// Write right after connecting: Herdr waits 100ms before reading again when the request
	// has not arrived at its first read.
	conn, err := net.DialTimeout("unix", c.SocketPath, timeout)
	if err != nil {
		return fmt.Errorf("%s: %w", method, err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(timeout))
	if _, err := conn.Write(append(req, '\n')); err != nil {
		return fmt.Errorf("%s: %w", method, err)
	}
	line, err := bufio.NewReader(conn).ReadBytes('\n')
	if err != nil {
		return fmt.Errorf("%s: %w", method, err)
	}
	var resp struct {
		Result json.RawMessage `json:"result"`
		Error  *struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(line, &resp); err != nil {
		return fmt.Errorf("%s: unreadable answer: %w", method, err)
	}
	if resp.Error != nil {
		return &APIError{Method: method, Code: resp.Error.Code, Message: resp.Error.Message}
	}
	if resp.Result == nil {
		return fmt.Errorf("%s: answer without result", method)
	}
	if result == nil {
		return nil
	}
	if err := json.Unmarshal(resp.Result, result); err != nil {
		return fmt.Errorf("%s: unreadable result: %w", method, err)
	}
	return nil
}

// Pane is the part of a pane description that herdr-memo uses.
type Pane struct {
	PaneID      string `json:"pane_id"`
	TabID       string `json:"tab_id"`
	WorkspaceID string `json:"workspace_id"`
	Label       string `json:"label"`
	Focused     bool   `json:"focused"`
}

// Pane returns the pane, or found=false when Herdr answers that it does not exist.
func (c Client) Pane(paneID string) (pane Pane, found bool, err error) {
	var r struct {
		Pane Pane `json:"pane"`
	}
	err = c.call("pane.get", map[string]string{"pane_id": paneID}, &r)
	if IsCode(err, "pane_not_found") {
		return Pane{}, false, nil
	}
	return r.Pane, err == nil, err
}

// Rect is a cell rectangle; widths include pane borders.
type Rect struct {
	X      int `json:"x"`
	Y      int `json:"y"`
	Width  int `json:"width"`
	Height int `json:"height"`
}

// Layout is one tab's tiling: its area, its panes and the splits between them.
type Layout struct {
	Area  Rect `json:"area"`
	Panes []struct {
		PaneID string `json:"pane_id"`
		Rect   Rect   `json:"rect"`
	} `json:"panes"`
	Splits []Split `json:"splits"`
}

// Split is one node of the split tree. Its ratio is the share of the first (left or top) child.
type Split struct {
	ID        string  `json:"id"`
	Direction string  `json:"direction"`
	Ratio     float64 `json:"ratio"`
	Rect      Rect    `json:"rect"`
}

// Layout returns the layout of the tab that holds the pane.
func (c Client) Layout(paneID string) (Layout, error) {
	var r struct {
		Layout Layout `json:"layout"`
	}
	err := c.call("pane.layout", map[string]string{"pane_id": paneID}, &r)
	return r.Layout, err
}

// SetSplitRatio sets the ratio of the split at path in the tab that holds the pane.
func (c Client) SetSplitRatio(paneID string, path []bool, ratio float64) error {
	return c.call("layout.set_split_ratio", map[string]any{"pane_id": paneID, "path": path, "ratio": ratio}, nil)
}

// ForegroundArgv returns the argv of each foreground process of the pane.
func (c Client) ForegroundArgv(paneID string) ([][]string, error) {
	var r struct {
		ProcessInfo struct {
			Foreground []struct {
				Argv []string `json:"argv"`
			} `json:"foreground_processes"`
		} `json:"process_info"`
	}
	if err := c.call("pane.process_info", map[string]string{"pane_id": paneID}, &r); err != nil {
		return nil, err
	}
	argvs := make([][]string, len(r.ProcessInfo.Foreground))
	for i, p := range r.ProcessInfo.Foreground {
		argvs[i] = p.Argv
	}
	return argvs, nil
}

// PaneOpen describes a plugin pane to open: a split next to TargetPane, or a popup.
type PaneOpen struct {
	PluginID   string `json:"plugin_id"`
	Entrypoint string `json:"entrypoint"`
	Placement  string `json:"placement"`
	TargetPane string `json:"target_pane_id,omitempty"`
	Direction  string `json:"direction,omitempty"`
	Width      any    `json:"width,omitempty"`
	Height     any    `json:"height,omitempty"`
	Focus      bool   `json:"focus"`
}

// OpenPluginPane opens the pane and returns its id; popups have no pane id.
func (c Client) OpenPluginPane(p PaneOpen) (string, error) {
	var r struct {
		PluginPane struct {
			Pane struct {
				PaneID string `json:"pane_id"`
			} `json:"pane"`
		} `json:"plugin_pane"`
	}
	err := c.call("plugin.pane.open", p, &r)
	return r.PluginPane.Pane.PaneID, err
}

func (c Client) ClosePluginPane(paneID string) error {
	return c.call("plugin.pane.close", map[string]string{"pane_id": paneID}, nil)
}

func (c Client) ClosePane(paneID string) error {
	return c.call("pane.close", map[string]string{"pane_id": paneID}, nil)
}

func (c Client) FocusPluginPane(paneID string) error {
	return c.call("plugin.pane.focus", map[string]string{"pane_id": paneID}, nil)
}

func (c Client) FocusPane(paneID string) error {
	return c.call("pane.focus", map[string]string{"pane_id": paneID}, nil)
}

// Panes lists the panes of one workspace.
func (c Client) Panes(workspaceID string) ([]Pane, error) {
	var r struct {
		Panes []Pane `json:"panes"`
	}
	err := c.call("pane.list", map[string]string{"workspace_id": workspaceID}, &r)
	return r.Panes, err
}

// FocusDirection moves the keyboard from the pane to its neighbor in the direction.
func (c Client) FocusDirection(paneID, direction string) error {
	return c.call("pane.focus_direction", map[string]string{"pane_id": paneID, "direction": direction}, nil)
}

// TabIDs lists every tab of the server. An error means the list is unknown, not empty.
func (c Client) TabIDs() ([]string, error) {
	var r struct {
		Tabs []struct {
			TabID string `json:"tab_id"`
		} `json:"tabs"`
	}
	if err := c.call("tab.list", nil, &r); err != nil {
		return nil, err
	}
	ids := make([]string, len(r.Tabs))
	for i, t := range r.Tabs {
		ids[i] = t.TabID
	}
	return ids, nil
}
