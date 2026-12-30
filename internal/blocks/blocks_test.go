package blocks

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/tuklu/nZlauncher/internal/action"
)

func TestWhatPeopleType(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	acts, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	asks := Asks(acts)
	data, err := os.ReadFile("testdata/asks.tsv")
	if err != nil {
		t.Fatal(err)
	}
	for line := range strings.Lines(string(data)) {
		q, want, ok := strings.Cut(strings.TrimSpace(line), "\t")
		if !ok || strings.HasPrefix(line, "#") {
			continue
		}
		got := asks.Match(q, noNames)
		if len(got) == 0 || got[0].Score < 0.6 || !slices.Contains(strings.Split(want, "|"), got[0].ID) {
			t.Errorf("%q: want %s, got %v", q, want, got[:min(2, len(got))])
		}
	}
}

func TestForbiddenIsNotAsked(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	acts, _ := Load()
	asks := Asks(acts)
	for _, q := range []string{"don't shut down the computer", "do not restart the computer", "never empty the trash"} {
		for _, m := range asks.Match(q, noNames) {
			if m.ID == "shutdown" || m.ID == "restart" || m.ID == "trash-empty" {
				t.Errorf("%q offers %s", q, m.ID)
			}
		}
	}
}

func TestUserBlocks(t *testing.T) {
	home := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", home)
	dir := filepath.Join(home, "nzlauncher/blocks")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	write := func(name, text string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("coffee.toml", "[[action]]\nid = \"coffee\"\nname = \"Coffee\"\ncmd = \"true\"\nsay = [\"brew me a coffee\"]\n")
	write("power.toml", "") // turns the built-in off
	write("broken.toml", "[[action]]\nname = \"no id\"\n")

	acts, err := Load()
	if err == nil || !strings.Contains(err.Error(), "block broken") {
		t.Errorf("the broken block is not named: %v", err)
	}
	has := func(id string) bool {
		return slices.ContainsFunc(acts, func(a action.Action) bool { return a.ID == id })
	}
	if !has("coffee") || has("shutdown-in") || !has("dark-mode") {
		t.Errorf("coffee %v, shutdown-in %v, dark-mode %v", has("coffee"), has("shutdown-in"), has("dark-mode"))
	}
}

func TestSwitch(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	offers := func(id string) bool {
		acts, _ := Load()
		return slices.ContainsFunc(acts, func(a action.Action) bool { return a.ID == id })
	}
	if err := Switch("power", false); err != nil || offers("shutdown-in") {
		t.Fatalf("off: %v", err)
	}
	if err := Switch("power", true); err != nil || !offers("shutdown-in") {
		t.Fatalf("on: %v", err)
	}
	mine := filepath.Join(Dir(), "power.toml")
	if err := os.WriteFile(mine, []byte("[[action]]\nid = \"lock\"\nsay = [\"bye\"]\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if Switch("power", false) == nil || Switch("power", true) != nil {
		t.Error("turning off a block the user wrote should be refused, on is nothing to do")
	}
	if data, _ := os.ReadFile(mine); len(data) == 0 {
		t.Error("the user's block was overwritten")
	}
}

func noNames(string) bool { return false }
