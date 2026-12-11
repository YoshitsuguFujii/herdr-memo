package herdr

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"time"
)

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

// Refused reports whether Herdr answered with an error. A request without an answer may have been
// carried out.
func Refused(err error) bool {
	var apiErr *APIError
	return errors.As(err, &apiErr)
}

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

type Pane struct {
	PaneID      string `json:"pane_id"`
	TabID       string `json:"tab_id"`
	WorkspaceID string `json:"workspace_id"`
	Label       string `json:"label"`
	Focused     bool   `json:"focused"`
}

// ServerStarted is when the server started: it creates its socket then and never writes to it after.
func (c Client) ServerStarted() (time.Time, error) {
	info, err := os.Stat(c.SocketPath)
	if err != nil {
		return time.Time{}, err
	}
	return info.ModTime(), nil
}

// Passed on, a pane without its tab id would read to a caller as a pane Herdr does not know.
func (c Client) Pane(paneID string) (pane Pane, found bool, err error) {
	var r struct {
		Pane *Pane `json:"pane"`
	}
	err = c.call("pane.get", map[string]string{"pane_id": paneID}, &r)
	if IsCode(err, "pane_not_found") {
		return Pane{}, false, nil
	}
	if err != nil {
		return Pane{}, false, err
	}
	if r.Pane == nil || r.Pane.PaneID == "" || r.Pane.TabID == "" {
		return Pane{}, false, errors.New("pane.get answered without the pane's id or tab id")
	}
	return *r.Pane, true, nil
}

// Rect is a cell rectangle; widths include pane borders.
type Rect struct {
	X      int `json:"x"`
	Y      int `json:"y"`
	Width  int `json:"width"`
	Height int `json:"height"`
}

type Layout struct {
	Area  Rect `json:"area"`
	Panes []struct {
		PaneID string `json:"pane_id"`
		Rect   Rect   `json:"rect"`
	} `json:"panes"`
	Splits []Split `json:"splits"`
}

type Split struct {
	ID        string `json:"id"`
	Direction string `json:"direction"`
	// Ratio is the share of the first (left or top) child.
	Ratio float64 `json:"ratio"`
	Rect  Rect    `json:"rect"`
}

func (l Layout) PaneRect(paneID string) (Rect, bool) {
	for _, p := range l.Panes {
		if p.PaneID == paneID {
			return p.Rect, true
		}
	}
	return Rect{}, false
}

// Passed on, an incomplete layout would leave a caller no room or no pane to open beside, and it would
// open a popup where the memo pane fits.
func (c Client) Layout(paneID string) (Layout, error) {
	var r struct {
		Layout *Layout `json:"layout"`
	}
	if err := c.call("pane.layout", map[string]string{"pane_id": paneID}, &r); err != nil {
		return Layout{}, err
	}
	if r.Layout == nil || r.Layout.Area.Width == 0 {
		return Layout{}, errors.New("pane.layout answered without the screen's width")
	}
	if _, found := r.Layout.PaneRect(paneID); !found {
		return Layout{}, errors.New("pane.layout answered without the pane asked about")
	}
	return *r.Layout, nil
}

func (c Client) SetSplitRatio(paneID string, path []bool, ratio float64) error {
	return c.call("layout.set_split_ratio", map[string]any{"pane_id": paneID, "path": path, "ratio": ratio}, nil)
}

// Foreground is what has a pane's terminal.
type Foreground struct {
	// Argvs are the foreground processes' argv; a process without its argv comes back with an empty one.
	Argvs [][]string
	// Own is set when the pane's own process has the terminal: its shell, or a plugin pane's command,
	// rather than a program started from the shell.
	Own bool
}

// Passed on, an answer that names no process would make a caller close a pane whose processes it does
// not recognize, and one without the process group would make a program the user started look like
// the shell.
func (c Client) Foreground(paneID string) (Foreground, error) {
	var r struct {
		ProcessInfo struct {
			ShellPID   int `json:"shell_pid"`
			Group      int `json:"foreground_process_group_id"`
			Foreground []struct {
				Argv []string `json:"argv"`
			} `json:"foreground_processes"`
		} `json:"process_info"`
	}
	if err := c.call("pane.process_info", map[string]string{"pane_id": paneID}, &r); err != nil {
		return Foreground{}, err
	}
	info := r.ProcessInfo
	if len(info.Foreground) == 0 {
		return Foreground{}, errors.New("pane.process_info answered no foreground process")
	}
	if info.ShellPID == 0 || info.Group == 0 {
		return Foreground{}, errors.New("pane.process_info answered without the pane's process or the foreground process group")
	}
	fg := Foreground{Argvs: make([][]string, len(info.Foreground)), Own: info.Group == info.ShellPID}
	for i, p := range info.Foreground {
		fg.Argvs[i] = p.Argv
	}
	return fg, nil
}

