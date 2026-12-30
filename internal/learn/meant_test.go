package learn

import (
	"testing"

	"github.com/tuklu/nZlauncher/internal/action"
)

func TestMeant(t *testing.T) {
	pick := func(ts int64, q, id string) Event { return Event{TS: ts, Query: q, ID: id} }
	miss := func(ts int64, q string) Event { return Event{TS: ts, Query: q, Miss: true} }
	cases := map[string]struct {
		events []Event
		q      string
		want   Meant
		ok     bool
	}{
		"picked before":        {[]Event{pick(1, "make it dark", "dark")}, "please make it dark", Meant{"dark", "make it dark", 1, true}, true},
		"reworded once":        {[]Event{miss(1, "make it dark"), pick(9, "dark mode", "dark")}, "make it dark", Meant{"dark", "dark mode", 1, false}, true},
		"reworded twice":       {[]Event{miss(1, "make it dark"), pick(9, "dark mode", "dark"), miss(20, "make it dark"), pick(29, "dark mode", "dark")}, "make it dark", Meant{"dark", "dark mode", 2, true}, true},
		"picked much later":    {[]Event{miss(1, "make it dark"), pick(500, "dark mode", "dark")}, "make it dark", Meant{}, false},
		"gave up for a search": {[]Event{miss(1, "make it dark"), pick(9, "how to dark", "fallback:search")}, "make it dark", Meant{}, false},
		"a model reworded it":  {[]Event{pick(1, "easier on the eyes", "understand"), pick(120, "dark mode", "dark")}, "easier on the eyes", Meant{"dark", "dark mode", 2, true}, true},
		"searched once":        {[]Event{pick(1, "log me in", "fallback:search")}, "log me in", Meant{"fallback:search", "log me in", 1, true}, true},
		"searched twice":       {[]Event{pick(1, "log me in", "fallback:search"), pick(2, "log me in", "fallback:search")}, "log me in", Meant{"fallback:search", "log me in", 2, true}, true},
		"the other way round":  {[]Event{pick(1, "usd to inr", "x")}, "inr to usd", Meant{}, false},
		"one word is a name":   {[]Event{pick(1, "dark", "dark")}, "dark", Meant{}, false},
	}
	for name, c := range cases {
		if got, ok := BuildModel(c.events).Meant(c.q); got != c.want || ok != c.ok {
			t.Errorf("%s: %+v %v", name, got, ok)
		}
	}
}

func TestTrail(t *testing.T) {
	typed := func(texts ...string) (left []string) {
		var trail Trail
		for _, text := range texts {
			for i := range text {
				trail.Typed(text[:i+1])
			}
		}
		return trail.left
	}
	if left := typed("make it dark", "", "dark mode"); len(left) != 1 || left[0] != "make it dark" {
		t.Errorf("retyped: %q", left)
	}
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	var trail Trail
	for _, q := range []string{"make it dakr", "make it da", "make it dark"} {
		trail.Typed(q)
	}
	if err := trail.Picked(action.Action{ID: "dark"}, "make it dark", ""); err != nil {
		t.Fatal(err)
	}
	if events := LoadEvents(); len(events) != 1 || events[0].ID != "dark" {
		t.Errorf("a slip being fixed is no rewording: %+v", events)
	}
}
