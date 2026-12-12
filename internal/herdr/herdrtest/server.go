// Package herdrtest is a stand-in Herdr server for tests. It listens on a Unix socket, keeps a list of
// panes and answers the socket API methods herdr-memo calls, so the real client code runs in tests.
package herdrtest

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"herdr-memo/internal/herdr"
)

type Pane struct {
	ID    string
	Tab   string
	Label string
	// Argv lists the pane's foreground processes.
	Argv [][]string
	// ProgramInFront is set when the foreground processes are a program started from the pane's shell,
	// rather than the pane's own process: its shell, or a plugin pane's command.
	ProgramInFront bool
	Rect           herdr.Rect
}

// MemoArgv is the foreground process of a running memo pane.
var MemoArgv = [][]string{{"/plugins/herdr-memo/bin/herdr-memo", "ui", "dock"}}

type Server struct {
	Socket string

	mu         sync.Mutex
	panes      []Pane
	area       herdr.Rect
	splits     []herdr.Split
	focused    string
	popups     []herdr.PaneOpen
	notices    []herdr.Notification
	ratios     []float64
	fail       map[string]string
	silent     map[string]bool
	results    map[string]json.RawMessage
	next       int
	afterRatio func(ratio float64) (herdr.Rect, []Pane, []herdr.Split)
	onTabList  func()
	before     map[string]func(paneID string)
}

func Start(t *testing.T) *Server {
	t.Helper()
	dir, err := os.MkdirTemp("", "hm")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	s := &Server{Socket: filepath.Join(dir, "herdr.sock"), fail: map[string]string{}, silent: map[string]bool{},
		results: map[string]json.RawMessage{}, next: 100}
	ln, err := net.Listen("unix", s.Socket)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go s.serve(conn)
		}
	}()
	return s
}

func (s *Server) Client() herdr.Client { return herdr.Client{SocketPath: s.Socket} }

// SetLayout sets the area and splits that pane.layout reports; panes report their own Rect.
func (s *Server) SetLayout(area herdr.Rect, splits ...herdr.Split) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.area, s.splits = area, splits
}

func (s *Server) AddPane(p Pane) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.panes = append(s.panes, p)
}

// RunInFront starts a program from the pane's shell; argv lists its processes.
func (s *Server) RunInFront(paneID string, argv [][]string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if i := s.find(paneID); i >= 0 {
		s.panes[i].Argv, s.panes[i].ProgramInFront = argv, true
	}
}

// Move gives the pane a new rectangle, as a resize or a closed neighbor would.
func (s *Server) Move(paneID string, r herdr.Rect) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if i := s.find(paneID); i >= 0 {
		s.panes[i].Rect = r
	}
}

func (s *Server) Focus(paneID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.focused = paneID
}

// Fail makes every later call of method answer with the error code.
func (s *Server) Fail(method, code string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.fail[method] = code
}

// Silence makes every later call of method carry out the request and close the connection without
// an answer, as a reply lost or late would look to the caller.
func (s *Server) Silence(method string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.silent[method] = true
}

// Answer makes every later call of method answer with result, whatever the request.
func (s *Server) Answer(method, result string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.results[method] = json.RawMessage(result)
}

func (s *Server) OnRatio(after func(ratio float64) (herdr.Rect, []Pane, []herdr.Split)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.afterRatio = after
}

// Before runs f with the pane asked for each time before method is answered. f runs while the server is
// unlocked, so it may change the panes.
func (s *Server) Before(method string, f func(paneID string)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.before == nil {
		s.before = map[string]func(string){}
	}
	s.before[method] = f
}

// OnTabList runs f each time before tab.list is answered. f runs while the server is locked, so it must
// not call the server.
func (s *Server) OnTabList(f func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.onTabList = f
}

func (s *Server) Panes() []Pane {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Pane(nil), s.panes...)
}

func (s *Server) HasPane(id string) bool {
	return slices.ContainsFunc(s.Panes(), func(p Pane) bool { return p.ID == id })
}

func (s *Server) HasTab(tab string) bool {
	return slices.ContainsFunc(s.Panes(), func(p Pane) bool { return p.Tab == tab })
}

func (s *Server) Focused() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.focused
}

func (s *Server) Popups() []herdr.PaneOpen {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]herdr.PaneOpen(nil), s.popups...)
}

func (s *Server) Notifications() []herdr.Notification {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]herdr.Notification(nil), s.notices...)
}

func (s *Server) Ratios() []float64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]float64(nil), s.ratios...)
}