type PaneOpen struct {
	PluginID   string            `json:"plugin_id"`
	Entrypoint string            `json:"entrypoint"`
	Placement  string            `json:"placement"`
	TargetPane string            `json:"target_pane_id,omitempty"`
	Direction  string            `json:"direction,omitempty"`
	Width      any               `json:"width,omitempty"`
	Height     any               `json:"height,omitempty"`
	Focus      bool              `json:"focus"`
	Env        map[string]string `json:"env,omitempty"`
}

// Popups have no pane id. Passed on, a split without its id would go unrecorded, and a caller would open
// a second one.
func (c Client) OpenPluginPane(p PaneOpen) (string, error) {
	var r struct {
		PluginPane struct {
			Pane struct {
				PaneID string `json:"pane_id"`
			} `json:"pane"`
		} `json:"plugin_pane"`
	}
	if err := c.call("plugin.pane.open", p, &r); err != nil {
		return "", err
	}
	if p.Placement != "popup" && r.PluginPane.Pane.PaneID == "" {
		return "", errors.New("plugin.pane.open answered without the pane's id")
	}
	return r.PluginPane.Pane.PaneID, nil
}

func (c Client) ClosePluginPane(paneID string) error {
	return c.call("plugin.pane.close", map[string]string{"pane_id": paneID}, nil)
}

func (c Client) ClosePane(paneID string) error {
	return c.call("pane.close", map[string]string{"pane_id": paneID}, nil)
}

// Herdr closes the tab's panes with it.
func (c Client) CloseTab(tabID string) error {
	return c.call("tab.close", map[string]string{"tab_id": tabID}, nil)
}

// pane.rename without a label takes away the label the pane was given.
func (c Client) ClearPaneLabel(paneID string) error {
	return c.call("pane.rename", map[string]string{"pane_id": paneID}, nil)
}

func (c Client) FocusPluginPane(paneID string) error {
	return c.call("plugin.pane.focus", map[string]string{"pane_id": paneID}, nil)
}

func (c Client) FocusPane(paneID string) error {
	return c.call("pane.focus", map[string]string{"pane_id": paneID}, nil)
}

// Passed on, an incomplete list would make a caller miss the memo pane and open a second one.
func (c Client) Panes(workspaceID string) ([]Pane, error) {
	var r struct {
		Panes *[]Pane `json:"panes"`
	}
	if err := c.call("pane.list", map[string]string{"workspace_id": workspaceID}, &r); err != nil {
		return nil, err
	}
	if r.Panes == nil {
		return nil, errors.New("pane.list answered without a pane list")
	}
	for _, p := range *r.Panes {
		if p.PaneID == "" || p.TabID == "" {
			return nil, errors.New("pane.list answered a pane without its id or tab id")
		}
	}
	return *r.Panes, nil
}

func (c Client) FocusDirection(paneID, direction string) error {
	return c.call("pane.focus_direction", map[string]string{"pane_id": paneID, "direction": direction}, nil)
}

// No position is sent, so Herdr puts the notification in the corner the user set.
type Notification struct {
	Title string `json:"title"`
	Body  string `json:"body,omitempty"`
	Sound string `json:"sound,omitempty"`
}

func (c Client) ShowNotification(n Notification) (shown bool, reason string, err error) {
	var r struct {
		Shown  bool   `json:"shown"`
		Reason string `json:"reason"`
	}
	err = c.call("notification.show", n, &r)
	return r.Shown, r.Reason, err
}

// Passed on, an incomplete list would make a caller delete the memos of the tabs it leaves out, so an
// answer without the list is an error. An empty list is an answer: the caller decides what it means.
func (c Client) TabIDs() ([]string, error) {
	var r struct {
		Tabs []struct {
			TabID string `json:"tab_id"`
		} `json:"tabs"`
	}
	if err := c.call("tab.list", nil, &r); err != nil {
		return nil, err
	}
	if r.Tabs == nil {
		return nil, errors.New("tab.list answered without tabs")
	}
	ids := make([]string, len(r.Tabs))
	for i, t := range r.Tabs {
		if t.TabID == "" {
			return nil, errors.New("tab.list answered a tab without an id")
		}
		ids[i] = t.TabID
	}
	return ids, nil
}
