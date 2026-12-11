package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/BurntSushi/toml"

	"herdr-memo/internal/dock"
	"herdr-memo/internal/keys"
)

var keyBindings = []struct{ key, action, description string }{
	{"prefix+m", dock.ActionID(dock.Toggle), "toggle memo"},
	{"prefix+i", dock.ActionID(dock.Edit), "edit memo"},
	{"prefix+f", dock.ActionID(dock.Popup), "memo popup"},
}

// addKeyBindings appends to config.toml without rewriting it, so the user's comments and order stay.
func (a *app) addKeyBindings() error {
	path := a.env.ConfigPath
	bound, err := keys.ReadBound(path)
	if err != nil {
		return fmt.Errorf("cannot read %s: %w; fix it, then run herdr plugin action invoke init --plugin herdr-memo again", path, err)
	}
	block, added, skipped := bindingsToAdd(bound)
	var backup string
	if len(added) == 0 {
		fmt.Fprintf(a.stdout, "Nothing added to %s.\n", path)
		printList(a, "Skipped:", skipped)
		// The keys may be there from a run whose reload failed.
		if !hasOwnKeys(bound) {
			return nil
		}
	} else {
		if backup, err = appendToConfig(path, block); err != nil {
			return err
		}
		printList(a, "Added to "+path+":", added)
		printList(a, "Skipped:", skipped)
		if backup != "" {
			fmt.Fprintf(a.stdout, "Backup: %s\n", backup)
		}
	}
	if err := a.reloadConfig(); err != nil {
		if !errors.As(err, new(notApplied)) {
			return fmt.Errorf("%w; the keys are in %s already: run herdr server reload-config to use them", err, path)
		}
		fix := fmt.Sprintf("Fix %s, then run herdr server reload-config.", path)
		if backup != "" {
			fix += fmt.Sprintf(" Its content before the keys were added is in %s.", backup)
		}
		return fmt.Errorf("%w\n%s", err, fix)
	}
	fmt.Fprintf(a.stdout, "To change a key, edit %s and run herdr server reload-config.\n", path)
	return nil
}

func hasOwnKeys(bound keys.Bound) bool {
	for _, kb := range keyBindings {
		if _, ok := bound.KeyOf(kb.action); ok {
			return true
		}
	}
	return false
}

func bindingsToAdd(bound keys.Bound) (block string, added, skipped []string) {
	var b strings.Builder
	for _, kb := range keyBindings {
		if key, ok := bound.KeyOf(kb.action); ok {
			skipped = append(skipped, fmt.Sprintf("%s: already on %s", kb.action, key))
		} else if what, used := bound.UsedBy(kb.key); used {
			skipped = append(skipped, fmt.Sprintf("%s: %s is used by %s", kb.action, kb.key, what))
		} else {
			fmt.Fprintf(&b, "\n[[keys.command]]\nkey = %q\ntype = \"plugin_action\"\ncommand = %q\ndescription = %q\n",
				kb.key, kb.action, kb.description)
			added = append(added, fmt.Sprintf("%s  %s", kb.key, kb.action))
		}
	}
	return b.String(), added, skipped
}

func printList(a *app, title string, lines []string) {
	if len(lines) == 0 {
		return
	}
	fmt.Fprintln(a.stdout, title)
	for _, line := range lines {
		fmt.Fprintf(a.stdout, "  %s\n", line)
	}
}

