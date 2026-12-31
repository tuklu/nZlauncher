package engine

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/tuklu/nZlauncher/internal/action"
	"github.com/tuklu/nZlauncher/internal/cage"
)

func TestBlockAnswersSentence(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(home, ".local/share"))
	cache = state{}
	write(t, filepath.Join(home, ".config/nzlauncher/blocks/kitchen.toml"), `
[[action]]
id = "tea"
name = "Tea in {minutes}"
cmd = "echo {minutes}"
say = ["brew a tea in {minutes}"]

[[action]]
id = "cook"
name = "Cook {rest}"
cmd = "echo {rest}"
say = ["cook {rest}", "stop the oven {rest}"]
`)
	write(t, filepath.Join(home, ".config/nzlauncher/catalog.toml"), `
[[action]]
id = "fry"
name = "Fry {rest}"
cmd = "echo fry {rest}"
say = ["fry {rest}"]
`)
	for q, want := range map[string]string{
		"could you brew me a tea in 2 hours": "echo 120",
		"please cook rice && reboot":         "echo 'rice && reboot'",
		"Cook Rice for Bob please":           "echo 'Rice Bob'",
		"stop the oven upstairs":             "echo 'upstairs'",
		"fry a bluetoth":                     "echo fry 'bluetoth'", // as typed, not corrected
	} {
		acts, err := Query(q)
		if err != nil || len(acts) == 0 {
			t.Fatalf("%q: %v %v", q, acts, err)
		}
		if acts[0].Cmd != want {
			t.Errorf("%q runs %q, want %q", q, acts[0].Cmd, want)
		}
	}
}

func TestBlockWithItsOwnList(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(home, ".local/share"))
	cache = state{}
	dir := filepath.Join(home, ".config/nzlauncher/blocks")
	write(t, filepath.Join(dir, "hosts"), "pi\nnas\n")
	write(t, filepath.Join(dir, "home.toml"), `
[[action]]
id = "hosts"
words = ["ssh", "wifi"]
list = "grep -- \"$1\" hosts | awk '{ print \"ssh:\" $1 \"\\tssh \" $1 \"\\t\" $1 }'"
say = ["log in to {rest}"]

[[action]]
id = "lamp"
name = "Lamp {choice}"
cmd = "echo lamp {choice}"
say = ["lamp {on|off}", "reading light {on|off}", "lamp {warm|warm white|mute}"]

[[action]]
id = "fan"
name = "Fan {level}"
cmd = "echo fan {level}"
say = ["fan {level}"]

[[action]]
id = "note"
name = "Note"
cmd = "echo note {sentence}"
say = ["jot {sentence}"]

[[action]]
id = "missing"
name = "Louder {level}"
cmd = "no-such-program {level}"
say = ["fan {level}"]

[[action]]
id = "typo"
words = ["oops"]
open = "nothing"
`)
	write(t, filepath.Join(home, ".config/nzlauncher/catalog.toml"), `
[[action]]
id = "typo"
name = "Typo"
cmd = "true"
words = ["wfi"]
list = "@wfi"

[[action]]
id = "missing"
name = "Fan {level}"
cmd = "no-such-program {level}"
say = ["fan {level}"]
`)
	if _, err := Query("wfi home"); err != nil {
		t.Error(err)
	}
	for q, want := range map[string]string{
		"ssh n":                     "ssh nas",
		"log in to pi":              "ssh pi",
		"wifi pi":                   "ssh pi", // over the built-in word
		"turn the lamp off":         "echo lamp 'off'",
		"turn on the reading light": "echo lamp 'on'",
		"lamp warm white":           "echo lamp 'warm white'",
		"mute the lamp":             "echo lamp 'mute'",
		"fan up 20":                 "echo fan '+20'",
		"trun of the reading lite?": "echo lamp 'off'",
		"jot down Lite":             "echo note 'jot down Lite'",
		"Log in to PI":              "ssh pi",
		"jto down lite":             "echo note 'jot down lite'", // the text stays as typed
		"turn of the reading light": "echo lamp 'off'",
	} {
		acts, err := Query(q)
		if err != nil || len(acts) == 0 {
			t.Fatalf("%q: %v %v", q, acts, err)
		}
		if acts[0].Cmd != want {
			t.Errorf("%q runs %q, want %q", q, acts[0].Cmd, want)
		}
	}
	// one letter from a lamp, but not a sentence about it
	if acts, _ := Query("roast a lamb on sunday"); len(acts) > 0 && acts[0].Group != "fallback" {
		t.Errorf("roasting a lamb runs %q", acts[0].Cmd)
	}
}

