package main

import (
	"errors"
	"os"
	"os/exec"
	"strconv"

	"github.com/tuklu/nZlauncher/internal/engine"
)

// deepest stops a routine that names itself as a step.
const deepest = 4

// runDo does what each sentence says, one after the other. It stops at the
// first one that is not clear or fails.
func runDo(sentences []string) error {
	if len(sentences) == 0 {
		return misuse("do", "do takes at least one sentence")
	}
	depth, _ := strconv.Atoi(os.Getenv("NZ_DO"))
	if depth >= deepest {
		return errors.New("a routine has itself as a step")
	}
	for _, sentence := range sentences {
		a, err := engine.Do(sentence)
		if err != nil {
			return err
		}
		cmd := exec.Command("sh", "-c", a.Cmd)
		cmd.Env = append(os.Environ(), "NZ_DO="+strconv.Itoa(depth+1))
		cmd.Stderr = os.Stderr
		if a.Group == "app" || a.Terminal {
			err = cmd.Start() // it runs until it is closed
		} else {
			err = cmd.Run()
		}
		if err != nil {
			return err
		}
	}
	return nil
}