func (s *Server) serve(conn net.Conn) {
	defer conn.Close()
	line, err := bufio.NewReader(conn).ReadBytes('\n')
	if err != nil {
		return
	}
	var req struct {
		ID     string          `json:"id"`
		Method string          `json:"method"`
		Params json.RawMessage `json:"params"`
	}
	if err := json.Unmarshal(line, &req); err != nil {
		return
	}
	s.mu.Lock()
	before := s.before[req.Method]
	s.mu.Unlock()
	if before != nil {
		var p params
		if json.Unmarshal(req.Params, &p) == nil {
			before(p.PaneID)
		}
	}
	result, code := s.answer(req.Method, req.Params)
	s.mu.Lock()
	silent := s.silent[req.Method]
	s.mu.Unlock()
	if silent {
		return
	}
	resp := map[string]any{"id": req.ID}
	if code != "" {
		resp["error"] = map[string]string{"code": code, "message": req.Method + " failed"}
	} else {
		resp["result"] = result
	}
	data, _ := json.Marshal(resp)
	_, _ = conn.Write(append(data, '\n'))
}

type params struct {
	PaneID      string  `json:"pane_id"`
	TabID       string  `json:"tab_id"`
	WorkspaceID string  `json:"workspace_id"`
	Path        []bool  `json:"path"`
	Ratio       float64 `json:"ratio"`
	Label       string  `json:"label"`
	herdr.PaneOpen
}

func (s *Server) answer(method string, raw json.RawMessage) (any, string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if code := s.fail[method]; code != "" {
		return nil, code
	}
	if method == "notification.show" {
		var n herdr.Notification
		if err := json.Unmarshal(raw, &n); err != nil {
			return nil, "invalid_request"
		}
		s.notices = append(s.notices, n)
	}
	if result := s.results[method]; result != nil {
		return result, ""
	}
	var p params
	if err := json.Unmarshal(raw, &p); err != nil {
		return nil, "invalid_request"
	}
	i := s.find(p.PaneID)
	switch method {
	case "pane.get":
		if i < 0 {
			return nil, "pane_not_found"
		}
		return map[string]any{"pane": s.info(s.panes[i])}, ""
	case "pane.list":
		out := []map[string]any{}
		for _, pane := range s.panes {
			if workspaceOf(pane.Tab) == p.WorkspaceID {
				out = append(out, s.info(pane))
			}
		}
		// Herdr closes a workspace with its last pane.
		if len(out) == 0 {
			return nil, "workspace_not_found"
		}
		return map[string]any{"panes": out}, ""
	case "pane.layout":
		if i < 0 {
			return nil, "pane_not_found"
		}
		return map[string]any{"layout": s.layout(s.panes[i].Tab)}, ""
	case "layout.set_split_ratio":
		if i < 0 {
			return nil, "pane_not_found"
		}
		s.ratios = append(s.ratios, p.Ratio)
		if s.afterRatio != nil {
			var panes []Pane
			s.area, panes, s.splits = s.afterRatio(p.Ratio)
			for _, moved := range panes {
				if j := s.find(moved.ID); j >= 0 {
					s.panes[j].Rect = moved.Rect
				}
			}
		}
		return map[string]any{"type": "layout_split_ratio_set"}, ""
	case "pane.process_info":
		if i < 0 {
			return nil, "pane_not_found"
		}
		const shellPid = 10
		group := shellPid
		if s.panes[i].ProgramInFront {
			group = shellPid + 1
		}
		fg := []map[string]any{}
		for _, argv := range s.panes[i].Argv {
			fg = append(fg, map[string]any{"argv": argv})
		}
		return map[string]any{"process_info": map[string]any{"shell_pid": shellPid, "foreground_process_group_id": group,
			"foreground_processes": fg}}, ""
	case "plugin.pane.open":
		return s.open(p.PaneOpen)
	case "plugin.pane.close":
		if i < 0 || !isMemo(s.panes[i]) {
			return nil, "plugin_pane_not_found"
		}
		s.remove(i)
		return map[string]any{"type": "ok"}, ""
	case "pane.close":
		if i < 0 {
			return nil, "pane_not_found"
		}
		s.remove(i)
		return map[string]any{"type": "ok"}, ""
	case "tab.close":
		closing := func(pane Pane) bool { return pane.Tab == p.TabID }
		if !slices.ContainsFunc(s.panes, closing) {
			return nil, "tab_not_found"
		}
		if i := s.find(s.focused); i >= 0 && closing(s.panes[i]) {
			s.focused = ""
		}
		s.panes = slices.DeleteFunc(s.panes, closing)
		return map[string]any{"type": "ok"}, ""
	case "pane.rename":
		if i < 0 {
			return nil, "pane_not_found"
		}
		// Herdr takes a missing or blank label as one to clear.
		s.panes[i].Label = strings.TrimSpace(p.Label)
		return map[string]any{"type": "pane_info", "pane": s.info(s.panes[i])}, ""
	case "plugin.pane.focus", "pane.focus":
		if i < 0 {
			return nil, "pane_not_found"
		}
		s.focused = p.PaneID
		return map[string]any{"type": "ok"}, ""
	case "pane.focus_direction":
		if i < 0 {
			return nil, "pane_not_found"
		}
		if left := s.leftOf(s.panes[i]); left != "" {
			s.focused = left
		}
		return map[string]any{"type": "ok"}, ""
	case "notification.show":
		return map[string]any{"type": "notification_show", "shown": true, "reason": "shown"}, ""
	case "tab.list":
		if s.onTabList != nil {
			s.onTabList()
		}
		// Herdr closes a tab with its last pane, so the tabs are those of the panes.
		tabs := []map[string]string{}
		for i, pane := range s.panes {
			if !slices.ContainsFunc(s.panes[:i], func(q Pane) bool { return q.Tab == pane.Tab }) {
				tabs = append(tabs, map[string]string{"tab_id": pane.Tab})
			}
		}
		return map[string]any{"tabs": tabs}, ""
	}
	return nil, "unknown_method"
}

