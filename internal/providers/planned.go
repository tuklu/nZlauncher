package providers

import (
	"encoding/json"
	"os/exec"
	"strings"

	"github.com/tuklu/nZlauncher/internal/action"
	"github.com/tuklu/nZlauncher/internal/shell"
)

// PlannedUnit starts the name of every unit that waits to run something.
const PlannedUnit = "nzlauncher-later-"

// planned: what was asked for later and has not run yet, Enter cancels it.
func Planned(string) []action.Action {
	out, err := exec.Command("systemctl", "--user", "list-units", "--output=json", PlannedUnit+"*").Output()
	if err != nil {
		return nil
	}
	var units []struct{ Unit, Description string }
	if json.Unmarshal(out, &units) != nil {
		return nil
	}
	var acts []action.Action
	for _, u := range units {
		acts = append(acts, action.Action{ID: "planned:cancel", Name: "Cancel: " + u.Description, Icon: "󰔛", Group: "later",
			Cmd: "systemctl --user stop " + shell.Quote(u.Unit) + " && notify-send -u low " + shell.Quote("Cancelled: "+strings.TrimSpace(u.Description))})
	}
	if len(acts) == 0 {
		return []action.Action{{ID: "planned:none", Name: "Nothing Planned", Icon: "󰔛", Group: "later", Cmd: "true"}}
	}
	return acts
}
