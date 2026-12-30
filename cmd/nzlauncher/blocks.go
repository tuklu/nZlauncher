package main

import (
	"bufio"
	"fmt"
	"os"
	"slices"
	"strings"
	"unicode"

	"github.com/tuklu/nZlauncher/internal/blocks"
	"github.com/tuklu/nZlauncher/internal/cage"
	"github.com/tuklu/nZlauncher/internal/engine"
	"github.com/tuklu/nZlauncher/internal/prompt"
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
	case "add":
		if len(args) != 2 {
			return misuse("blocks", "blocks add takes one file or folder")
		}
		return addBlock(args[1])
	case "allow":
		if len(args) < 2 {
			return misuse("blocks", "blocks allow takes an added block and what it may do")
		}
		if !blocks.IsAdded(args[1]) {
			return fmt.Errorf("no added block %q", args[1])
		}
		return blocks.Allow(args[1], args[2:])
	case "remove":
		if len(args) != 2 {
			return misuse("blocks", "blocks remove takes one added block")
		}
		return blocks.Remove(args[1])
	}
	return misuse("blocks", "no blocks action %q", args[0])
}

func listBlocks() {
	for _, b := range blocks.List() {
		state := "built in"
		switch {
		case b.Problem != nil:
			state = "broken: " + b.Problem.Error()
		case b.Added:
			state = "added, may use: " + orNothing(b.Allow)
			if refused := slices.DeleteFunc(slices.Clone(b.Needs), func(n string) bool { return slices.Contains(b.Allow, n) }); len(refused) > 0 {
				state += "; refused: " + strings.Join(refused, ", ")
			}
		case b.Builtin && b.Off():
			state = "off"
		case b.System:
			state = "from the system"
		case b.Yours && b.Builtin:
			state = "yours, over the built-in"
		case b.Yours:
			state = "yours"
		}
		fmt.Printf("%-14s %3d  %s\n", b.Name, len(b.Actions), state)
	}
}

func orNothing(needs []string) string {
	if len(needs) == 0 {
		return "nothing"
	}
	return strings.Join(needs, ", ")
}

// addBlock shows what a block runs, takes it in and asks for each thing it
// needs. Without a terminal to ask on it is allowed nothing.
func addBlock(path string) error {
	b, err := blocks.Inspect(path)
	if err != nil {
		return err
	}
	fmt.Printf("%s runs:\n", b.Name)
	for _, a := range b.Actions {
		for _, command := range blocks.Runs(a) {
			fmt.Printf("  %-18s %s\n", printable(a.ID), printable(command))
		}
	}
	if _, err := blocks.Add(path); err != nil {
		return err
	}
	var allow []string
	if len(b.Needs) > 0 && prompt.OnTerminal() {
		fmt.Println("\nIt asks for:")
		answers := bufio.NewReader(os.Stdin)
		for _, need := range cage.Needs {
			if !slices.Contains(b.Needs, need.Name) {
				continue
			}
			fmt.Printf("  %s: %s. Allow? [y/N] ", need.Name, need.Means)
			if line, _ := answers.ReadString('\n'); strings.EqualFold(strings.TrimSpace(line), "y") {
				allow = append(allow, need.Name)
			}
		}
		if err := blocks.Allow(b.Name, allow); err != nil {
			return err
		}
	}
	fmt.Printf("\nadded %s, it may use: %s\n", b.Name, orNothing(allow))
	if len(b.Needs) > len(allow) {
		fmt.Printf("change it with: nzlauncher blocks allow %s %s\n", b.Name, strings.Join(b.Needs, " "))
	}
	return nil
}

// printable keeps a command from hiding itself with terminal codes.
func printable(s string) string {
	return strings.Map(func(r rune) rune {
		if r == '\n' {
			return ' '
		}
		if !unicode.IsPrint(r) {
			return '\uFFFD'
		}
		return r
	}, s)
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
