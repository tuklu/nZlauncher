package main

import (
	"fmt"
	"os/exec"
	"strings"

	"github.com/tuklu/nZlauncher/internal/engine"
	"github.com/tuklu/nZlauncher/internal/understand"
)

// runUnderstand opens the launcher again with what a local model makes of a
// sentence. Nothing is run: what it found is there to be picked.
func runUnderstand(sentence string) error {
	if sentence == "" {
		return misuse("understand", "understand takes a sentence")
	}
	known, err := engine.Sentences()
	if err != nil {
		return err
	}
	url, model := loadSettings().LocalAI()
	said, err := understand.Reword(url, model, sentence, known)
	if err == nil && (said == "" || !engine.Knows(said)) {
		err = fmt.Errorf("nothing here does %q", sentence)
	}
	if err != nil {
		exec.Command("notify-send", "Not understood", err.Error()).Run()
		return err
	}
	return runBar(strings.ToLower(said))
}
