package providers

import (
	"math"
	"strings"
	"time"

	"github.com/tuklu/nZlauncher/internal/action"
	"github.com/tuklu/nZlauncher/internal/intent"
	"github.com/tuklu/nZlauncher/internal/portable"
)

var reminderWords = map[string]bool{"remind": true, "reminder": true, "timer": true, "alarm": true, "remember": true}

// Remind reads a whole sentence: "remind me in 20 minutes to stretch",
// "start a timer for 5 minutes".
func Remind(q string) []action.Action {
	ws := intent.Words(q)
	// every duration counts ("in 2 hours and 30 minutes"); a bare number is
	// minutes only when there is no duration, so "call 911 in 5 min" keeps
	// its 911
	var d time.Duration
	used := make([]bool, len(ws))
	for i := 0; i < len(ws); i++ {
		if got, n := intent.Duration(ws, i); n > 0 && ws[i].Raw != "" {
			d += got
			for k := i; k < i+n; k++ {
				used[k] = true
			}
			if i > 0 && ws[i-1].Canon == "and" && used[max(i-2, 0)] {
				used[i-1] = true
			}
			i += n - 1
		}
	}
	if d == 0 {
		for i, w := range ws {
			if strings.Trim(w.Canon, "0123456789") == "" && strings.Trim(w.Canon, "0") != "" {
				n, _ := intent.Number(w.Canon)
				d, used[i] = time.Duration(n)*time.Minute, true
				break
			}
		}
	}
	// "start a timer", "set a new reminder": the words that ask for it
	asking := func(i int) bool {
		for k := i + 1; k < len(ws); k++ {
			if reminderWords[strings.ToLower(ws[k].Raw)] {
				return true
			}
			if !ws[k].Filler && ws[k].Canon != "new" {
				return false
			}
		}
		return false
	}
	var msg []intent.Word
	for i, w := range ws {
		if used[i] || w.Filler || reminderWords[strings.ToLower(w.Raw)] {
			continue
		}
		switch strings.ToLower(w.Raw) {
		case "about", "after", "that":
			continue
		case "set", "start", "new", "create", "make", "add":
			if asking(i) {
				continue
			}
		}
		msg = append(msg, w)
	}
	if d == 0 {
		// asking for the time needs neZha's script; the timer needs a duration
		if !portable.Have("reminder") {
			return nil
		}
		return []action.Action{{ID: "set-reminder", Name: "Set Reminder…", Icon: "󰔛", Group: "info",
			Cmd: "reminder prompt"}}
	}
	if !portable.CanRemind() {
		return nil
	}
	mins := int(math.Ceil(d.Minutes()))
	text := intent.RawJoin(msg)
	name := "Remind in " + shortDuration(time.Duration(mins)*time.Minute)
	if text != "" {
		name += ": " + text
	}
	return []action.Action{{ID: "remind", Name: name, Icon: "󰔛", Group: "info",
		Hint: time.Now().Add(time.Duration(mins) * time.Minute).Format("15:04"),
		Cmd:  portable.Remind(mins, text)}}
}
