// Package providers turns system state into actions: applications, windows,
// devices, files, and anything in ~/.config/nzlauncher/providers.d.
package providers

import (
	"strings"

	"github.com/tuklu/nZlauncher/internal/action"
)

// "kill" → ("", true); "kill fire" → ("fire", true); "killer" → ("", false)
func PrefixArg(q, word string) (string, bool) {
	if q == word {
		return "", true
	}
	if rest, ok := strings.CutPrefix(q, word+" "); ok {
		return strings.TrimSpace(rest), true
	}
	return "", false
}

// sources are the lists a block can show, by the name after the "@".
var sources = map[string]func(string) []action.Action{
	"audio":      Audio,
	"awake":      Awake,
	"bluetooth":  Bluetooth,
	"brightness": Brightness,
	"clipboard":  Clipboard,
	"dnd":        DND,
	"emoji":      Emoji,
	"files":      Files,
	"keys":       Keys,
	"kill":       Kill,
	"monitor":    Monitor,
	"nightlight": Nightlight,
	"planned":    Planned,
	"normal":     Normal,
	"powermode":  Power,
	"remind":     Remind,
	"transcode":  Transcode,
	"volume":     Volume,
	"wallpaper":  Wallpaper,
	"wifi":       Wifi,
	"workspace":  Workspace,
}

// fromEngine are the lists the engine itself answers.
var fromEngine = map[string]bool{"undo": true, "again": true}

// IsSource reports whether a block's list names something there is.
func IsSource(list string) bool {
	name, ok := strings.CutPrefix(list, "@")
	return !ok || sources[name] != nil || fromEngine[name]
}

// List is the rows of an entry's list for q, see action.Action.
func List(a action.Action, q string) []action.Action {
	if name, ok := strings.CutPrefix(a.List, "@"); ok {
		if source := sources[name]; source != nil {
			return source(q)
		}
		return nil
	}
	return script(a, q)
}
