// Package action defines the unit every provider produces and every face renders.
package action

import (
	"regexp"
	"strings"
)

// Extra is another thing a result can do, besides its own command.
type Extra struct {
	Name string `toml:"name" json:"name"`
	Cmd  string `toml:"cmd" json:"cmd"`
}

type Action struct {
	ID       string   `toml:"id"`
	Name     string   `toml:"name"`
	Icon     string   `toml:"icon"`
	IconName string   `toml:"icon_name"`
	Group    string   `toml:"group"`
	Cmd      string   `toml:"cmd"`
	Keywords []string `toml:"keywords"`
	// Actions are what else it can do, a face shows them on a key.
	Actions []Extra `toml:"actions"`
	// Hint is the short right-hand column: a key combo, a size, a date.
	// Faces show the group when it is empty.
	Hint string `toml:"hint"`
	// Preview is a file a face may show beside the list: an image, or text.
	Preview string `toml:"-"`
	// From and To are the two sides of a conversion, for a face that shows
	// them apart.
	From string `toml:"-"`
	To   string `toml:"-"`
	// Requires names programs the command needs besides its first word;
	// a catalog entry whose programs are not installed is hidden.
	Requires []string `toml:"requires"`
	// Class is the window class an app's windows carry, or a window's own:
	// it ties an app to its open windows. Not from the catalog.
	Class string `toml:"-"`
	// Unless hides an entry when one of these is installed: a portable
	// screenshot entry gives way to neZha's screenshot script.
	Unless []string `toml:"unless"`
	// Say is how people ask for it, whole phrases.
	Say []string `toml:"say"`
	// Open is a query whose results answer the ask, instead of a command.
	Open string `toml:"open"`
	// Words open it when a query starts with one, the rest of the query is
	// what it gets: "wifi home".
	Words []string `toml:"words"`
	// List is where its rows come from: "@wifi" is a source nzlauncher has,
	// anything else a shell command that gets the rest of the query as $1 and
	// prints an id, a command and a name per line, tabs between them.
	List string `toml:"list"`
	// Terminal runs the command in a terminal that stays open after it.
	Terminal bool `toml:"terminal"`
	// Fallback offers it below the web search for any sentence, which its
	// name and command get as {query}.
	Fallback bool `toml:"fallback"`
	// Careful is for what cannot be taken back: a sentence has to say it for
	// it to come first.
	Careful bool `toml:"careful"`
	// Undo is a query that takes it back.
	Undo string `toml:"undo"`
	// Tells is a shell command whose first line is the answer, shown in place
	// of the name when the entry comes first.
	Tells string `toml:"tells"`
	// Steps are sentences to do one after the other, instead of a command.
	Steps []string `toml:"steps"`
	// Desktop limits an entry to these desktops or compositors.
	Desktop []string `toml:"desktop"`
	// Home is the folder of the block's file, where its list runs.
	Home string `toml:"-"`
	// Dir is the folder of the added block it is from, empty for everything
	// that is the user's own; its commands run caged with what Allow names.
	Dir   string   `toml:"-"`
	Allow []string `toml:"-"`
}

// WithExtras is a with each of its other actions changed; the ones it had
// may be shared.
func (a Action) WithExtras(change func(Extra) Extra) Action {
	changed := make([]Extra, len(a.Actions))
	for i, e := range a.Actions {
		changed[i] = change(e)
	}
	a.Actions = changed
	return a
}

// Choices is what a face lists when asked what else a result can do: the
// result itself, then its other actions, each to run like any result.
func (a Action) Choices() []Action {
	choices := []Action{a}
	for _, e := range a.Actions {
		choices = append(choices, Action{ID: a.ID, Name: e.Name, Cmd: e.Cmd, Preview: a.Preview})
	}
	return choices
}

var reopens = regexp.MustCompile(`^nzlauncher bar (?:"([^"$` + "`" + `\\]*)"|'([^']*)')$`)

// Refill is the query an action only reopens the launcher with. A face puts
// it in its box instead of running the command.
func (a Action) Refill() (string, bool) {
	m := reopens.FindStringSubmatch(strings.TrimSpace(a.Cmd))
	if m == nil {
		return "", false
	}
	return m[1] + m[2], true
}

// Badge is what goes in the right-hand column.
func (a Action) Badge() string {
	if a.Hint != "" {
		return a.Hint
	}
	return a.Group
}

// Source is the hint of a conversion without the side that shows already:
// where its numbers are from.
func (a Action) Source() string {
	return strings.TrimPrefix(strings.TrimPrefix(a.Hint, a.From), " · ")
}

func (a Action) Display() string {
	if a.Icon != "" {
		return a.Icon + "  " + a.Name
	}
	return a.Name
}
