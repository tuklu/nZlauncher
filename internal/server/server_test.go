package server

import (
	"encoding/json"
	"os/exec"
	"testing"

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
