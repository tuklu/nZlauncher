// Package blocks loads what the launcher can be asked for. A block is a TOML
// file of actions in the catalog's format, each with the ways people say it.
// The built-in ones and the user's in ~/.config/nzlauncher/blocks are read
// the same way, and a file of the user's replaces the built-in of its name.
package blocks

import (
	"embed"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"github.com/BurntSushi/toml"

	"github.com/tuklu/nZlauncher/internal/action"
	"github.com/tuklu/nZlauncher/internal/config"
)

//go:embed builtin/*.toml
var builtin embed.FS

// Dir holds the user's blocks.
func Dir() string {
	return filepath.Join(config.Dir(), "blocks")
}

// Files are the user's block files, for telling when they change.
func Files() []string {
	files, _ := filepath.Glob(filepath.Join(Dir(), "*.toml"))
	return files
}

// Load reads every block. A broken one is left out and named in the error;
// the others still work.
func Load() ([]action.Action, error) {
	text := map[string][]byte{}
	entries, _ := builtin.ReadDir("builtin")
	for _, e := range entries {
		text[e.Name()], _ = builtin.ReadFile("builtin/" + e.Name())
	}
	var problems []error
	for _, path := range Files() {
		data, err := os.ReadFile(path)
		if err != nil {
			problems = append(problems, err)
			continue
		}
		text[filepath.Base(path)] = data
	}

	names := make([]string, 0, len(text))
	for name := range text {
		names = append(names, name)
	}
	slices.Sort(names)

	var all []action.Action
	for _, name := range names {
		acts, err := parse(text[name])
		if err != nil {
			problems = append(problems, fmt.Errorf("block %s: %w", name, err))
			continue
		}
		all = append(all, acts...)
	}
	return all, errors.Join(problems...)
}

func parse(text []byte) ([]action.Action, error) {
	var block struct {
		Actions []action.Action `toml:"action"`
	}
	if _, err := toml.Decode(string(text), &block); err != nil {
		return nil, err
	}
	for i, a := range block.Actions {
		switch {
		case a.ID == "":
			return nil, fmt.Errorf("action %d has no id", i+1)
		case a.Cmd != "" && a.Name == "":
			return nil, fmt.Errorf("%s has a cmd but no name", a.ID)
		case a.Cmd == "" && len(a.Say) == 0:
			return nil, fmt.Errorf("%s has neither cmd nor say", a.ID)
		}
	}
	return block.Actions, nil
}
