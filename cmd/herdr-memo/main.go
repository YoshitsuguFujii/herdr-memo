package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"herdr-memo/internal/config"
	"herdr-memo/internal/dock"
	"herdr-memo/internal/editor"
	"herdr-memo/internal/herdr"
	"herdr-memo/internal/memo"
	"herdr-memo/internal/ui"
)

const usage = `usage: herdr-memo <command> [--tab <tab_id>] [--] [arguments]

commands:
  toggle          open or close this tab's memo pane
  show            open this tab's memo pane
  hide            close this tab's memo pane
  edit            open this tab's memo pane and type into it; from the memo pane, return to your pane as Esc does
  popup           show this tab's memo in a popup over the session (Esc closes it)
  append <text>   add text as a new line at the end of this tab's memo (after --, text may start with -)
  task <text>     replace the task at the top of this tab's memo (after --, text may start with -)
  task-hook       for Claude Code hooks: UserPromptSubmit puts the first prompt of each session in the task,
                  PostToolUse on a file named tasklist.md puts its checklist below the task
  clear           empty this tab's memo
  list            list the memos of this Herdr session, and the copies of memos that could not be saved
  path            print the file path of this tab's memo
  purge [--yes]   delete every memo of every session (asks first unless --yes)
  init            add herdr-memo's key bindings to Herdr's config.toml, skipping keys already in use
  help            show this help

Without --tab, the command acts on the tab it runs in.
`

func main() {
	a := newApp(herdr.ReadEnv(os.Getenv), os.Stdin, os.Stdout, os.Stderr)
	os.Exit(a.run(os.Args[1:]))
}

type app struct {
	env         herdr.Env
	store       memo.Store
	client      herdr.Client
	stdin       io.Reader
	stdout      io.Writer
	stderr      io.Writer
	interactive bool
}

func newApp(env herdr.Env, stdin *os.File, stdout, stderr io.Writer) *app {
	info, err := stdin.Stat()
	return &app{
		env:         env,
		store:       memo.Store{Root: env.StateDir},
		client:      herdr.Client{SocketPath: env.SocketPath},
		stdin:       stdin,
		stdout:      stdout,
		stderr:      stderr,
		interactive: err == nil && info.Mode()&os.ModeCharDevice != 0,
	}
}

type invocation struct {
	tab        string
	yes        bool
	positional []string
}

type takes struct {
	tab, yes bool
	// args is the number of positional arguments; anyText is one or more words of text.
	args int
}

const anyText = -1

var commands = map[string]takes{
	"toggle": {tab: true}, "show": {tab: true}, "hide": {tab: true}, "edit": {tab: true}, "popup": {tab: true},
	"append": {tab: true, args: anyText}, "task": {tab: true, args: anyText}, "task-hook": {}, "clear": {tab: true}, "path": {tab: true},
	"list": {}, "purge": {yes: true}, "init": {}, "ui": {args: 1}, "hook": {args: 1},
}

// An option the command does not take is a positional argument: append adds "- [ ] task" as text.
func parseArgs(command string, args []string) (invocation, error) {
	var inv invocation
	t, known := commands[command]
	if !known {
		return inv, usageError(fmt.Sprintf("unknown command %q", command))
	}
	for i := 0; i < len(args); i++ {
		switch a := args[i]; {
		case a == "--":
			inv.positional = append(inv.positional, args[i+1:]...)
			i = len(args)
		case strings.HasPrefix(a, "--tab="):
			return inv, usageError("write --tab <tab_id>, not --tab=<tab_id>")
		case a == "--tab" && t.tab:
			if i+1 >= len(args) {
				return inv, usageError("--tab needs a tab id")
			}
			i++
			inv.tab = args[i]
		case (a == "--yes" || a == "-y") && t.yes:
			inv.yes = true
		default:
			inv.positional = append(inv.positional, a)
		}
	}
	switch n := len(inv.positional); {
	case t.args == anyText && n == 0:
		return inv, usageError(command + " needs the text to add")
	case t.args != anyText && n != t.args:
		return inv, usageError(fmt.Sprintf("%s takes %d argument(s), got %q", command, t.args, inv.positional))
	}
	return inv, nil
}

func (a *app) run(args []string) int {
	if len(args) == 0 || args[0] == "help" || args[0] == "-h" || args[0] == "--help" {
		fmt.Fprint(a.stdout, usage)
		return 0
	}
	inv, err := parseArgs(args[0], args[1:])
	if err == nil {
		err = a.dispatch(args[0], inv)
	}
	var usageErr usageError
	switch {
	case err == nil:
		return 0
	case errors.As(err, &usageErr):
		fmt.Fprintf(a.stderr, "herdr-memo: %v\n\n%s", err, usage)
		return 2
	default:
		fmt.Fprintf(a.stderr, "herdr-memo: %v\n", err)
		return 1
	}
}

type usageError string

func (e usageError) Error() string { return string(e) }

