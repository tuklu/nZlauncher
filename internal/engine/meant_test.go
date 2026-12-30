package engine

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/tuklu/nZlauncher/internal/action"
	"github.com/tuklu/nZlauncher/internal/learn"
)

func TestCarefulNeedsToBeSaid(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(home, ".local/share"))
	cache = state{}
	write(t, filepath.Join(home, ".config/nzlauncher/blocks/zz.toml"),
		"[[action]]\nid = \"boom\"\nname = \"Boom\"\ncmd = \"true\"\ncareful = true\nsay = [\"blow up the shed\"]\n")
	if got := names(t, "blow up the shed"); got[0] != "Boom" {
		t.Errorf("said: %v", got)
	}
	if got := names(t, "boo"); got[0] != "Boom" {
		t.Errorf("still being typed: %v", got)
	}
	if got := names(t, "blow up the shed balloon"); got[0] == "Boom" || !slices.Contains(got, "Boom") {
		t.Errorf("not quite said: %v", got)
	}
	if err := learn.Record(action.Action{ID: "boom"}, "blow up the shed balloon"); err != nil {
		t.Fatal(err)
	}
	if got := names(t, "blow up the shed balloon"); got[0] != "Boom" {
		t.Errorf("picked for these words before: %v", got)
	}
}
