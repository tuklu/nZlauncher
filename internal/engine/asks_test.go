package engine

import (
	"path/filepath"
	"testing"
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
say = ["cook {rest}"]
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
