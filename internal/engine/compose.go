package engine

import (
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/tuklu/nZlauncher/internal/action"
	"github.com/tuklu/nZlauncher/internal/files"
	"github.com/tuklu/nZlauncher/internal/intent"
	"github.com/tuklu/nZlauncher/internal/portable"
	"github.com/tuklu/nZlauncher/internal/providers"
	"github.com/tuklu/nZlauncher/internal/shell"
)

const mostSteps = 6

var between = regexp.MustCompile(`\s*,\s*(?:and\s+|then\s+)*|\s+(?:and then|then|and|&)\s+`)

// composed is a sentence that asks for more than one thing, or for one at
// another time. nil when a block takes the whole sentence itself: "shut down
// in 10 minutes", "remind me to eat and drink".
func (s snapshot) composed(ctx queryContext, q string) (action.Action, bool) {
	if !strings.Contains(q, " ") {
		return action.Action{}, false
	}
	if _, slot, _, ok := s.fillSlot(q, intent.Content(intent.Words(q))); ok && slot == sentenceSlot {
		return action.Action{}, false
	}
	if own := s.own(s.asks.Match(q, files.Named)); len(own) > 0 &&
		(own[0].Score >= askExact && !own[0].Value || own[0].Score >= askSure && own[0].Minutes > 0) {
		return action.Action{}, false
	}
	if a, ok := s.later(ctx, q); ok {
		return a, true
	}
	return s.several(ctx, q)
}

func (s snapshot) several(ctx queryContext, q string) (action.Action, bool) {
	parts := between.Split(q, -1)
	if len(parts) < 2 || len(parts) > mostSteps {
		return action.Action{}, false
	}
	acts := make([]action.Action, len(parts))
	before := ""
	for i, part := range parts {
		a, said, ok := s.sharing(ctx, part, before, parts[len(parts)-1])
		if !ok {
			return action.Action{}, false
		}
		acts[i], before = a, said
	}
	return together(acts), true
}

// sharing reads one part of a sentence, which may leave a word to another:
// "turn off wifi and bluetooth", "wifi and bluetooth off".
func (s snapshot) sharing(ctx queryContext, part, before, last string) (a action.Action, said string, ok bool) {
	if a, ok := s.meansOne(ctx, part); ok {
		return a, part, true
	}
	words := strings.Fields(before)
	for n := len(words) - 1; n > 0; n-- {
		said := strings.Join(words[:n], " ") + " " + part
		if a, ok := s.meansOne(ctx, said); ok {
			return a, said, true
		}
	}
	words = strings.Fields(last)
	for n := 1; n < len(words); n++ {
		said := part + " " + strings.Join(words[n:], " ")
		if a, ok := s.meansOne(ctx, said); ok {
			return a, said, true
		}
	}
	return action.Action{}, "", false
}

func together(acts []action.Action) action.Action {
	var ids, names, cmds, undos []string
	for _, a := range acts {
		ids, names = append(ids, a.ID), append(names, a.Name)
		cmd := "( " + a.Cmd + " )"
		if a.Group == "app" || a.Terminal {
			cmd += " &" // it runs until it is closed
		}
		cmds = append(cmds, cmd)
		if a.Undo != "" {
			undos = append(undos, a.Undo)
		}
	}
	all := action.Action{ID: "do:" + strings.Join(ids, "+"), Name: strings.Join(names, ", then "), Icon: "󰐊", Group: "several",
		Cmd: strings.Join(cmds, "\n")}
	if len(undos) == len(acts) {
		slices.Reverse(undos)
		all.Undo = strings.Join(undos, " and ")
	}
	return all
}

// moment is when to do something, or until when.
type moment struct {
	after    time.Duration
	clock    bool // a time of day, which a suspended machine keeps to
	until    bool
	battery  int // percent
	sentence string
}

var batteryLow = regexp.MustCompile(`\b(?:when|if|once)\s+(?:the\s+|my\s+)?battery\s+(?:is\s+|gets\s+|goes\s+|drops\s+|falls\s+)?(?:to\s+)?(?:under|below|less than|lower than)\s+(\d{1,2})\s*(?:%|percent\b)?`)

