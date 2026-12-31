// Package cage runs commands from blocks other people wrote inside
// bubblewrap. A caged command sees the installed programs and its block's own
// folder; everything else has to be allowed.
package cage

import (
	"os/exec"
	"slices"
	"strings"

	"github.com/tuklu/nZlauncher/internal/action"
	"github.com/tuklu/nZlauncher/internal/shell"
)

// Need is something a block can ask for.
type Need struct {
	Name, Means string
}

const everything = "all"

var Needs = []Need{
	{"network", "the internet, and servers on this computer"},
	{"files", "read your home folder, private keys included"},
	{"desktop", "your windows, clipboard and notifications; it can start programs with it, so only if you trust it"},
	{"power", "system services: shut down, sleep, mounts"},
	{everything, "no sandbox, whatever you can do"},
}

func Known(need string) bool {
	return slices.ContainsFunc(Needs, func(n Need) bool { return n.Name == need })
}

func Available() bool {
	_, err := exec.LookPath("bwrap")
	return err == nil
}

// Variables a command may need; the rest, tokens among them, stays outside.
var always = []string{"PATH", "HOME", "USER", "LANG", "TERM"}
var forDesktop = []string{"XDG_RUNTIME_DIR", "WAYLAND_DISPLAY", "DISPLAY", "DBUS_SESSION_BUS_ADDRESS", "XDG_CURRENT_DESKTOP",
	"HYPRLAND_INSTANCE_SIGNATURE", "SWAYSOCK", "NIRI_SOCKET"}

// Command is what running a really runs: its own command, caged when it is
// from an added block. Only filling the launcher's box needs no cage.
func Command(a action.Action) string {
	if _, refills := a.Refill(); a.Dir == "" || a.Cmd == "" || refills {
		return a.Cmd
	}
	return Wrap(a.Cmd, a.Dir, a.Allow)
}

// Caged is a with everything it can run as Command makes it.
func Caged(a action.Action) action.Action {
	a.Cmd = Command(a)
	if a.Dir == "" {
		return a
	}
	return a.WithExtras(func(e action.Extra) action.Extra {
		e.Cmd = Wrap(e.Cmd, a.Dir, a.Allow)
		return e
	})
}

// Wrap is the shell command that runs script in the cage, from the block's
// folder. The script gets the arguments the command is given.
func Wrap(script, dir string, allow []string) string {
	if slices.Contains(allow, everything) {
		return "cd " + shell.Quote(dir) + " && sh -c " + shell.Quote(script) + ` sh "$@"`
	}
	args := []string{"bwrap", "--unshare-all", "--new-session", "--die-with-parent", "--clearenv",
		"--proc /proc", "--dev /dev", "--tmpfs /tmp"}
	readable := func(paths ...string) {
		for _, p := range paths {
			args = append(args, "--ro-bind-try "+p+" "+p)
		}
	}
	keep := func(vars []string) {
		for _, v := range vars {
			args = append(args, "${"+v+":+--setenv "+v+` "$`+v+`"}`)
		}
	}
	readable("/usr", "/bin", "/sbin", "/lib", "/lib64", "/etc", "/opt", "/nix/store", "/gnu/store", "/run/current-system", "/sys")
	keep(always)
	if slices.Contains(allow, "files") {
		readable(`"$HOME"`)
	}
	if slices.Contains(allow, "network") {
		args = append(args, "--share-net")
		readable("/run/systemd/resolve", "/run/NetworkManager", "/run/resolvconf")
	}
	if slices.Contains(allow, "desktop") {
		readable(`"$XDG_RUNTIME_DIR"`, "/tmp/.X11-unix")
		keep(forDesktop)
	}
	if slices.Contains(allow, "power") {
		readable("/run/dbus", "/run/systemd")
	}
	folder := shell.Quote(dir)
	args = append(args, "--ro-bind "+folder+" "+folder, "--chdir "+folder, "sh -c "+shell.Quote(script)+` sh "$@"`)
	return strings.Join(args, " ")
}
