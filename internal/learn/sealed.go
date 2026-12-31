package learn

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/tuklu/nZlauncher/internal/config"
	"github.com/tuklu/nZlauncher/internal/vault"
)

func plainPath() string  { return filepath.Join(dataDir(), "events.jsonl") }
func sealedPath() string { return filepath.Join(dataDir(), "events.enc") }

func plainFrecency() string  { return filepath.Join(dataDir(), "frecency.json") }
func sealedFrecency() string { return plainFrecency() + ".enc" }

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// Sealed reports whether the learning log is encrypted.
func Sealed() bool { return exists(sealedPath()) }

// Handoff gives an event to the daemon, which has the key open already. The
// server package sets it.
var Handoff = func(Event) error { return errors.New("no daemon") }

// opened keeps the last log's key, or why it stayed shut, so a refused
// passphrase is not asked for again on every key pressed.
var opened struct {
	sync.Mutex
	first string
	log   *vault.Log
	err   error
}

func openLog() (*vault.Log, error) {
	f, err := os.Open(sealedPath())
	if err != nil {
		return nil, err
	}
	defer f.Close()
	first, err := bufio.NewReader(f).ReadString('\n')
	if err != nil {
		return nil, fmt.Errorf("the learning log is damaged: %w", err)
	}
	first = strings.TrimSuffix(first, "\n")
	opened.Lock()
	defer opened.Unlock()
	if opened.first == first {
		return opened.log, opened.err
	}
	src, err := config.CatalogSource()
	if err != nil {
		return nil, err
	}
	opened.first = first
	opened.log, opened.err = vault.OpenLog(first, src)
	if opened.err != nil {
		fmt.Fprintln(os.Stderr, "nzlauncher: the learning log stays shut:", opened.err)
	}
	return opened.log, opened.err
}

// Unlock opens the log's key, for a caller about to use the same one.
func Unlock() error {
	_, err := openLog()
	return err
}

// Encrypt turns what has been learned into files only nzlauncher opens.
func Encrypt() error {
	if Sealed() {
		return errors.New("what was learned is encrypted already")
	}
	if exists(config.SealedCatalogPath()) {
		// the same key opens both, so it has to be the right one
		if _, err := config.CatalogText(); err != nil {
			return err
		}
	}
	src, err := config.CatalogSource()
	if err != nil {
		return err
	}
	log, err := vault.NewLog(src)
	if err != nil {
		return err
	}
	plain, err := os.ReadFile(plainPath())
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	lines, err := sealLines(log, plain)
	if err != nil {
		return err
	}
	baseline, err := os.ReadFile(plainFrecency())
	if err == nil {
		sealed, err := vault.Seal(baseline, src)
		if err != nil {
			return err
		}
		if err := writeWhole(sealedFrecency(), sealed); err != nil {
			return err
		}
	}
	if err := writeWhole(sealedPath(), append([]byte(log.Header+"\n"), lines...)); err != nil {
		return err
	}
	// new picks go to the encrypted log from here on; bring along any that
	// were written to the plain one meanwhile
	if late, err := os.ReadFile(plainPath()); err == nil && len(late) > len(plain) {
		lines, err := sealLines(log, late[len(plain):])
		if err != nil {
			return err
		}
		if err := appendTo(sealedPath(), lines); err != nil {
			return err
		}
	}
	for _, path := range []string{plainPath(), plainFrecency()} {
		if err := vault.Wipe(path); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	return nil
}

func sealLines(log *vault.Log, plain []byte) ([]byte, error) {
	var out bytes.Buffer
	for line := range bytes.SplitSeq(plain, []byte{'\n'}) {
		if len(line) == 0 {
			continue
		}
		sealed, err := log.Seal(line)
		if err != nil {
			return nil, err
		}
		out.WriteString(sealed + "\n")
	}
	return out.Bytes(), nil
}

// Decrypt goes back to plain files, which only the user can read.
func Decrypt() error {
	if !Sealed() {
		return errors.New("what was learned is not encrypted")
	}
	for _, path := range []string{plainPath(), plainFrecency()} {
		if exists(path) {
			return fmt.Errorf("%s exists: move it away first", path)
		}
	}
	log, err := openLog()
	if err != nil {
		return err
	}
	data, err := os.ReadFile(sealedPath())
	if err != nil {
		return err
	}
	var out bytes.Buffer
	for i, line := range bytes.Split(bytes.TrimSuffix(data, []byte{'\n'}), []byte{'\n'}) {
		if i == 0 {
			continue // the header
		}
		plain, err := log.Open(line)
		if err != nil {
			return fmt.Errorf("line %d of %s: %w", i+1, sealedPath(), err)
		}
		out.Write(append(plain, '\n'))
	}
	if exists(sealedFrecency()) {
		baseline, err := frecencyText()
		if err != nil {
			return err
		}
		if err := writeWhole(plainFrecency(), baseline); err != nil {
			return err
		}
	}
	if err := writeWhole(plainPath(), out.Bytes()); err != nil {
		return err
	}
	if err := os.Remove(sealedPath()); err != nil {
		return err
	}
	if err := os.Remove(sealedFrecency()); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

func frecencyText() ([]byte, error) {
	sealed, err := os.ReadFile(sealedFrecency())
	if err != nil {
		return os.ReadFile(plainFrecency())
	}
	src, err := config.CatalogSource()
	if err != nil {
		return nil, err
	}
	return vault.Open(sealed, src)
}

// Append writes one event to the log as it is.
func Append(e Event) error {
	line, err := json.Marshal(e)
	if err != nil {
		return err
	}
	if Sealed() {
		log, err := openLog()
		if err != nil {
			return err
		}
		sealed, err := log.Seal(line)
		if err != nil {
			return err
		}
		line = []byte(sealed)
	}
	if err := os.MkdirAll(dataDir(), 0o700); err != nil {
		return err
	}
	return appendTo(eventsPath(), append(line, '\n'))
}

func appendTo(path string, data []byte) error {
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	// logs from before 0.4.8 could be read by other users
	if info, err := f.Stat(); err == nil && info.Mode().Perm()&0o077 != 0 {
		f.Chmod(0o600)
	}
	_, err = f.Write(data)
	return err
}

// writeWhole replaces a file in one step, readable by the user alone.
func writeWhole(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".learned-*") // made 0600
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, werr := tmp.Write(data)
	if err := errors.Join(werr, tmp.Sync(), tmp.Close()); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