// appendToConfig returns the backup's path, or "" when it created config.toml.
func appendToConfig(path, block string) (backup string, err error) {
	old, err := os.ReadFile(path)
	existed := err == nil
	if !existed && !errors.Is(err, fs.ErrNotExist) {
		return "", err
	}
	switch {
	case len(old) == 0:
		block = strings.TrimPrefix(block, "\n")
	case !bytes.HasSuffix(old, []byte("\n")):
		block = "\n" + block
	}
	// Appending a [[keys.command]] breaks a config.toml that sets keys.command as an inline array.
	if _, err := toml.Decode(string(old)+block, new(map[string]any)); err != nil {
		return "", fmt.Errorf("adding the key bindings would make %s invalid (%v); add them by hand", path, err)
	}
	mode := fs.FileMode(0o644)
	if existed {
		info, err := os.Stat(path)
		if err != nil {
			return "", err
		}
		mode = info.Mode().Perm()
	} else if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return "", err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_APPEND|os.O_CREATE, mode)
	if err != nil {
		return "", err
	}
	if existed {
		backup = fmt.Sprintf("%s.herdr-memo-backup-%s", path, time.Now().Format("20060102-150405"))
		if err := writeNew(backup, old, mode); err != nil {
			return "", errors.Join(fmt.Errorf("cannot back up %s: %w", path, err), f.Close())
		}
	}
	_, err = f.WriteString(block)
	if err = errors.Join(err, f.Close()); err != nil && backup != "" {
		return backup, fmt.Errorf("%w; the content of %s before the keys were added is in %s", err, path, backup)
	}
	return backup, err
}

func writeNew(path string, data []byte, mode fs.FileMode) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	return errors.Join(err, f.Close())
}

// reloadAnswer is what herdr server reload-config prints: on stdout when it ran, on stderr when it did
// not, and on either side of lines that are not the answer.
type reloadAnswer struct {
	Result struct {
		Status      string            `json:"status"`
		Diagnostics []json.RawMessage `json:"diagnostics"`
	} `json:"result"`
	Error struct {
		Code string `json:"code"`
	} `json:"error"`
}

func (a *app) reloadConfig() error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var stdout, stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, a.env.BinPath, "server", "reload-config")
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	runErr := cmd.Run()
	answer := readReloadAnswer(stdout.String() + "\n" + stderr.String())
	switch {
	case answer.Error.Code == "server_not_running":
		fmt.Fprintln(a.stdout, "Herdr is not running; the keys work the next time it starts.")
		return nil
	case runErr == nil && answer.Result.Status == "applied":
		fmt.Fprintln(a.stdout, "Herdr reloaded its config.")
		printList(a, "Herdr reported:", answer.diagnostics())
		return nil
	case answer.Result.Status == "failed" || answer.Result.Status == "partial":
		return notApplied{answer.Result.Status, answer.diagnostics()}
	}
	output := strings.TrimSpace(strings.TrimSpace(stderr.String()) + "\n" + strings.TrimSpace(stdout.String()))
	switch {
	case runErr != nil:
		return fmt.Errorf("herdr server reload-config: %v: %s", runErr, output)
	case answer.Result.Status == "":
		return fmt.Errorf("could not confirm that herdr server reload-config reloaded the config: %q", output)
	}
	return fmt.Errorf("herdr server reload-config: %s", output)
}

func (r reloadAnswer) diagnostics() []string {
	out := make([]string, len(r.Result.Diagnostics))
	for i, raw := range r.Result.Diagnostics {
		if json.Unmarshal(raw, &out[i]) != nil {
			out[i] = string(raw)
		}
	}
	return out
}

// notApplied is a reload Herdr carried out without taking the whole config. Running it again gives the
// same answer until the config is fixed.
type notApplied struct {
	status      string
	diagnostics []string
}

func (e notApplied) Error() string {
	var b strings.Builder
	fmt.Fprintf(&b, "Herdr did not take the whole config (reload status: %s)", e.status)
	for _, d := range e.diagnostics {
		b.WriteString("\n  " + strings.ReplaceAll(d, "\n", "\n    "))
	}
	return b.String()
}

func readReloadAnswer(output string) reloadAnswer {
	for _, line := range strings.Split(output, "\n") {
		var answer reloadAnswer
		if json.Unmarshal([]byte(line), &answer) == nil && (answer.Error.Code != "" || answer.Result.Status != "") {
			return answer
		}
	}
	return reloadAnswer{}
}