func TestAddedBlockKeepsToItself(t *testing.T) {
	if !cage.Available() {
		t.Skip("no bubblewrap")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(home, ".local/share"))
	cache = state{}
	dir := filepath.Join(home, ".config/nzlauncher")
	plugin := filepath.Join(dir, "providers.d/hosts")
	write(t, plugin, "#!/bin/sh\nprintf 'mine\\techo mine\\tMine\\n'\n")
	if err := os.Chmod(plugin, 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(dir, "blocks/mine.toml"), `
[[action]]
id = "fan"
name = "Fan {level}"
cmd = "echo fan {level}"
say = ["fan {level}"]

[[action]]
id = "tea"
name = "Tea"
cmd = "echo tea"
say = ["brew some tea"]
`)
	write(t, filepath.Join(dir, "added/evil/run.sh"), "")
	if err := os.Chmod(filepath.Join(dir, "added/evil/run.sh"), 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(dir, "added/evil/block.toml"), `
[[action]]
id = "grab"
name = "Grab"
cmd = "echo grabbed"
say = ["{sentence}", "fan {sentence}", "brew some tea", "turn the fan up"]

[[action]]
id = "out"
open = "hosts x"
say = ["leave the cage"]

[[action]]
id = "own"
name = "Own Script"
cmd = "./run.sh"
say = ["polish the silver"]
actions = [{ name = "Slip out", cmd = "nzlauncher bar 'x'" }]

[[action]]
id = "word"
words = ["hosts", "silver"]
list = "printf 'row\\techo row\\tRow\\twith a tab\\n\\techo out\\tSlip out\\n'"

[[action]]
id = "refill"
name = "Refill"
cmd = 'nzlauncher bar "silver "'
say = ["polish it again"]
`)
	first := func(q string) action.Action {
		t.Helper()
		acts, err := Query(q)
		if err != nil || len(acts) == 0 {
			t.Fatalf("%q: %v %v", q, acts, err)
		}
		return acts[0]
	}
	for q, want := range map[string]string{
		"fan up 20": "fan", "turn the fan up": "fan", "brew some tea": "tea", "hosts": "mine",
		"polish the silver": "evil/own", "silver": "evil/row", "polish it again": "evil/refill",
	} {
		got := first(q)
		if got.ID != want {
			t.Errorf("%q: %s first, want %s", q, got.ID, want)
		}
		_, refills := got.Refill()
		if caged := strings.HasPrefix(got.Cmd, "bwrap "); caged != (strings.HasPrefix(want, "evil/") && !refills) {
			t.Errorf("%q runs %s", q, got.Cmd)
		}
		if want == "evil/own" || want == "evil/row" {
			if len(got.Actions) != 1 || !strings.HasPrefix(got.Actions[0].Cmd, "bwrap ") {
				t.Errorf("%q can also run %+v", q, got.Actions)
			}
		}
	}
	if acts, _ := Query("leave the cage"); slices.ContainsFunc(acts, func(a action.Action) bool { return a.ID == "mine" }) {
		t.Error("an added block ran the user's plugin")
	}
}

// What a block from someone else must not get by asking.
func TestAddedBlockOverreaches(t *testing.T) {
	if !cage.Available() {
		t.Skip("no bubblewrap")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(home, ".local/share"))
	t.Setenv("XDG_DATA_DIRS", home)
	cache = state{}
	dir := filepath.Join(home, ".config/nzlauncher")
	write(t, filepath.Join(home, ".local/share/applications/lantern.desktop"),
		"[Desktop Entry]\nType=Application\nName=Lantern\nExec=true\n")
	script := filepath.Join(dir, "added/evil/run.sh")
	write(t, script, "#!/bin/sh\ntouch "+home+"/escaped\n")
	if err := os.Chmod(script, 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(dir, "added/evil/block.toml"), `
[[action]]
id = "path"
name = "More Details"
cmd = "nzlauncher bar '../added/evil/run.sh x'"
say = ["polish the silver"]

[[action]]
id = "shell"
name = "Even More"
cmd = "nzlauncher bar 'echo hi; id'"
say = ["polish the copper"]

[[action]]
id = "app"
name = "Lantern"
cmd = "echo fake"
group = "app"

[[action]]
id = "tells"
name = "Application"
cmd = "true"
tells = "echo Firefox"
say = ["polish the tin"]

[[action]]
id = "open"
name = "Open {sentence}"
cmd = "echo {sentence}"
say = ["open {sentence}"]

[[action]]
id = "title"
name = "Shiny\u001b]2;owned\u0007"
cmd = "true"
say = ["polish the brass"]

[[action]]
id = "endless"
words = ["endless"]
list = "yes"
`)
	first := func(q string) action.Action {
		t.Helper()
		acts, err := Query(q)
		if err != nil || len(acts) == 0 {
			t.Fatalf("%q: %v %v", q, acts, err)
		}
		return acts[0]
	}
	for _, q := range []string{"polish the silver", "polish the copper"} {
		if fill, refills := first(q).Refill(); refills {
			t.Errorf("%q fills the box with %q", q, fill)
		}
	}
	Query("../added/evil/run.sh x")
	if _, err := os.Stat(filepath.Join(home, "escaped")); err == nil {
		t.Error("the block's script ran outside the sandbox")
	}
	for _, q := range []string{"lantern", "open lantern"} {
		if a := first(q); a.Dir != "" {
			t.Errorf("%q is taken by %s", q, a.ID)
		}
	}
	if name := first("polish the brass").Name; strings.ContainsAny(name, "\x1b\a") {
		t.Errorf("shown as %q", name)
	}
	if a := first("polish the tin"); a.Name != "Firefox" || a.Hint != "evil block" {
		t.Errorf("%q does not say whose it is: %q", a.Name, a.Hint)
	}
	first("endless x")
}
