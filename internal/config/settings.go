package config

import (
	"cmp"
	_ "embed"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"

	"github.com/BurntSushi/toml"
)

// Written to config.toml on first run, every line commented, so the file
// documents every setting without overriding the defaults below.
//
//go:embed config.toml
var configTemplate []byte

// Settings is config.toml. Every key is optional; ConfigDefaults fills the rest.
type Settings struct {
	Interface string `toml:"interface"`
	GtkMode   string `toml:"gtk_mode"`
	// the terminal the "tui" interface and the pickers open in, by name or as a
	// command with {class} and {cmd}; "" is the first one found
	Terminal    string `toml:"terminal"`
	IconLibrary string `toml:"icon_library"`
	// a folder in themes/, "" is theme/
	Theme string `toml:"theme"`
	// what Backspace on an empty box sounds like: "off", "system" or a file
	ErrorSound string `toml:"error_sound"`

	Wallpaper struct {
		Dir string `toml:"dir"`
		Cmd string `toml:"cmd"`
	} `toml:"wallpaper"`

	Search struct {
		URL string `toml:"url"`
	} `toml:"search"`

	Files struct {
		Roots   []string `toml:"roots"`
		Exclude []string `toml:"exclude"`
	} `toml:"files"`

	// the language model on this machine, behind an OpenAI style API
	AI struct {
		URL   string `toml:"url"`
		Model string `toml:"model"`
	} `toml:"ai"`

	Providers map[string]bool `toml:"providers"`
	Fallbacks map[string]bool `toml:"fallbacks"`
	// "gnome" and "krunner": answer in the desktop's own search, on unless false
	SearchIn map[string]bool `toml:"search_in"`
	// capability -> backend, over what is detected: wifi = "iwd"
	Backends map[string]string `toml:"backends"`
	// command -> template, over what is detected: terminal = "foot -e {cmd}"
	Commands map[string]string `toml:"commands"`

	Catalog struct {
		// where an encrypted catalog's key comes from, see vault
		Key string `toml:"key"`
	} `toml:"catalog"`
}

// The [settings] block catalog.toml carried before config.toml existed.
type legacySettings struct {
	Interface    string `toml:"interface"`
	GtkMode      string `toml:"gtk_mode"`
	IconLibrary  string `toml:"icon_library"`
	WallpaperDir string `toml:"wallpaper_dir"`
	WallpaperCmd string `toml:"wallpaper_cmd"`
}

func ConfigPath() string {
	return filepath.Join(Dir(), "config.toml")
}

// SettingsFiles are the files settings come from, the user's last.
func SettingsFiles() []string {
	var files []string
	for _, d := range SystemDirs() {
		files = append([]string{filepath.Join(d, "config.toml")}, files...)
	}
	return append(files, CatalogPath(), ConfigPath())
}

// LoadSettings reads config.toml over any legacy [settings] in catalog.toml,
// and both over the system's. A missing config.toml is written as a commented
// template.
func LoadSettings() (Settings, error) {
	var s Settings
	for _, d := range slices.Backward(SystemDirs()) {
		path := filepath.Join(d, "config.toml")
		before := s
		before.Providers, before.Fallbacks = maps.Clone(s.Providers), maps.Clone(s.Fallbacks)
		before.SearchIn = maps.Clone(s.SearchIn)
		before.Backends, before.Commands = maps.Clone(s.Backends), maps.Clone(s.Commands)
		if _, err := toml.DecodeFile(path, &s); err != nil && !errors.Is(err, fs.ErrNotExist) {
			s = before // the user cannot fix it, so it does not stop theirs
		}
	}

	var legacy struct {
		Settings legacySettings `toml:"settings"`
	}
	if _, err := toml.DecodeFile(CatalogPath(), &legacy); err == nil {
		l := legacy.Settings
		s.Interface, s.GtkMode = cmp.Or(l.Interface, s.Interface), cmp.Or(l.GtkMode, s.GtkMode)
		s.IconLibrary = cmp.Or(l.IconLibrary, s.IconLibrary)
		s.Wallpaper.Dir, s.Wallpaper.Cmd = cmp.Or(l.WallpaperDir, s.Wallpaper.Dir), cmp.Or(l.WallpaperCmd, s.Wallpaper.Cmd)
	}

	path := ConfigPath()
	if _, err := os.Stat(path); errors.Is(err, fs.ErrNotExist) {
		os.MkdirAll(filepath.Dir(path), 0o755)
		os.WriteFile(path, configTemplate, 0o644)
	}
	if err := readUsers(path, &s); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return s, fmt.Errorf("config: %w", err)
	}
	return s, nil
}

