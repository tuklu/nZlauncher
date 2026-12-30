package engine

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/tuklu/nZlauncher/internal/action"
	"github.com/tuklu/nZlauncher/internal/config"
	"github.com/tuklu/nZlauncher/internal/learn"
	"github.com/tuklu/nZlauncher/internal/portable"
)

const shed = `
[[action]]
id = "lamp-on"
name = "Lamp On"
cmd = "lamp on"
undo = "light down now"
say = ["light up now"]
[[action]]
id = "lamp-off"
name = "Lamp Off"
cmd = "lamp off"
undo = "light up now"
say = ["light down now"]
[[action]]
id = "boom"
name = "Boom"
cmd = "boom"
careful = true
say = ["blow up the shed"]
[[action]]
id = "evening"
name = "Evening"
steps = ["light up now", "volume 20"]
say = ["evening routine"]
[[action]]
id = "sky"
name = "Sky"
cmd = "true"
tells = "echo clear; echo more"
say = ["how is the sky"]
[[action]]
id = "unicorn"
name = "Unicorn"
cmd = "true"
requires = ["no-such-program-nz"]
say = ["ride the unicorn"]
`

// A routine runs nzlauncher, which a build machine doesn't have installed.
func TestMain(m *testing.M) {
	bin, err := os.MkdirTemp("", "nz-bin")
	if err != nil {
		panic(err)
	}
	if err := os.WriteFile(filepath.Join(bin, "nzlauncher"), []byte("#!/bin/sh\n"), 0o755); err != nil {
		panic(err)
	}
	os.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	code := m.Run()
	os.RemoveAll(bin)
	os.Exit(code)
}

// withShed is the engine with the built-in blocks and one of the user's.
func withShed(t *testing.T) (snapshot, queryContext) {
	t.Helper()
	builtinSnapshot(t)
	write(t, filepath.Join(config.Dir(), "blocks/shed.toml"), strings.ReplaceAll(shed, `cmd = "`, `cmd = "echo `))
	cache = state{}
	now := time.Now()
	snap, err := cache.snapshot(now)
	if err != nil {
		t.Fatal(err)
	}
	return snap, snap.context("", now)
}

func TestSeveralAtOnce(t *testing.T) {
	snap, ctx := withShed(t)
	for q, want := range map[string]string{
		"light up now and light down now":                "Lamp On, then Lamp Off",
		"light down now, then light up now":              "Lamp Off, then Lamp On",
		"light up now and buy some milk":                 "",
		"light up now and blow the shed":                 "", // not quite said, and it cannot be undone
		"light up now and blow up the shed":              "Lamp On, then Boom",
		"remind me in 5 minutes to eat and light up now": "",
		"salt and pepper":                                "",
	} {
		if a, _ := snap.composed(ctx, q); a.Name != want {
			t.Errorf("%q: got %q, want %q", q, a.Name, want)
		}
	}
}

func TestLater(t *testing.T) {
	if !portable.Have("systemd-run") {
		t.Skip("nothing here can run it later")
	}
	snap, ctx := withShed(t)
	ctx.now = time.Date(2026, 5, 4, 14, 0, 0, 0, time.Local)
	for q, want := range map[string]string{
		"light up now in 10 minutes":   "Lamp On at 14:10",
		"in 10 minutes light up now":   "Lamp On at 14:10",
		"light up now at 6":            "Lamp On at 18:00",
		"light up now at 9:30am":       "Lamp On at 09:30",
		"light up now until 6":         "Lamp On until 18:00",
		"light up now for 5 minutes":   "Lamp On until 14:05",
		"blow up the shed until 6":     "", // no way back
		"shut down in 10 minutes":      "", // a block of its own
		"dinner with everyone at 6":    "",
		"light up now at 6 or so okay": "",
	} {
		a, _ := snap.composed(ctx, q)
		if a.Name != want {
			t.Errorf("%q: got %q, want %q", q, a.Name, want)
		}
	}
	a, _ := snap.composed(ctx, "light up now at 6")
	if !strings.Contains(a.Cmd, "--on-calendar='2026-05-04 18:00:00'") || !strings.Contains(a.Cmd, "echo lamp on") {
		t.Errorf("command: %s", a.Cmd)
	}
	a, _ = snap.composed(ctx, "light up now for 5 minutes")
	if !strings.Contains(a.Cmd, "--on-active=300") || !strings.Contains(a.Cmd, "light down now") {
		t.Errorf("command: %s", a.Cmd)
	}
}

