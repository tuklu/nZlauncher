package engine

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/tuklu/nZlauncher/internal/intent"
	"github.com/tuklu/nZlauncher/internal/portable"
	"github.com/tuklu/nZlauncher/internal/providers"
)

func TestLevelArg(t *testing.T) {
	cases := map[string]string{
		"40": "40", "40%": "40", "40 percent": "40", "to 40": "40", "up": "+5", "down 10": "-10", "forty percent": "40", "to forty five": "45", "down by ten": "-10", "one hundred": "100",
		"+10": "+10", "-5": "-5", "by 20 up": "+20", "mute": "mute", "unmute": "unmute", "wiremix": "", "500": "",
	}
	for q, want := range cases {
		ws := intent.Content(intent.Words(q))
		if len(ws) > 0 && ws[0].Canon == "volume" { // "mute" reads "volume mute"
			ws = ws[1:]
		}
		if got := levelArg(ws); got != want {
			t.Errorf("%q: got %q, want %q", q, got, want)
		}
	}
}

// builtinSnapshot is the engine with only the built-in blocks.
func builtinSnapshot(t *testing.T) snapshot {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(home, ".local/share"))
	cache = state{}
	t.Cleanup(func() { cache = state{} })
	snap, err := cache.snapshot(time.Now())
	if err != nil {
		t.Fatal(err)
	}
	return snap
}

func TestFillSlot(t *testing.T) {
	snap := builtinSnapshot(t)
	for q, want := range map[string]string{
		"wifi off": "ask:wifi off", "off wifi": "ask:wifi off", "turn bluetooth on": "ask:bluetooth on",
		"disable bluetooth": "ask:bluetooth off", "enable night light": "ask:nightlight on",
		"turn on do not disturb": "ask:dnd on", "nightlight off": "ask:nightlight off",
		"turn off no sleep": "ask:awake-off off", "turn on no sleep": "ask:awake-sleep on", "pdfs on monday": "", "firefox": "",

		"performance mode": "ask:profile performance", "power saver": "ask:profile power-saver",
		"set power mode to balanced": "ask:profile balanced", "switch to performance": "ask:profile performance",
		"power saver on": "ask:profile power-saver", "power off": "", "performance review pdf": "",

		"turn up the volume": "ask:volume +5", "turn the volume up": "ask:volume +5", "increase volume": "ask:volume +5",
		"raise volume by 10": "ask:volume +10", "lower the brightness": "ask:brightness -5", "volume up a bit": "ask:volume +5",
		"brightness down a little": "ask:brightness -5", "make it louder": "ask:volume +5",
		"volume max": "ask:volume 100", "volume half": "ask:volume 50", "brightness min": "ask:brightness 1",
		"turn off the sound": "ask:volume mute", "wake me up in 30 minutes": "ask:remind wake me up in 30 minutes",
		"alert me in 3 hours": "ask:remind alert me in 3 hours", "travel alert in cuba": "",
		"reminder: call mom in 10 minutes": "ask:remind reminder: call mom in 10 minutes",
		"mute mic":                         "", "mute the volume": "ask:volume mute", "mute it for the call": "ask:volume mute",

		"remind me to turn wifi off in 10 minutes": "ask:remind remind me to turn wifi off in 10 minutes",
	} {
		id, _, value, _ := snap.fillSlot(q, intent.Content(intent.Words(q)))
		if got := strings.TrimSpace(id + " " + value); got != want {
			t.Errorf("%q: got %q, want %q", q, got, want)
		}
	}
}

func TestRemind(t *testing.T) {
	// the command depends on what is installed: compare with what this
	// machine would run
	cases := map[string]struct {
		minutes int
		text    string
	}{
		"remind me in 20 minutes to stretch":                {20, "stretch"},
		"remind me to stretch in 1h":                        {60, "stretch"},
		"reminder: tea in one hundred fifty minutes":        {150, "tea"},
		"remind me in one hundred and five minutes to call": {105, "call"},
		"remind me in a couple of hours to call":            {120, "call"},
		"remind 10 tea":                                     {10, "tea"},
		"timer 5m":                                          {5, ""},
		"set a timer for half an hour":                      {30, ""},
	}
	for q, want := range cases {
		acts := providers.Remind(q)
		if !portable.CanRemind() {
			if len(acts) != 0 {
				t.Errorf("%q: no way to remind, yet %+v", q, acts)
			}
			continue
		}
		if len(acts) != 1 || acts[0].Cmd != portable.Remind(want.minutes, want.text) {
			t.Errorf("%q: got %+v, want %s", q, acts, portable.Remind(want.minutes, want.text))
		}
	}
	// without a duration only neZha's script can ask for one
	if acts := providers.Remind("remind me"); portable.Have("reminder") != (len(acts) == 1) {
		t.Errorf("remind me: %+v", acts)
	}
}

func TestReminderTextStaysAsTyped(t *testing.T) {
	if !portable.CanRemind() {
		t.Skip("nothing here can set a reminder")
	}
	builtinSnapshot(t)
	if got := names(t, "remind me in 10 minutes to call bri"); got[0] != "Remind in 10m: call bri" {
		t.Errorf("got %v", got[:1])
	}
}

func TestTypoMatch(t *testing.T) {
	words := []string{"firefox"}
	for q, want := range map[string]bool{"fierfox": true, "firfox": true, "fxzqw": false, "fire": false} {
		if typoPrefix(words, q) != want {
			t.Errorf("%q: want %v", q, want)
		}
	}
}

func TestLevelBeforeThePresets(t *testing.T) {
	builtinSnapshot(t)
	if got := ids(t, "volume up"); got[0] != "vol:up" {
		t.Errorf("got %v", got[:1])
	}
}

func TestValueGoesToTheGrammar(t *testing.T) {
	if !portable.CanRemind() {
		t.Skip("nothing here can set a reminder")
	}
	if got := ids(t, "set timer for 10"); got[0] != "remind" {
		t.Errorf("got %v", got[:1])
	}
}

func TestEdgeHuntSentences(t *testing.T) {
	if !portable.CanRemind() {
		t.Skip("no way to set reminders here")
	}
	reminders := map[string]struct {
		minutes int
		text    string
	}{
		"remind me to call 911 in 5 min":             {5, "call 911"},
		"remind me to take 2 pills in 30 minutes":    {30, "take 2 pills"},
		"remind me in 2 hours and 30 minutes":        {150, ""},
		"remind me to turn wifi off in 10 minutes":   {10, "turn wifi off"},
		"start a timer for 5 minutes":                {5, ""},
		"remind me in 10 minutes to start the oven":  {10, "start oven"},
		"remind me in 10 minutes to start the times": {10, "start times"},
	}
	snap := builtinSnapshot(t)
	for q, want := range reminders {
		acts := snap.nlIntent(queryContext{}, q)
		if len(acts) != 1 || acts[0].Cmd != portable.Remind(want.minutes, want.text) {
			t.Errorf("%q: got %+v, want %d min %q", q, acts, want.minutes, want.text)
		}
	}
}