// readMoment takes the time from the start or the end of a sentence.
func readMoment(q string, now time.Time) (moment, bool) {
	if at := batteryLow.FindStringSubmatchIndex(q); at != nil && (at[0] == 0 || at[1] == len(q)) {
		n, _ := strconv.Atoi(q[at[2]:at[3]])
		return moment{battery: n, sentence: strings.Trim(q[:at[0]]+q[at[1]:], " ,")}, n > 0
	}
	ws := intent.Words(q)
	for i := range ws {
		m, n := moment{}, 0
		switch strings.ToLower(ws[i].Raw) {
		case "in", "after":
			m.after, n = intent.Duration(ws, i+1)
		case "for":
			m.after, n = intent.Duration(ws, i+1)
			m.until = true
		case "at":
			m.after, n = providers.ClockUntil(ws[i+1:], now, true)
			m.clock = true
		case "until", "till", "til":
			m.until = true
			if m.after, n = intent.Duration(ws, i+1); n == 0 {
				m.after, n = providers.ClockUntil(ws[i+1:], now, true)
				m.clock = true
			}
		}
		end := i + 1 + n
		if n == 0 || i > 0 && end < len(ws) {
			continue
		}
		m.sentence = strings.Trim(intent.RawJoin(append(slices.Clone(ws[:i]), ws[end:]...)), " ,")
		return m, m.sentence != ""
	}
	return moment{}, false
}

// later is an action at another time, or for a while: "lock the screen in 10
// minutes", "dnd until 6", "power saver when the battery is under 20".
func (s snapshot) later(ctx queryContext, q string) (action.Action, bool) {
	when, ok := readMoment(q, ctx.now)
	if !ok || !portable.Have("systemd-run") {
		return action.Action{}, false
	}
	a, ok := s.meansOne(ctx, when.sentence)
	if !ok {
		a, ok = s.several(ctx, when.sentence)
	}
	if !ok && when.until {
		a, ok = s.meansOne(ctx, "turn on "+when.sentence)
	}
	if !ok {
		return action.Action{}, false
	}
	at := ctx.now.Add(when.after)
	clock := at.Format("15:04")
	switch {
	case when.battery > 0:
		levels, _ := filepath.Glob("/sys/class/power_supply/BAT*/capacity")
		if len(levels) == 0 {
			return action.Action{}, false
		}
		label := fmt.Sprintf("%s when the battery is under %d%%", a.Name, when.battery)
		wait := fmt.Sprintf(`while [ "$(cat %s)" -ge %d ]; do sleep 60; done`+"\n", shell.Quote(levels[0]), when.battery)
		return planned(a, label, plan(label, "", wait+a.Cmd)), true
	case when.until:
		if a.Undo == "" {
			return action.Action{}, false
		}
		back := "nzlauncher do " + shell.Quote(a.Undo)
		first := a
		a = planned(a, a.Name+" until "+clock, "( "+a.Cmd+" )\n"+plan(a.Name+" until "+clock, when.timer(at), back))
		a.Undo = first.Undo
		return a, true
	}
	label := a.Name + " at " + clock
	return planned(a, label, plan(label, when.timer(at), a.Cmd)), true
}

func (m moment) timer(at time.Time) string {
	if m.clock {
		return "--on-calendar=" + shell.Quote(at.Format("2006-01-02 15:04:05"))
	}
	return fmt.Sprintf("--on-active=%d", int(m.after.Seconds()))
}

func planned(a action.Action, name, cmd string) action.Action {
	return action.Action{ID: "later:" + a.ID, Name: name, Icon: "󰔛", Group: "later", Cmd: cmd}
}

// plan hands a command to systemd, which runs it also when the launcher and
// its daemon are gone. The @planned list finds it by the unit's name. An app
// it opens stays when the unit is done.
func plan(label, timer, cmd string) string {
	if timer != "" {
		timer += " --timer-property=AccuracySec=1s"
	}
	return fmt.Sprintf(`systemd-run --user --quiet --collect --property=KillMode=process --expand-environment=no --unit="%s$(date +%%s%%N)" --description=%s %s sh -c %s && notify-send -u low %s || notify-send %s`,
		providers.PlannedUnit, shell.Quote(label), timer, shell.Quote(cmd), shell.Quote(label), shell.Quote("Could not plan: "+label))
}

// steps is a routine's command: each step is a sentence, understood when it
// runs.
func steps(a action.Action) string {
	quoted := make([]string, len(a.Steps))
	for i, step := range a.Steps {
		quoted[i] = shell.Quote(step)
	}
	return "nzlauncher do " + strings.Join(quoted, " ") + " || notify-send " + shell.Quote(a.Name) + " 'A step did not work'"
}
