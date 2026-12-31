package engine

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/tuklu/nZlauncher/internal/action"
	"github.com/tuklu/nZlauncher/internal/cage"
	"github.com/tuklu/nZlauncher/internal/intent"
	"github.com/tuklu/nZlauncher/internal/portable"
	"github.com/tuklu/nZlauncher/internal/shell"
)

const (
	askExact = 0.9 // says it in so many words: ahead of the grammar
	askSure  = 0.75
	askMaybe = 0.6 // worth showing when nothing else matched
	maybes   = 3
)

// answerAsk is what the blocks offer for the matches from least up.
func (s snapshot) answerAsk(matches []intent.Asked, least float64) []action.Action {
	var acts []action.Action
	taken := 0
	for _, m := range slices.Concat(s.own(matches), s.others(matches)) {
		if taken == maybes {
			break
		}
		if m.Score < least {
			continue
		}
		if got := s.actionsFor(m); len(got) > 0 {
			acts = append(acts, without(got, acts)...)
			taken++
		}
	}
	return acts
}

// own leaves out what matched in added blocks, others is only that.
func (s snapshot) own(matches []intent.Asked) []intent.Asked {
	return slices.DeleteFunc(slices.Clone(matches), func(m intent.Asked) bool { return s.added[m.ID] })
}

func (s snapshot) others(matches []intent.Asked) []intent.Asked {
	return slices.DeleteFunc(slices.Clone(matches), func(m intent.Asked) bool { return !s.added[m.ID] })
}

func (s snapshot) actionsFor(m intent.Asked) []action.Action {
	if i := slices.IndexFunc(s.linked, func(a action.Action) bool { return a.ID == m.ID }); i >= 0 {
		if s.linked[i].List != "" {
			return s.rows(s.linked[i], m.Rest) // what it looks for, not text it keeps
		}
		return s.rows(s.linked[i], s.asTyped(m.Rest))
	}
	if a, ok := s.slotted[m.ID]; ok {
		n, rest := strconv.Itoa(m.Minutes), s.asTyped(m.Rest)
		a.Name = strings.NewReplacer("{minutes}", n, "{rest}", rest).Replace(a.Name)
		a.Cmd = strings.NewReplacer("{minutes}", n, "{rest}", shell.Quote(rest)).Replace(a.Cmd)
		return runnable(a)
	}
	for _, a := range s.actions {
		if a.ID == m.ID {
			return []action.Action{a}
		}
	}
	return nil
}

// runnable is the entry once its command is complete: caged when it is from
// an added block, in a terminal when it wants one.
func runnable(a action.Action) []action.Action {
	a.Cmd = cage.Command(a)
	if a.Terminal {
		a.Cmd = inTerminal(a.Cmd)
	}
	if a.Cmd == "" {
		return nil
	}
	return []action.Action{a}
}

func without(acts, shown []action.Action) []action.Action {
	return slices.DeleteFunc(slices.Clone(acts), func(a action.Action) bool {
		return slices.ContainsFunc(shown, func(b action.Action) bool { return a.ID == b.ID })
	})
}

// inTerminal runs a script in a terminal that waits for a key at the end.
func inTerminal(script string) string {
	return portable.Terminal("bash -c " + shell.Quote(fmt.Sprintf("%s; printf '\\n[done] press any key'; read -n1 -s", script)))
}

// learned puts what was picked for this sentence before at the top.
func (s snapshot) learned(q string, acts []action.Action) []action.Action {
	picked := s.model.AliasBonuses(q)
	var first []action.Action
	for _, a := range append(slices.Clone(acts), s.suggestions(q)...) {
		if picked[a.ID] > 0 {
			first = append(first, a)
		}
	}
	return append(first, without(acts, first)...)
}