func (a *app) dispatch(command string, inv invocation) error {
	switch command {
	case "ui":
		return a.runScreen(inv.positional)
	case "hook":
		return a.hook(inv.positional)
	case "list":
		return a.list()
	case "purge":
		return a.purge(inv.yes)
	case "init":
		return a.addKeyBindings()
	case "task-hook":
		return a.taskHook()
	}
	k, err := a.key(inv.tab)
	if err != nil {
		return err
	}
	switch command {
	case "path":
		fmt.Fprintln(a.stdout, a.store.MemoPath(k))
		return nil
	case "append":
		return a.store.Append(k, strings.Join(inv.positional, " "))
	case "task":
		return a.store.SetTask(k, strings.Join(inv.positional, " "))
	case "clear":
		return a.store.Save(k, "")
	}
	return a.controller().Run(dock.Command(command), k, a.callerPane(inv.tab))
}

// The calling pane's current tab comes before HERDR_TAB_ID, which goes stale when the pane moves.
// When Herdr does not answer, the pane's tab is unknown, and a memo written to a guessed tab would
// land in another task's memo.
func (a *app) key(tab string) (memo.Key, error) {
	if tab == "" {
		tab = a.env.Context.TabID
	}
	if tab == "" && a.env.PaneID != "" {
		pane, found, err := a.client.Pane(a.env.PaneID)
		if err != nil {
			return memo.Key{}, fmt.Errorf("cannot tell this pane's tab: %w", err)
		}
		if found {
			tab = pane.TabID
		}
	}
	if tab == "" {
		tab = a.env.TabID
	}
	if tab == "" {
		return memo.Key{}, errors.New("not running inside a Herdr tab; pass --tab <tab_id>")
	}
	return memo.KeyFor(a.env.Instance(), tab)
}

func (a *app) controller() dock.Controller {
	return dock.Controller{Client: a.client, Store: a.store, Log: a.stderr}
}

func (a *app) callerPane(tab string) string {
	switch {
	case tab != "":
		return ""
	case a.env.Context.FocusedPaneID != "":
		return a.env.Context.FocusedPaneID
	}
	return a.env.PaneID
}

func (a *app) runScreen(args []string) error {
	s, err := a.screen(args[0])
	if err != nil {
		return err
	}
	return s.Run()
}

func (a *app) screen(placement string) (*ui.Screen, error) {
	if placement != "dock" && placement != "popup" {
		return nil, usageError("ui needs dock or popup")
	}
	dir := a.env.PluginConfigDir
	s := &ui.Screen{Placement: ui.Docked, Store: a.store, Client: a.client, HerdrBin: a.env.BinPath, PaneID: a.env.PaneID,
		CloseTabWhenOnlyMemoLeft: func() bool { return config.Load(dir).CloseTabWhenOnlyMemoLeft }}
	if config.Load(dir).Vim {
		s.Vim = editor.NewVim()
	}
	if placement == "popup" {
		s.Placement, s.PaneID = ui.Popup, ""
		s.PopupKeys = ui.NewPopupKeys(a.env.ConfigPath)
	}
	if a.env.MemoTab == "" {
		return nil, fmt.Errorf("%s is not set; open the memo with herdr-memo show or popup", herdr.MemoTabVar)
	}
	k, err := memo.KeyFor(a.env.Instance(), a.env.MemoTab)
	if err != nil {
		return nil, err
	}
	s.Key = k
	return s, nil
}

func (a *app) hook(args []string) error {
	if args[0] == "startup" {
		return a.controller().Startup(a.env.Instance())
	}
	c := a.controller()
	c.MemoPaneClosesTab = config.Load(a.env.PluginConfigDir).CloseTabWhenOnlyMemoLeft
	return c.HandleEvent(a.env.Instance(), args[0], a.env.EventJSON, a.env.Context.TabID)
}

func (a *app) taskHook() error {
	if a.env.PaneID == "" && a.env.TabID == "" && a.env.Context.TabID == "" {
		return nil
	}
	var event struct {
		HookEventName string `json:"hook_event_name"`
		SessionID     string `json:"session_id"`
		Cwd           string `json:"cwd"`
		Prompt        string `json:"prompt"`
		ToolInput     struct {
			FilePath string `json:"file_path"`
		} `json:"tool_input"`
	}
	if err := json.NewDecoder(a.stdin).Decode(&event); err != nil {
		return fmt.Errorf("reading the hook event: %w", err)
	}
	if event.HookEventName == "PostToolUse" {
		return a.copyChecklist(event.Cwd, event.ToolInput.FilePath)
	}
	return a.startTask(event.SessionID, event.Cwd, event.Prompt)
}