func TestUndoAndAgain(t *testing.T) {
	withShed(t)
	if got := names(t, "undo that"); strings.HasPrefix(got[0], "Undo") {
		t.Errorf("nothing to undo: %v", got)
	}
	if err := learn.Record(action.Action{ID: "lamp-on", Undo: "light down now"}, "light up now"); err != nil {
		t.Fatal(err)
	}
	for q, want := range map[string]string{"undo that": "Undo: Lamp Off", "undo": "Undo: Lamp Off", "do that again": "Again: Lamp On"} {
		if got := names(t, q); got[0] != want {
			t.Errorf("%q: got %v, want %q", q, got, want)
		}
	}
}

func TestUndoAndAgainForSeveral(t *testing.T) {
	snap, ctx := withShed(t)
	both, _ := snap.composed(ctx, "light up now and light down now")
	if err := learn.Record(both, "light up now and light down now"); err != nil {
		t.Fatal(err)
	}
	for q, want := range map[string]string{"undo that": "Undo: Lamp On, then Lamp Off", "do that again": "Again: Lamp On, then Lamp Off"} {
		if got := names(t, q); got[0] != want {
			t.Errorf("%q: got %v, want %q", q, got, want)
		}
	}
	// asked again, but something else was picked for it
	if err := learn.Record(action.Action{ID: "ask-ai"}, "do that again"); err != nil {
		t.Fatal(err)
	}
	names(t, "do that again")
}

func TestAnswersInPlace(t *testing.T) {
	withShed(t)
	if got := names(t, "how is the sky"); got[0] != "clear" {
		t.Errorf("got %v", got)
	}
}

func TestDoOnlyWhatIsClear(t *testing.T) {
	withShed(t)
	for _, q := range []string{"shut down the music", "restart the music", "blow the shed", "wifi", "light", "salt and pepper"} {
		if a, err := Do(q); err == nil {
			t.Errorf("%q would run %s", q, a.Name)
		}
	}
	if a, err := Do("light up now"); err != nil || a.ID != "lamp-on" {
		t.Errorf("got %v %v", a.ID, err)
	}
	if a, err := Do("evening routine"); err != nil || !strings.Contains(a.Cmd, "nzlauncher do 'light up now' 'volume 20'") {
		t.Errorf("got %q %v", a.Cmd, err)
	}
}

func TestSpacesPutBack(t *testing.T) {
	withShed(t)
	for q, want := range map[string]string{"lightup now": "Lamp On", "light dow n now": "Lamp Off", "how is the sk": "clear", "blow up the sh": "Search web: blow up the sh"} {
		if got := names(t, q); got[0] != want {
			t.Errorf("%q: got %v, want %q", q, got, want)
		}
	}
}

func TestModelIsNotOfferedTheCareful(t *testing.T) {
	withShed(t)
	known, err := Sentences()
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(known, "light up now") || !slices.Contains(known, "volume up") || slices.Contains(known, "blow up the shed") {
		t.Errorf("known: %q", known)
	}
	for q, want := range map[string]bool{"light up now": true, "volume up": true, "blow up the shed": false, "boom": false, "light up now and blow up the shed": false, "order a pizza": false, "ride the unicorn": false} {
		if Knows(q) != want {
			t.Errorf("%q: want %v", q, want)
		}
	}
}
