package server

import (
	"encoding/json"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/tuklu/nZlauncher/internal/action"
)

func TestResultsSurviveTheSocket(t *testing.T) {
	cmd := "printf %s 'gammar\xe9sum it'\\''s 100%.txt'"
	text, err := json.Marshal(results([]action.Action{{ID: "file", Cmd: cmd}}))
	if err != nil {
		t.Fatal(err)
	}
	var got []Result
	json.Unmarshal(text, &got)
	out, err := exec.Command("sh", "-c", got[0].Cmd).Output()
	if err != nil || string(out) != "gammar\xe9sum it's 100%.txt" {
		t.Errorf("runs %q, which prints %q (%v)", got[0].Cmd, out, err)
	}
}

// A client of its own, line by line: what an old one sends still works.
func TestSocket(t *testing.T) {
	home := t.TempDir()
	for _, v := range []string{"HOME", "XDG_CONFIG_HOME", "XDG_DATA_HOME", "XDG_CACHE_HOME", "XDG_CONFIG_DIRS", "XDG_DATA_DIRS"} {
		t.Setenv(v, home)
	}
	os.MkdirAll(filepath.Join(home, "nzlauncher/blocks"), 0o755)
	block := func(name string) {
		text := `[[action]]
id = "lamp"
name = "` + name + `"
cmd = "true {rest}"
say = ["dim the lamp {rest}"]
actions = [{ name = "Color it {rest}", cmd = "echo {rest}" }]
`
		if err := os.WriteFile(filepath.Join(home, "nzlauncher/blocks/lamp.toml"), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	block("Lamp")

	dial := func() (ask func(string) Response, conn net.Conn) {
		ours, theirs := net.Pipe()
		go handle(theirs)
		t.Cleanup(func() { ours.Close() })
		in := json.NewDecoder(ours)
		return func(line string) (r Response) {
			ours.SetDeadline(time.Now().Add(10 * time.Second))
			if line != "" {
				ours.Write([]byte(line + "\n"))
			}
			if err := in.Decode(&r); err != nil {
				t.Fatal(err)
			}
			return r
		}, ours
	}
	ask, _ := dial()
	if r := ask(`{"op": "ping"}`); !r.OK || r.Protocol != Protocol {
		t.Errorf("ping: %+v", r)
	}
	r := ask(`{"op": "query", "q": "dim the lamp Red Wine"}`)
	want := []action.Extra{{Name: "Color it Red Wine", Cmd: "echo 'Red Wine'"}}
	if len(r.Results) == 0 || r.Results[0].Cmd != "true 'Red Wine'" || !slices.Equal(r.Results[0].Actions, want) {
		t.Fatalf("query: %+v", r.Results)
	}

	hear, listener := dial()
	if r := hear(`{"op": "subscribe"}`); !r.OK || r.Changed {
		t.Errorf("subscribe: %+v", r)
	}
	block("Lamp, changed")
	if r := hear(""); !r.OK || !r.Changed {
		t.Errorf("after a change: %+v", r)
	}
	listener.Close()
	if r := ask(`{"op": "ping"}`); !r.OK {
		t.Error("a listener that left took the others with it")
	}
}
