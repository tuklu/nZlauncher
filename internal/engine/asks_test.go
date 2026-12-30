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
