package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"syscall"

	"github.com/tuklu/nZlauncher/internal/prompt"
	"github.com/tuklu/nZlauncher/internal/shell"
	"github.com/tuklu/nZlauncher/internal/voice"
)

func runListen(args []string) error {
	print := len(args) == 1 && args[0] == "--print"
	if len(args) > 0 && !print {
		return misuse("listen", "listen takes nothing or --print")
	}
	done, first := voice.TakeTurn()
	if !first {
		return nil
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	terminal := prompt.OnTerminal()
	// from a key there is no terminal to say it on
	notify := func(text string) {
		if !terminal && !print {
			exec.Command("notify-send", "-u", "low", "-t", "2000", "nZlauncher", text).Run()
		}
	}
	text, err := voice.Listen(ctx, func(words string) {
		if words == "" {
			go notify("Listening")
			// bar toggles: one left open would close on the words
			if !print && shell.LauncherOnScreen() {
				runBar("")
			}
			words = "listening"
		}
		if terminal {
			fmt.Fprintf(os.Stderr, "\r\033[K%s", words)
		}
	})
	done()
	if terminal {
		fmt.Fprint(os.Stderr, "\r\033[K")
	}
	if err != nil {
		notify(err.Error())
		return err
	}
	if print {
		fmt.Println(text)
		return nil
	}
	return runBar(text)
}

func runVoice(args []string) error {
	if len(args) != 1 || args[0] != "setup" {
		return misuse("voice", "voice takes setup")
	}
	return voice.Setup(os.Stdout)
}