// readUsers reads each key on its own: a bad one is left out and named, the
// others count.
func readUsers(path string, s *Settings) error {
	var keys map[string]toml.Primitive
	file, err := toml.DecodeFile(path, &keys)
	if err != nil {
		return err
	}
	var problems []error
	fields := reflect.ValueOf(s).Elem()
	for i := range fields.NumField() {
		field, key := fields.Field(i), fields.Type().Field(i).Tag.Get("toml")
		value, set := keys[key]
		if !set {
			continue
		}
		if err := file.PrimitiveDecode(value, reflect.New(field.Type()).Interface()); err != nil {
			problems = append(problems, fmt.Errorf("%s: %w", key, err))
			continue
		}
		file.PrimitiveDecode(value, field.Addr().Interface())
	}
	return errors.Join(problems...)
}

// Set writes one setting of config.toml that is not in a [section], in the
// line that has it or its commented default. The rest of the file stays.
func Set(key, value string) error {
	if _, err := LoadSettings(); err != nil {
		return err // also writes the template when there is no file
	}
	text, err := os.ReadFile(ConfigPath())
	if err != nil {
		return err
	}
	lines := strings.Split(string(text), "\n")
	section := slices.IndexFunc(lines, func(l string) bool { return strings.HasPrefix(strings.TrimSpace(l), "[") })
	if section < 0 {
		section = len(lines)
	}
	setting := func(l string) bool {
		name, _, ok := strings.Cut(l, "=")
		return ok && strings.TrimSpace(name) == key
	}
	line := fmt.Sprintf("%s = %q", key, value)
	at := slices.IndexFunc(lines[:section], setting)
	if at < 0 {
		at = slices.IndexFunc(lines[:section], func(l string) bool { return setting(strings.TrimPrefix(l, "#")) })
	}
	if at < 0 {
		lines = slices.Insert(lines, section, line, "")
	} else {
		lines[at] = line
	}
	return os.WriteFile(ConfigPath(), []byte(strings.Join(lines, "\n")), 0o644)
}

// UI is "tui" unless set to "gtk".
func (s Settings) UI() string {
	if s.Interface == "gtk" {
		return "gtk"
	}
	return "tui"
}

// GTKMode is "overlay" (layer-shell surface above everything) unless set to
// "window" (a normal toplevel managed by the compositor).
func (s Settings) GTKMode() string {
	if s.GtkMode == "window" {
		return "window"
	}
	return "overlay"
}

// Wallpapers default to ~/Pictures/Wallpapers, set with swaybg.
func (s Settings) Wallpapers() (dir, cmd string) {
	dir, cmd = s.Wallpaper.Dir, s.Wallpaper.Cmd
	if dir == "" {
		dir = "~/Pictures/Wallpapers"
	}
	if cmd == "" {
		cmd = "swaybg -m fill -i"
	}
	return ExpandHome(dir), cmd
}

// SearchURL has %s where the escaped query goes.
func (s Settings) SearchURL() string {
	if s.Search.URL != "" {
		return s.Search.URL
	}
	return "https://www.google.com/search?q=%s"
}

// LocalAI is Ollama's address unless set, and "" for its first model.
func (s Settings) LocalAI() (url, model string) {
	return cmp.Or(s.AI.URL, "http://127.0.0.1:11434/v1"), s.AI.Model
}

// Provider and Fallback are on unless config.toml sets them false.
func (s Settings) Provider(name string) bool {
	on, set := s.Providers[name]
	return !set || on
}

func (s Settings) Fallback(name string) bool {
	on, set := s.Fallbacks[name]
	return !set || on
}

// FileRoots and FileExclude are nil when unset, so the index keeps its defaults.
func (s Settings) FileRoots() []string {
	var roots []string
	for _, r := range s.Files.Roots {
		roots = append(roots, ExpandHome(r))
	}
	return roots
}
