package main

import (
	"fmt"
	"github.com/tuklu/nZlauncher/internal/compositor"
	"os"
	"os/exec"
	"regexp"

	"github.com/tuklu/nZlauncher/internal/identity"
	"github.com/tuklu/nZlauncher/internal/server"
	"github.com/tuklu/nZlauncher/internal/shell"
)

// SUPER+SPACE toggles the launcher: close it if open, otherwise open it.
func runBar(initial string) error {
	self, err := os.Executable()
	if err != nil {
		self = "nzlauncher"
	}

	if loadSettings().UI() == "gtk" {
		// a resident face shows and hides itself; only the first press starts it
		focused := focusedClass()
		if server.ToggleFace(initial, focused) == nil {
			return nil
		}
		gtkBin, err := gtkBinary()
		if err != nil {
			return fmt.Errorf("interface = \"gtk\" needs nzlauncher-gtk: %w", err)
		}
		cmd := exec.Command(gtkBin, "--resident", initial)
		cmd.Env = append(os.Environ(), "NZ_FOCUSED="+focused)
		return shell.StartDetached(cmd)
	}

	// open already: its terminal has the class or the command in its own
	running := regexp.QuoteMeta(identity.TUIClass) + "|" + regexp.QuoteMeta(self) + " tui( |$)"
	if exec.Command("pkill", "-f", running).Run() == nil {
		return nil
	}
	cmd, err := terminalWindow(identity.TUIClass, self, "tui", initial)
	if err != nil {
		return err
	}
	cmd.Env = append(os.Environ(), "NZ_FOCUSED="+focusedClass())
	return shell.StartDetached(cmd)
}

// The window the user came from, captured before the launcher takes focus:
// context for ranking and the event log.
func focusedClass() string {
	w, _ := compositor.Focused()
	return w.Class
}
