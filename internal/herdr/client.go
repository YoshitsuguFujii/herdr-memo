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
	conn, err := net.DialTimeout("unix", c.SocketPath, timeout)
	if err != nil {
		return fmt.Errorf("%s: %w", method, err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(timeout))
	if params == nil {
		params = struct{}{}
	}
	req, err := json.Marshal(map[string]any{"id": "herdr-memo", "method": method, "params": params})
	if err != nil {
		return err
	}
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
