package main

import (
	"fmt"

	"github.com/tuklu/nZlauncher/internal/config"
	"github.com/tuklu/nZlauncher/internal/learn"
)

// runLearning switches what has been learned between plain text and encrypted.
func runLearning(args []string) error {
	if len(args) != 1 {
		return misuse("learning", "learning takes status, encrypt or decrypt")
	}
	switch args[0] {
	case "status":
		if !learn.Sealed() {
			fmt.Println("plain", learn.EventsPath())
			return nil
		}
		return sayLearningKey()
	case "encrypt":
		if err := learn.Encrypt(); err != nil {
			return err
		}
		return sayLearningKey()
	case "decrypt":
		if err := learn.Decrypt(); err != nil {
			return err
		}
		fmt.Println("plain", learn.EventsPath())
		return nil
	}
	return misuse("learning", "no learning action %q", args[0])
}

func sayLearningKey() error {
	src, err := config.CatalogSource()
	if err != nil {
		return err
	}
	fmt.Printf("encrypted %s, key from %s\n", learn.EventsPath(), src)
	return nil
}
