package providers

import (
	"cmp"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/tuklu/nZlauncher/internal/action"
	"github.com/tuklu/nZlauncher/internal/cage"
	"github.com/tuklu/nZlauncher/internal/config"
)

// Community providers: drop an executable in ~/.config/nzlauncher/providers.d/.
// Its filename is the trigger word; it is invoked with the rest of the query
// as $1 and prints one action per line:
//
//	id <TAB> shell-command <TAB> display text
//
// A line without an id is something else the result above it can do.
func Plugin(word, q string) ([]action.Action, bool) {
	if !On("plugins") {
		return nil, false
	}
	path, ok := plugin(word)
	if !ok {
		return nil, false
	}
	return rows(output(exec.Command(path, q))), true
}

// IsPlugin reports whether word opens one of the user's plugins.
func IsPlugin(word string) bool {
	_, ok := plugin(word)
	return ok
}

func plugin(word string) (path string, ok bool) {
	// a path in the word would run a program from outside the folder
	if word == "" || word != filepath.Base(word) || word == ".." {
		return "", false
	}
	path = filepath.Join(config.Dir(), "providers.d", word)
	info, err := os.Stat(path)
	return path, err == nil && !info.IsDir() && info.Mode()&0o111 != 0
}

const (
	listsWithin = 3 * time.Second
	mostOutput  = 1 << 20
)

// output is what a list or plugin prints, nothing when it fails, takes too
// long or never stops printing. The whole process group goes with it.
func output(cmd *exec.Cmd) []byte {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	out, err := cmd.StdoutPipe()
	if err != nil || cmd.Start() != nil {
		return nil
	}
	stop := func() { syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	late := time.AfterFunc(listsWithin, stop)
	text, _ := io.ReadAll(io.LimitReader(out, mostOutput+1))
	if len(text) > mostOutput {
		stop()
	}
	err = cmd.Wait()
	late.Stop()
	if err != nil {
		return nil
	}
	return text
}

// script runs a block's own list from the folder its file is in, where the
// scripts it comes with are.
func script(a action.Action, q string) []action.Action {
	command, dir := a.List, cmp.Or(a.Home, filepath.Join(config.Dir(), "blocks"))
	if a.Dir != "" {
		command, dir = cage.Wrap(a.List, a.Dir, a.Allow), a.Dir
	}
	cmd := exec.Command("sh", "-c", command, "sh", q)
	cmd.Dir = dir
	acts := rows(output(cmd))
	for i := range acts {
		if a.Dir != "" {
			acts[i].ID = filepath.Base(a.Dir) + "/" + acts[i].ID
			acts[i].Dir, acts[i].Allow, acts[i].Hint = a.Dir, a.Allow, a.Hint
			acts[i] = cage.Caged(acts[i])
		}
	}
	return acts
}

func rows(out []byte) []action.Action {
	var acts []action.Action
	for line := range strings.Lines(string(out)) {
		parts := strings.SplitN(strings.TrimRight(line, "\n"), "\t", 3)
		switch {
		case len(parts) < 3:
		case parts[0] == "" && len(acts) > 0:
			last := &acts[len(acts)-1]
			last.Actions = append(last.Actions, action.Extra{Name: parts[2], Cmd: parts[1]})
		default:
			acts = append(acts, action.Action{ID: parts[0], Cmd: parts[1], Name: parts[2], Group: "plugin"})
		}
	}
	return acts
}
