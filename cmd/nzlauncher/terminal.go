package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/tuklu/nZlauncher/internal/config"
	"github.com/tuklu/nZlauncher/internal/shell"
)

// windows are the terminals the launcher and its pickers can open in, and
// what gives each a window of its own class, solid, since text behind a
// launcher makes it unreadable. The command comes after. Those without
// {class} have no way to set one, so window rules do not reach them.
var windows = []struct {
	name string
	args []string
}{
	{"ghostty", []string{"--class={class}", "--gtk-single-instance=false", "--config-file={solid}",
		"--window-padding-x=12", "--window-padding-y=10", "-e"}},
	{"kitty", []string{"--class={class}", "-o", "background_opacity=1", "-o", "window_padding_width=8",
		"-o", "confirm_os_window_close=0"}},
	{"foot", []string{"--app-id={class}", "-o", "pad=12x10"}},
	{"alacritty", []string{"--class={class}", "-o", "window.opacity=1", "-o", "window.padding={x=12,y=10}", "-e"}},
	{"wezterm", []string{"--config", "window_background_opacity=1", "--config", "enable_tab_bar=false",
		"start", "--always-new-process", "--class={class}", "--"}},
	{"konsole", []string{"--separate", "--hide-menubar", "--hide-tabbar", "-e"}},
	{"ptyxis", []string{"--standalone", "--"}},
	{"gnome-terminal", []string{"--wait", "--hide-menubar", "--"}},
	{"xterm", []string{"-class", "{class}", "-e"}},
}

// terminalWindow is a terminal running command in a window of class: the one
// config.toml's terminal names, or $TERMINAL, or the first one installed.
func terminalWindow(class string, command ...string) (*exec.Cmd, error) {
	want := loadSettings().Terminal
	if strings.Contains(want, "{cmd}") {
		quoted := make([]string, len(command))
		for i, c := range command {
			quoted[i] = shell.Quote(c)
		}
		line := strings.NewReplacer("{class}", class, "{cmd}", strings.Join(quoted, " ")).Replace(want)
		return exec.Command("sh", "-c", "exec "+line), nil
	}
	names := []string{want}
	if want == "" {
		names = []string{filepath.Base(os.Getenv("TERMINAL")), "any"}
	}
	for _, name := range names {
		for _, w := range windows {
			if name != "any" && w.name != name {
				continue
			}
			bin, err := exec.LookPath(w.name)
			if err != nil {
				continue
			}
			args := make([]string, len(w.args))
			for i, a := range w.args {
				if strings.Contains(a, "{solid}") {
					a = strings.Replace(a, "{solid}", solidConfig(), 1)
				}
				args[i] = strings.Replace(a, "{class}", class, 1)
			}
			return exec.Command(bin, append(args, command...)...), nil
		}
	}
	if want != "" {
		return nil, errors.New("terminal = \"" + want + "\" in config.toml is not installed, or not one nzlauncher knows: write how to run it, like \"" + want + " -e {cmd}\"")
	}
	return nil, errors.New("no terminal to open in: install one, set terminal in config.toml, or use interface = \"gtk\"")
}

// solidConfig undoes a see-through Ghostty theme. A plain
// --background-opacity loses to a theme pulled in with config-file, which
// Ghostty reads after the flags; a config-file given here is read after the
// theme, so it wins.
func solidConfig() string {
	path := filepath.Join(config.CacheDir(), "ghostty-solid.conf")
	const body = "background-opacity = 1\n"
	if current, err := os.ReadFile(path); err != nil || string(current) != body {
		os.MkdirAll(filepath.Dir(path), 0o700)
		os.WriteFile(path, []byte(body), 0o600)
	}
	return path
}
