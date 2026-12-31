// Package blocks loads what the launcher can be asked for. A block is a TOML
// file of actions in the catalog's format, each with the ways people say it.
// The built-in ones and the user's in ~/.config/nzlauncher/blocks are read
// the same way, and a file of the user's replaces the built-in of its name.
package blocks

import (
	"cmp"
	"embed"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/BurntSushi/toml"

	"github.com/tuklu/nZlauncher/internal/action"
	"github.com/tuklu/nZlauncher/internal/config"
	"github.com/tuklu/nZlauncher/internal/intent"
	"github.com/tuklu/nZlauncher/internal/providers"
)

//go:embed builtin/*.toml
var builtin embed.FS

// Dir holds the user's blocks.
func Dir() string {
	return filepath.Join(config.Dir(), "blocks")
}

// read is the block in text, from a file in home.
func read(text []byte, home string) Block {
	var b Block
	if first, _, _ := strings.Cut(string(text), "\n"); strings.HasPrefix(first, "# ") {
		b.About = first[2:]
	}
	b.Actions, b.Problem = parse(text)
	for i := range b.Actions {
		b.Actions[i].Home = home
	}
	return b
}

// systemFiles are the blocks a distro or desktop setup ships, the ones that
// win last.
func systemFiles() []string {
	var files []string
	for _, d := range slices.Backward(config.SystemDirs()) {
		found, _ := filepath.Glob(filepath.Join(d, "blocks", "*.toml"))
		files = append(files, found...)
	}
	return files
}

func userFiles() []string {
	files, _ := filepath.Glob(filepath.Join(Dir(), "*.toml"))
	return files
}

// Files is every file and folder blocks are read from, for telling when
// they change.
func Files() []string {
	files, _ := filepath.Glob(filepath.Join(addedDir(), "*", addedFile))
	return slices.Concat([]string{Dir(), addedDir(), accessPath()}, systemFiles(), userFiles(), files)
}

// Block is one block file as it applies: the user's when there is one of
// that name, the built-in otherwise.
type Block struct {
	Name    string
	About   string // the comment the file opens with
	Builtin bool   // it came with nzlauncher or the system, so it can be off
	System  bool   // the one in use is the system's
	Yours   bool   // the user's file is the one in use
	Added   bool   // from someone else, see added.go
	Needs   []string
	Allow   []string
	Actions []action.Action
	Problem error
}

// Off is a built-in replaced by an empty file, the user's or the system's.
func (b Block) Off() bool {
	return (b.Yours || b.System) && b.Problem == nil && len(b.Actions) == 0
}

// List is every block, the user's own first, then by name.
func List() []Block {
	byName := map[string]*Block{}
	entries, _ := builtin.ReadDir("builtin")
	for _, e := range entries {
		text, _ := builtin.ReadFile("builtin/" + e.Name())
		b := read(text, "")
		b.Name, b.Builtin = strings.TrimSuffix(e.Name(), ".toml"), true
		byName[b.Name] = &b
	}
	load := func(paths []string, system bool) {
		for _, path := range paths {
			var b Block
			if text, err := os.ReadFile(path); err != nil {
				b.Problem = err
			} else {
				b = read(text, filepath.Dir(path))
			}
			b.Name = strings.TrimSuffix(filepath.Base(path), ".toml")
			shipped := byName[b.Name]
			b.Builtin, b.System, b.Yours = system || shipped != nil, system, !system
			if shipped != nil && b.About == "" {
				b.About = shipped.About
			}
			byName[b.Name] = &b
		}
	}
	load(systemFiles(), true)
	load(userFiles(), false)
	list := make([]Block, 0, len(byName))
	for _, b := range byName {
		list = append(list, *b)
	}
	// the user's first, then the system's: their word or id wins
	rank := func(b Block) int {
		switch {
		case b.Yours:
			return 0
		case b.System:
			return 1
		}
		return 2
	}
	slices.SortFunc(list, func(x, y Block) int {
		return cmp.Or(rank(x)-rank(y), strings.Compare(x.Name, y.Name))
	})
	// added ones last: they cannot take a word or an id from the rest
	return append(list, added()...)
}

// Builtin is what the built-in blocks have, whatever the user replaced.
func Builtin() []action.Action {
	var all []action.Action
	entries, _ := builtin.ReadDir("builtin")
	for _, e := range entries {
		text, _ := builtin.ReadFile("builtin/" + e.Name())
		acts, _ := parse(text)
		all = append(all, acts...)
	}
	return all
}

