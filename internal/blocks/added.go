package blocks

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/BurntSushi/toml"

	"github.com/tuklu/nZlauncher/internal/action"
	"github.com/tuklu/nZlauncher/internal/cage"
	"github.com/tuklu/nZlauncher/internal/config"
)

// Blocks from someone else live in folders of their own, apart from the
// user's, and run caged with what the user allowed each.
const addedFile = "block.toml"

var addedName = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]*$`)

func addedDir() string {
	return filepath.Join(config.Dir(), "added")
}

func accessPath() string {
	return filepath.Join(config.Dir(), "access.toml")
}

type access struct {
	Allow map[string][]string `toml:"allow"`
}

// allowed is what each added block may do; a file that cannot be read
// allows nothing.
func allowed() map[string][]string {
	var a access
	if _, err := toml.DecodeFile(accessPath(), &a); err != nil || a.Allow == nil {
		return map[string][]string{}
	}
	return a.Allow
}

func added() []Block {
	files, _ := filepath.Glob(filepath.Join(addedDir(), "*", addedFile))
	allow := allowed()
	var list []Block
	for _, path := range files {
		dir := filepath.Dir(path)
		if !addedName.MatchString(filepath.Base(dir)) {
			continue
		}
		b := readAdded(path)
		b.Name, b.Added, b.Allow = filepath.Base(dir), true, allow[filepath.Base(dir)]
		if b.Problem == nil && !cage.Available() && !slices.Contains(b.Allow, "all") {
			b.Problem = errors.New("needs bubblewrap (bwrap) to run it safely")
		}
		for i := range b.Actions {
			a := &b.Actions[i]
			// under its own name, it cannot speak for "shutdown"
			a.ID, a.Dir, a.Allow = b.Name+"/"+a.ID, dir, b.Allow
			// and it says whose it is, a "Firefox" of its own is not the app
			a.Group, a.Hint = "", b.Name+" block"
		}
		list = append(list, b)
	}
	return list
}

func readAdded(path string) Block {
	text, err := os.ReadFile(path)
	if err != nil {
		return Block{Problem: err}
	}
	var head struct {
		Needs []string `toml:"needs"`
	}
	b := Block{}
	if b.Actions, b.Problem = parse(text); b.Problem != nil {
		return b
	}
	if _, b.Problem = toml.Decode(string(text), &head); b.Problem != nil {
		return b
	}
	for _, a := range b.Actions {
		if len(a.Steps) > 0 || a.Undo != "" {
			b.Problem = fmt.Errorf("%s has steps or undo, which would run outside the sandbox", a.ID)
			return b
		}
	}
	b.Needs = head.Needs
	for _, n := range b.Needs {
		if !cage.Known(n) {
			b.Problem = fmt.Errorf("needs %q, which nzlauncher does not know", n)
		}
	}
	return b
}

// Inspect reads a block to add, a .toml file or a folder with a block.toml
// and what it runs, without adding it.
func Inspect(path string) (Block, error) {
	info, err := os.Stat(path)
	if err != nil {
		return Block{}, err
	}
	full, err := filepath.Abs(path)
	if err != nil {
		return Block{}, err
	}
	name, file := strings.TrimSuffix(filepath.Base(full), ".toml"), full
	if info.IsDir() {
		file = filepath.Join(full, addedFile)
	}
	if !addedName.MatchString(name) {
		return Block{}, fmt.Errorf("%q: a block's name is lowercase letters, digits, - and _", name)
	}
	b := readAdded(file)
	b.Name, b.Added = name, true
	if b.Problem != nil {
		return b, fmt.Errorf("block %s: %w", name, b.Problem)
	}
	if i := slices.IndexFunc(List(), func(o Block) bool { return o.Name == name && !o.Added }); i >= 0 {
		return b, fmt.Errorf("there is a block called %s already, rename the new one", name)
	}
	return b, nil
}

// Add copies the block at path in, allowed nothing yet. Adding one again
// replaces it and takes back what it was allowed.
func Add(path string) (Block, error) {
	b, err := Inspect(path)
	if err != nil {
		return b, err
	}
	if err := os.MkdirAll(addedDir(), 0o755); err != nil {
		return b, err
	}
	fresh, err := os.MkdirTemp(addedDir(), ".new-")
	if err != nil {
		return b, err
	}
	defer os.RemoveAll(fresh)
	if err := copyBlock(path, fresh); err != nil {
		return b, err
	}
	if err := Allow(b.Name, nil); err != nil {
		return b, err
	}
	dir := filepath.Join(addedDir(), b.Name)
	if err := os.RemoveAll(dir); err != nil {
		return b, err
	}
	return b, os.Rename(fresh, dir)
}

func copyBlock(from, to string) error {
	from, err := filepath.EvalSymlinks(from)
	if err != nil {
		return err
	}
	info, err := os.Stat(from)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return copyFile(from, filepath.Join(to, addedFile), 0o644)
	}
	return filepath.WalkDir(from, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(from, path)
		if err != nil {
			return err
		}
		switch {
		case d.IsDir() && d.Name() == ".git":
			return fs.SkipDir
		case d.IsDir():
			return os.MkdirAll(filepath.Join(to, rel), 0o755)
		case !d.Type().IsRegular():
			// a link could bring a private file into the block's folder
			return fmt.Errorf("%s is not a plain file", rel)
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		return copyFile(path, filepath.Join(to, rel), info.Mode().Perm())
	})
}

func copyFile(from, to string, mode fs.FileMode) error {
	text, err := os.ReadFile(from)
	if err != nil {
		return err
	}
	return os.WriteFile(to, text, mode)
}

// Allow sets what an added block may do, all of it at once.
func Allow(name string, needs []string) error {
	for _, n := range needs {
		if !cage.Known(n) {
			return fmt.Errorf("no permission %q", n)
		}
	}
	a := access{Allow: allowed()}
	if a.Allow[name] = needs; len(needs) == 0 {
		delete(a.Allow, name)
	}
	var text strings.Builder
	text.WriteString("# What added blocks may do. `nzlauncher blocks allow` writes this file.\n[allow]\n")
	for _, block := range slices.Sorted(maps.Keys(a.Allow)) {
		fmt.Fprintf(&text, "%s = [\"%s\"]\n", block, strings.Join(a.Allow[block], `", "`))
	}
	if err := os.MkdirAll(config.Dir(), 0o755); err != nil {
		return err
	}
	return os.WriteFile(accessPath(), []byte(text.String()), 0o644)
}

// IsAdded reports whether name is a block that was added.
func IsAdded(name string) bool {
	return slices.ContainsFunc(added(), func(b Block) bool { return b.Name == name })
}

// Remove deletes an added block and what it was allowed.
func Remove(name string) error {
	if !IsAdded(name) {
		return fmt.Errorf("no added block %q", name)
	}
	if err := os.RemoveAll(filepath.Join(addedDir(), name)); err != nil {
		return err
	}
	return Allow(name, nil)
}

// Runs is what an entry does, for reading before it is added.
func Runs(a action.Action) []string {
	var runs []string
	for _, command := range []string{a.Cmd, a.List, a.Tells} {
		if command != "" {
			runs = append(runs, command)
		}
	}
	for _, e := range a.Actions {
		runs = append(runs, e.Cmd)
	}
	if a.Open != "" {
		runs = append(runs, "opens: "+a.Open)
	}
	return runs
}