func (s *Server) open(p herdr.PaneOpen) (any, string) {
	if p.Placement == "popup" {
		s.popups = append(s.popups, p)
		return map[string]any{"plugin_pane": map[string]any{}}, ""
	}
	t := s.find(p.TargetPane)
	if t < 0 {
		return nil, "pane_not_found"
	}
	target := &s.panes[t]
	half := target.Rect.Width / 2
	memo := Pane{ID: fmt.Sprintf("%s:p%d", workspaceOf(target.Tab), s.next), Tab: target.Tab, Label: "herdr-memo", Argv: MemoArgv,
		Rect: herdr.Rect{X: target.Rect.X + target.Rect.Width - half, Y: target.Rect.Y, Width: half, Height: target.Rect.Height}}
	target.Rect.Width -= half
	s.next++
	s.panes = append(s.panes, memo)
	if p.Focus {
		s.focused = memo.ID
	}
	return map[string]any{"plugin_pane": map[string]any{"pane": map[string]string{"pane_id": memo.ID}}}, ""
}

func (s *Server) layout(tab string) herdr.Layout {
	l := herdr.Layout{Area: s.area, Splits: s.splits}
	for _, pane := range s.panes {
		if pane.Tab == tab {
			l.Panes = append(l.Panes, struct {
				PaneID string     `json:"pane_id"`
				Rect   herdr.Rect `json:"rect"`
			}{pane.ID, pane.Rect})
		}
	}
	return l
}

func (s *Server) info(p Pane) map[string]any {
	return map[string]any{"pane_id": p.ID, "tab_id": p.Tab, "workspace_id": workspaceOf(p.Tab), "label": p.Label, "focused": p.ID == s.focused}
}

// leftOf is the pane that pane.focus_direction left moves to: one ending where p starts, beside its rows.
func (s *Server) leftOf(p Pane) string {
	for _, q := range s.panes {
		if q.Tab == p.Tab && q.Rect.X+q.Rect.Width == p.Rect.X && q.Rect.Y < p.Rect.Y+p.Rect.Height && p.Rect.Y < q.Rect.Y+q.Rect.Height {
			return q.ID
		}
	}
	return ""
}

func (s *Server) find(id string) int {
	for i, p := range s.panes {
		if p.ID == id {
			return i
		}
	}
	return -1
}

func (s *Server) remove(i int) {
	if s.panes[i].ID == s.focused {
		s.focused = ""
	}
	s.panes = append(s.panes[:i], s.panes[i+1:]...)
}

// A memo pane whose process is gone (a leftover shell) is no longer a plugin pane to Herdr.
func isMemo(p Pane) bool {
	for _, argv := range p.Argv {
		if len(argv) > 1 && filepath.Base(argv[0]) == "herdr-memo" && argv[1] == "ui" {
			return true
		}
	}
	return false
}

func workspaceOf(tab string) string {
	ws, _, _ := strings.Cut(tab, ":")
	return ws
}