func (a *app) startTask(session, cwd, prompt string) error {
	self, err := os.Executable()
	if err != nil {
		return err
	}
	k, err := a.key("")
	if err != nil {
		return err
	}
	if slices.Contains(a.store.LoadState(k).TaskSessions, session) {
		return nil
	}
	if err := a.store.StartTask(k, homeShortened(cwd), prompt); err != nil {
		return err
	}
	if err := a.store.UpdateState(k, func(st *memo.TabState) {
		// The latest few are enough to tell the sessions taking turns in one tab.
		st.TaskSessions = append(st.TaskSessions, session)
		st.TaskSessions = st.TaskSessions[max(len(st.TaskSessions)-20, 0):]
	}); err != nil {
		return err
	}
	context := fmt.Sprintf("herdr-memo: the memo of this Herdr tab starts with a Task block holding this "+
		"request as written. Summarize what the user asked for in one or two short lines, in the language "+
		"they wrote in, and replace the block by running: %s task --tab %s -- <the summary, quoted for the shell>",
		shellQuote(self), k.TabID)
	return json.NewEncoder(a.stdout).Encode(map[string]any{
		"hookSpecificOutput": map[string]string{"hookEventName": "UserPromptSubmit", "additionalContext": context},
	})
}

func (a *app) copyChecklist(cwd, path string) error {
	if filepath.Base(path) != "tasklist.md" {
		return nil
	}
	if !filepath.IsAbs(path) {
		path = filepath.Join(cwd, path)
	}
	tasklist, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	k, err := a.key("")
	if err != nil {
		return err
	}
	return a.store.SetChecklist(k, string(tasklist))
}

func homeShortened(dir string) string {
	home, err := os.UserHomeDir()
	if err != nil {
		return dir
	}
	home = filepath.Clean(home)
	if dir == home {
		return "~"
	}
	if rest, ok := strings.CutPrefix(dir, home+"/"); ok {
		return "~/" + rest
	}
	return dir
}

func shellQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

func (a *app) list() error {
	tabs, err := a.store.Keys(a.env.Instance())
	if err != nil {
		return err
	}
	var errs []error
	for _, k := range tabs {
		body, err := a.store.Load(k)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", k.TabID, err))
		} else if modified := a.store.ModTime(k); !modified.IsZero() {
			fmt.Fprintf(a.stdout, "%-10s %s  %s\n", k.TabID, modified.Format("2006-01-02 15:04"), firstLine(body))
		}
		copies, err := a.store.UnsavedCopies(k)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", k.TabID, err))
		}
		for _, path := range copies {
			fmt.Fprintf(a.stdout, "%-10s unsaved copy      %s\n", k.TabID, path)
		}
	}
	return errors.Join(errs...)
}

// firstLine is the task when the memo has one, so list tells the tabs apart by what they are working on.
func firstLine(body string) string {
	lines := strings.Split(body, "\n")
	if end := memo.TaskEnd(lines); end >= 0 {
		lines = append(lines[1:end:end], lines[end+1:]...)
	}
	for _, line := range lines {
		if line = strings.TrimSpace(line); line != "" {
			return editor.Printable(line)
		}
	}
	return "(empty)"
}

func (a *app) purge(yes bool) error {
	tabs, err := a.store.AllKeys()
	if err != nil {
		return err
	}
	memos, copies, states, sessions := 0, 0, 0, map[string][]memo.Key{}
	for _, k := range tabs {
		if !a.store.ModTime(k).IsZero() {
			memos++
		}
		unsaved, _ := a.store.UnsavedCopies(k)
		copies += len(unsaved)
		if a.store.HasState(k) && !hasMemoPane(a.store.LoadState(k)) {
			states++
		}
		sessions[k.Instance] = append(sessions[k.Instance], k)
	}
	if memos+copies+states == 0 {
		fmt.Fprintln(a.stdout, "No memos to delete.")
		return nil
	}
	what := fmt.Sprintf("%d memos, %d unsaved copies and %d tab state(s)", memos, copies, states)
	if !yes {
		if !a.interactive {
			return errors.New("purge deletes every memo; pass --yes to confirm without a prompt")
		}
		fmt.Fprintf(a.stdout, "Delete %s in %d Herdr session(s)? This cannot be undone. [y/N] ", what, len(sessions))
		answer, _ := bufio.NewReader(a.stdin).ReadString('\n')
		if reply := strings.ToLower(strings.TrimSpace(answer)); reply != "y" && reply != "yes" {
			fmt.Fprintln(a.stdout, "Nothing deleted.")
			return nil
		}
	}
	var errs []error
	for instance, keys := range sessions {
		// In the lock commands run in, so a command's last state write cannot bring back what this deletes.
		errs = append(errs, a.store.OneAtATime(instance, func() error {
			var errs []error
			for _, k := range keys {
				if err := a.purgeTab(k); err != nil {
					errs = append(errs, fmt.Errorf("%s: %w", k.TabID, err))
				}
			}
			return errors.Join(errs...)
		}))
	}
	if err := errors.Join(errs...); err != nil {
		return err
	}
	fmt.Fprintf(a.stdout, "Deleted %s.\n", what)
	return nil
}

// A tab whose memo pane may be open keeps its state: after a restart the pane is a plain shell that
// only the recorded id tells apart from the user's panes, and without it a toggle opens a memo beside it.
func (a *app) purgeTab(k memo.Key) error {
	if hasMemoPane(a.store.LoadState(k)) {
		return a.store.DeleteMemo(k)
	}
	return a.store.Delete(k)
}

func hasMemoPane(st memo.TabState) bool { return st.PaneID != "" }
