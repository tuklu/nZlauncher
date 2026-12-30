package providers

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/tuklu/nZlauncher/internal/action"
	"github.com/tuklu/nZlauncher/internal/config"
)

// Community providers: drop an executable in ~/.config/nzlauncher/providers.d/.
// Its filename is the trigger word; it is invoked with the rest of the query
// as $1 and prints one action per line:
//
//	id <TAB> shell-command <TAB> display text
func Plugin(word, q string) ([]action.Action, bool) {
	if !On("plugins") {
		return nil, false
	}
	path := filepath.Join(config.Dir(), "providers.d", word)
	info, err := os.Stat(path)
	if err != nil || info.IsDir() || info.Mode()&0o111 == 0 {
		return nil, false
	}

	out, err := exec.Command(path, q).Output()
	if err != nil {
		return nil, true
	}

	return rows(out), true
}

// script runs a block's own list from the blocks folder, where the files it
// comes with are.
func script(command, q string) []action.Action {
	cmd := exec.Command("sh", "-c", command, "sh", q)
	cmd.Dir = filepath.Join(config.Dir(), "blocks")
	out, err := cmd.Output()
	if err != nil {
		return nil
	}
	return rows(out)
}

func rows(out []byte) []action.Action {
	var acts []action.Action
	for line := range strings.Lines(string(out)) {
		parts := strings.SplitN(strings.TrimRight(line, "\n"), "\t", 3)
		if len(parts) == 3 {
			acts = append(acts, action.Action{ID: parts[0], Cmd: parts[1], Name: parts[2], Group: "plugin"})
		}
	}
	return acts
}
