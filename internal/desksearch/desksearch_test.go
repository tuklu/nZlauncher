//go:build dbusmock

package desksearch

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/godbus/dbus/v5"

	"github.com/tuklu/nZlauncher/internal/action"
)

// On a bus of its own, asked the way GNOME Shell and KRunner do.
func asked(t *testing.T, settings string) (bus dbus.BusObject, ran, learned *[]string) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", home)
	os.MkdirAll(filepath.Join(home, "nzlauncher"), 0o755)
	os.WriteFile(filepath.Join(home, "nzlauncher", "config.toml"), []byte(settings), 0o644)
	ran, learned = &[]string{}, &[]string{}
	s := &search{
		ask: func(q string) ([]action.Action, error) {
			return []action.Action{
				{ID: "vol:40", Name: "Volume 40%", Group: "audio", Cmd: "set-volume"},
				{ID: "app:v", Name: "Volume Control", Group: "app", IconName: "pavucontrol", Cmd: "pavucontrol"},
				{ID: "web", Name: "Search web", Group: "fallback", Cmd: "browse"},
			}, nil
		},
		run:    func(cmd string) error { *ran = append(*ran, cmd); return nil },
		record: func(a action.Action, q string) error { *learned = append(*learned, a.ID+" "+q); return nil },
	}
	server, err := dbus.ConnectSessionBus()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { server.Close() })
	if err := s.export(server); err != nil {
		t.Fatal(err)
	}
	client, err := dbus.ConnectSessionBus()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { client.Close() })
	return client.Object(busName, objectPath), ran, learned
}

func TestGNOMESearch(t *testing.T) {
	bus, ran, learned := asked(t, "")
	var ids []string
	if err := bus.Call(gnomeIface+".GetInitialResultSet", 0, []string{"volume", "40"}).Store(&ids); err != nil {
		t.Fatal(err)
	}
	var metas []map[string]dbus.Variant
	if err := bus.Call(gnomeIface+".GetResultMetas", 0, ids).Store(&metas); err != nil {
		t.Fatal(err)
	}
	if len(metas) != 2 || metas[0]["name"].Value() != "Volume 40%" || metas[1]["gicon"].Value() != "pavucontrol" {
		t.Errorf("shown as %v", metas)
	}
	if err := bus.Call(gnomeIface+".ActivateResult", 0, ids[0], []string{"volume", "40"}, uint32(0)).Err; err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(*ran, []string{"set-volume"}) || !slices.Equal(*learned, []string{"vol:40 volume 40"}) {
		t.Errorf("ran %q, learned %q", *ran, *learned)
	}
}

// Rows can share an id: every clipboard entry is "clip".
func TestRowsWithOneID(t *testing.T) {
	var ran []string
	s := &search{
		ask: func(string) ([]action.Action, error) {
			return []action.Action{{ID: "clip", Name: "first", Cmd: "copy 1"}, {ID: "clip", Name: "second", Cmd: "copy 2"}}, nil
		},
		run:    func(cmd string) error { ran = append(ran, cmd); return nil },
		record: func(action.Action, string) error { return nil },
	}
	matches, _ := krunner{s}.Match("clip")
	krunner{s}.Run(matches[0].ID, "")
	if !slices.Equal(ran, []string{"copy 1"}) {
		t.Errorf("picked the first, ran %q", ran)
	}
}

func TestKRunner(t *testing.T) {
	bus, ran, learned := asked(t, "")
	var matches []match
	// it lists apps with the query in their name itself
	if err := bus.Call(kdeIface+".Match", 0, "volume").Store(&matches); err != nil {
		t.Fatal(err)
	}
	if len(matches) != 1 || matches[0].Text != "Volume 40%" {
		t.Errorf("found %v", matches)
	}
	if err := bus.Call(kdeIface+".Run", 0, matches[0].ID, "").Err; err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(*ran, []string{"set-volume"}) || !slices.Equal(*learned, []string{"vol:40 volume"}) {
		t.Errorf("ran %q, learned %q", *ran, *learned)
	}
}

func TestTurnedOff(t *testing.T) {
	bus, _, _ := asked(t, "[search_in]\ngnome = false")
	var ids []string
	if err := bus.Call(gnomeIface+".GetInitialResultSet", 0, []string{"volume"}).Store(&ids); err != nil || len(ids) != 0 {
		t.Errorf("GNOME still gets %q, %v", ids, err)
	}
	var matches []match
	if err := bus.Call(kdeIface+".Match", 0, "volume").Store(&matches); err != nil || len(matches) == 0 {
		t.Errorf("KRunner gets %v, %v", matches, err)
	}
}
