package main

import (
	"fmt"
	"strings"

	"github.com/tuklu/nZlauncher/internal/blocks"
	"github.com/tuklu/nZlauncher/internal/engine"
)

func runBlocks(args []string) error {
	if len(args) == 0 {
		listBlocks()
		return nil
	}
	switch args[0] {
	case "on", "off":
		if len(args) != 2 {
			return misuse("blocks", "blocks %s takes one block", args[0])
		}
		return blocks.Switch(args[1], args[0] == "on")
	case "try":
		if len(args) < 2 {
			return misuse("blocks", "blocks try takes a sentence")
		}
		return tryAsk(strings.Join(args[1:], " "))
	}
	return misuse("blocks", "no blocks action %q", args[0])
}

func listBlocks() {
	for _, b := range blocks.List() {
		state := "built in"
		switch {
		case b.Problem != nil:
			state = "broken: " + b.Problem.Error()
		case b.Builtin && b.Off():
			state = "off"
		case b.Yours && b.Builtin:
			state = "yours, over the built-in"
		case b.Yours:
			state = "yours"
		}
		fmt.Printf("%-14s %3d  %s\n", b.Name, len(b.Actions), state)
	}
}

func tryAsk(sentence string) error {
	if id, value, ok := engine.Filled(sentence); ok {
		fmt.Printf("fills  %s with %q\n", id, value)
	}
	acts, err := blocks.Load()
	matches := blocks.Asks(acts).Match(sentence, func(string) bool { return false })
	for _, m := range matches[:min(5, len(matches))] {
		fmt.Printf("%.2f  %s\n", m.Score, m.ID)
	}
	return err
}
