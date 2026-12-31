package learn

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/tuklu/nZlauncher/internal/action"
)

// What was learned is kept through encrypt, a new pick, and decrypt, and is
// never readable in between.
func TestEncryptedLearning(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "config"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(home, "data"))
	pick := func(id, q string) {
		t.Helper()
		if err := Record(action.Action{ID: id}, q); err != nil {
			t.Fatal(err)
		}
	}
	learned := func(when string, want ...string) {
		t.Helper()
		events := LoadEvents()
		if len(events) != len(want) {
			t.Fatalf("%s: %d events, want %d", when, len(events), len(want))
		}
		for i, e := range events {
			if e.Query != want[i] {
				t.Errorf("%s: %q, want %q", when, e.Query, want[i])
			}
		}
		if Stats(events)["old"].Hits != 7 {
			t.Errorf("%s: the counts from before the log are gone", when)
		}
	}
	os.MkdirAll(dataDir(), 0o700)
	os.WriteFile(plainFrecency(), []byte(`{"old":{"hits":7,"last":1}}`), 0o600)
	pick("one", "a private wish")

	if err := Encrypt(); err != nil {
		t.Fatal(err)
	}
	learned("encrypted", "a private wish")
	pick("two", "another wish")
	learned("after a pick", "a private wish", "another wish")

	files, _ := os.ReadDir(dataDir())
	for _, f := range files {
		data, _ := os.ReadFile(filepath.Join(dataDir(), f.Name()))
		if bytes.Contains(data, []byte("wish")) || bytes.Contains(data, []byte("old")) {
			t.Errorf("%s is readable", f.Name())
		}
		if info, _ := f.Info(); info.Mode().Perm() != 0o600 {
			t.Errorf("%s has mode %v", f.Name(), info.Mode().Perm())
		}
	}

	// a write cut short does not lock the rest in
	log, _ := os.ReadFile(sealedPath())
	os.WriteFile(sealedPath(), append(log, "torn\n"...), 0o600)
	if damaged, err := Decrypt(); err != nil || damaged != 1 {
		t.Fatalf("%d damaged, %v", damaged, err)
	}
	learned("decrypted", "a private wish", "another wish")

	// nor does it take the next pick with it
	plain, _ := os.ReadFile(plainPath())
	os.WriteFile(plainPath(), append(plain, `{"id":"to`...), 0o600)
	pick("three", "a third wish")
	learned("after a torn line", "a private wish", "another wish", "a third wish")
}

func TestWrongKeyWritesNothing(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "config"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(home, "data"))
	if err := Encrypt(); err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadFile(sealedPath())
	// a log from a machine with another key
	opened.first = ""
	other := bytes.Replace(before, []byte("."), []byte(".AAAA"), 1)
	os.WriteFile(sealedPath(), other, 0o600)
	if err := Record(action.Action{ID: "x"}, "q"); err == nil {
		t.Error("wrote to a log it cannot open")
	}
	if after, _ := os.ReadFile(sealedPath()); !bytes.Equal(after, other) || exists(plainPath()) {
		t.Error("the refused pick was written anyway")
	}
}
