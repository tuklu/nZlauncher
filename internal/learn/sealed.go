package learn

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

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
	again time.Time // when to try after err, zero for not at all
}

// tryAgainAfter is for a keyring that is not up yet at login, or a key file
// that came back.
const tryAgainAfter = 30 * time.Second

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
	if opened.first == first && (opened.err == nil || opened.again.IsZero() || time.Now().Before(opened.again)) {
		return opened.log, opened.err
	}
	src, err := config.CatalogSource()
	if err != nil {
		return nil, err
	}
	opened.first, opened.again = first, time.Time{}
	opened.log, opened.err = vault.OpenLog(first, src)
	if opened.err != nil {
		if !vault.WouldAsk(src, opened.err) {
			opened.again = time.Now().Add(tryAgainAfter)
		}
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

// Decrypt goes back to plain files, which only the user can read. It says how
// many lines were damaged and left out: the key was right for the rest.
func Decrypt() (damaged int, err error) {
	if !Sealed() {
		return 0, errors.New("what was learned is not encrypted")
	}
	for _, path := range []string{plainPath(), plainFrecency()} {
		if exists(path) {
			return 0, fmt.Errorf("%s exists: move it away first", path)
		}
	}
	log, err := openLog()
	if err != nil {
		return 0, err
	}
	open := func(lines []byte) []byte {
		var out bytes.Buffer
		for line := range bytes.SplitSeq(lines, []byte{'\n'}) {
			if len(line) == 0 {
				continue
			}
			plain, err := log.Open(line)
			if err != nil {
				damaged++
				continue
			}
			out.Write(append(plain, '\n'))
		}
		return out.Bytes()
	}
	data, err := os.ReadFile(sealedPath())
	if err != nil {
		return 0, err
	}
	first, whole := bytes.IndexByte(data, '\n')+1, bytes.LastIndexByte(data, '\n')+1
	if exists(sealedFrecency()) {
		baseline, err := frecencyText()
		if err != nil {
			return 0, err
		}
		if err := writeWhole(plainFrecency(), baseline); err != nil {
			return 0, err
		}
	}
	if err := writeWhole(plainPath(), open(data[first:whole])); err != nil {
		return 0, err
	}
	// picks made meanwhile went to the encrypted log
	late, err := os.ReadFile(sealedPath())
	if err != nil {
		return 0, err
	}
	if err := appendTo(plainPath(), open(late[whole:])); err != nil {
		return 0, err
	}
	if err := os.Remove(sealedPath()); err != nil {
		return 0, err
	}
	if err := os.Remove(sealedFrecency()); err != nil && !os.IsNotExist(err) {
		return 0, err
	}
	return damaged, nil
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
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	// logs from before 0.4.8 could be read by other users
	if info, err := f.Stat(); err == nil && info.Mode().Perm()&0o077 != 0 {
		f.Chmod(0o600)
	}
	// a line cut short by a crash must not take the next one with it
	if end, err := f.Seek(-1, io.SeekEnd); err == nil {
		last := []byte{0}
		if f.ReadAt(last, end); last[0] != '\n' {
			data = append([]byte{'\n'}, data...)
		}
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
