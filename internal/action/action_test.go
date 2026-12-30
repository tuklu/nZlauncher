package action

import "testing"

func TestRefill(t *testing.T) {
	for cmd, want := range map[string]string{
		`nzlauncher bar "keys "`:            "keys ",
		`nzlauncher bar 'clip '`:            "clip ",
		`nzlauncher bar "$(wl-paste)"`:      "",
		`nzlauncher bar "keys " && echo hi`: "",
		`firefox`:                           "",
	} {
		if got, ok := (Action{Cmd: cmd}).Refill(); got != want || ok != (want != "") {
			t.Errorf("%s: got %q %v, want %q", cmd, got, ok, want)
		}
	}
}