// Load is what every block offers. A broken one is left out and named in
// the error; the others still work.
func Load() ([]action.Action, error) {
	var all []action.Action
	var problems []error
	for _, b := range List() {
		if b.Problem != nil {
			problems = append(problems, fmt.Errorf("block %s: %w", b.Name, b.Problem))
			continue
		}
		all = append(all, b.Actions...)
	}
	return all, errors.Join(problems...)
}

// Switch turns a built-in block off, with an empty file of its name, or on
// again. A file with anything in it is the user's own and is left alone.
func Switch(name string, on bool) error {
	i := slices.IndexFunc(List(), func(b Block) bool { return b.Name == name })
	if i < 0 {
		return fmt.Errorf("no block %q", name)
	}
	b := List()[i]
	path := filepath.Join(Dir(), name+".toml")
	switch {
	case b.Added:
		return fmt.Errorf("%s was added: `nzlauncher blocks remove %s` takes it out", name, name)
	case !b.Builtin:
		return fmt.Errorf("%s is your own block: move %s away to turn it off", name, path)
	case b.Off() == !on:
		return nil
	case b.System && on:
		return fmt.Errorf("the system turned %s off, a %s of your own brings it back", name, path)
	case b.Yours && !b.Off():
		return fmt.Errorf("%s is replaced by your own %s, which is left alone", name, path)
	case on:
		if info, err := os.Lstat(path); err != nil || info.Size() > 0 {
			return fmt.Errorf("%s is not empty, remove it yourself", path)
		}
		return os.Remove(path)
	}
	if err := os.MkdirAll(Dir(), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, nil, 0o644)
}

var grammarSlot = regexp.MustCompile(`\{(level|sentence|on|off|[^{}]*\|[^{}]*)\}`)

var cmdSlot = regexp.MustCompile(`\{(minutes|rest|level|choice|sentence|query)\}`)

// GrammarSlot is the slot in a phrase that the grammar fills instead of the
// phrase matcher, "" when there is none.
func GrammarSlot(say string) string {
	return grammarSlot.FindString(say)
}

// Asks is the phrase matcher over actions.
func Asks(acts []action.Action) *intent.Asks {
	var asks []intent.Ask
	var filled []string
	for _, a := range acts {
		var say []string
		for _, s := range a.Say {
			if slot := GrammarSlot(s); slot == "" {
				say = append(say, s)
			} else {
				filled = append(filled, strings.Replace(s, slot, strings.NewReplacer("{", " ", "}", " ", "|", " ").Replace(slot), 1))
			}
		}
		if len(say) > 0 {
			asks = append(asks, intent.Ask{ID: a.ID, Say: say})
		}
	}
	matcher := intent.NewAsks(asks)
	for _, s := range filled {
		matcher.Teach(s)
	}
	return matcher
}

func parse(text []byte) ([]action.Action, error) {
	var block struct {
		Needs   []string        `toml:"needs"`
		Actions []action.Action `toml:"action"`
	}
	read, err := toml.Decode(string(text), &block)
	if err != nil {
		return nil, err
	}
	// a misspelt careful or requires must not just be left out
	if unknown := read.Undecoded(); len(unknown) > 0 {
		return nil, fmt.Errorf("nothing is called %q, is it misspelt?", unknown[0])
	}
	for i, a := range block.Actions {
		switch {
		case a.ID == "":
			return nil, fmt.Errorf("action %d has no id", i+1)
		case (a.Cmd != "" || len(a.Steps) > 0) && a.Name == "":
			return nil, fmt.Errorf("%s has a cmd but no name", a.ID)
		case !providers.IsSource(a.List):
			return nil, fmt.Errorf("%s lists %s, which nzlauncher does not have", a.ID, a.List)
		case len(a.Words) > 0 && a.List == "" && a.Open == "":
			return nil, fmt.Errorf("%s has words but no list or open", a.ID)
		case a.Cmd == "" && len(a.Steps) == 0 && len(a.Say) == 0 && len(a.Words) == 0:
			return nil, fmt.Errorf("%s has no cmd, say or words", a.ID)
		}
		if len(a.Actions) > 0 && a.Cmd == "" && len(a.Steps) == 0 {
			return nil, fmt.Errorf("%s has actions but no cmd", a.ID)
		}
		for _, e := range a.Actions {
			if e.Name == "" || e.Cmd == "" {
				return nil, fmt.Errorf("an action of %s has no name or no cmd", a.ID)
			}
			for _, slot := range cmdSlot.FindAllString(e.Cmd, -1) {
				if !strings.Contains(a.Cmd, slot) {
					return nil, fmt.Errorf("%q of %s uses %s, which its cmd does not", e.Name, a.ID, slot)
				}
			}
		}
	}
	return block.Actions, nil
}
