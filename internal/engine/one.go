package engine

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/tuklu/nZlauncher/internal/action"
	"github.com/tuklu/nZlauncher/internal/blocks"
	"github.com/tuklu/nZlauncher/internal/files"
	"github.com/tuklu/nZlauncher/internal/intent"
	"github.com/tuklu/nZlauncher/internal/learn"
)

// meansOne is the one thing a sentence asks for, when there is no doubt: what
// runs without being looked at first, several at once or later, goes through
// here. A list to pick from or a guess is none.
func (s snapshot) meansOne(ctx queryContext, q string) (action.Action, bool) {
	q = strings.ToLower(strings.TrimSpace(q))
	a, ok := s.only(ctx, q)
	if _, refills := a.Refill(); !ok || refills || a.Cmd == "" || a.Group == "fallback" {
		return action.Action{}, false
	}
	if !a.Careful && !s.careful[a.ID] || strings.EqualFold(a.Name, q) {
		return a, true
	}
	return a, slices.ContainsFunc(s.asks.Match(q, files.Named), func(m intent.Asked) bool { return m.ID == a.ID && m.Score == 1 })
}

func (s snapshot) only(ctx queryContext, q string) (action.Action, bool) {
	words := intent.Content(intent.Words(q))
	if len(words) == 0 {
		return action.Action{}, false
	}
	if id, slot, value, ok := s.fillSlot(q, words); ok {
		acts := s.withValue(id, slot, value)
		if slot == choiceSlot && (value == "on" || value == "off") && len(acts) > 0 {
			return s.switched(id, value, acts), true
		}
		return sole(acts)
	}
	matches := s.own(s.asks.Match(q, files.Named))
	if len(matches) > 0 && matches[0].Score >= askExact && !matches[0].Value &&
		(len(matches) == 1 || matches[1].Score < matches[0].Score) {
		lists := slices.ContainsFunc(s.linked, func(a action.Action) bool { return a.ID == matches[0].ID })
		if acts := s.actionsFor(matches[0]); !lists && len(acts) > 0 {
			return acts[0], true
		}
	}
	for _, a := range s.actions {
		if a.Dir == "" && strings.EqualFold(a.Name, q) {
			return a, true
		}
	}
	if len(words) < 2 {
		return action.Action{}, false
	}
	arg := strings.ToLower(intent.RawJoin(words[1:]))
	switch words[0].Canon {
	case "open", "connect", "disconnect":
		acts := s.nlIntent(ctx, q)
		if len(acts) > 0 && acts[0].Group != "fallback" && matchScore(acts[0], strings.Fields(arg)) >= scoreWordPrefix*len(strings.Fields(arg)) {
			return acts[0], true
		}
	case "go", "switch":
		if acts := s.nlIntent(ctx, q); words[1].Canon == "workspace" && len(acts) > 0 {
			return acts[0], true
		}
	}
	return action.Action{}, false
}

func sole(acts []action.Action) (action.Action, bool) {
	if len(acts) != 1 {
		return action.Action{}, false
	}
	return acts[0], true
}

// switched is the row that brings the list's switch to value, or nothing to
// do when it is there already.
func (s snapshot) switched(id, value string, acts []action.Action) action.Action {
	if kept := keepWord(acts, value); len(kept) > 0 {
		return kept[0]
	}
	other := map[string]string{"on": "off", "off": "on"}[value]
	already := action.Action{ID: id + ":already", Name: "Already " + strings.ToUpper(value[:1]) + value[1:], Cmd: "true"}
	if i := slices.IndexFunc(s.linked, func(a action.Action) bool { return a.ID == id }); i >= 0 && len(s.linked[i].Words) > 0 {
		word := s.linked[i].Words[0]
		already.Name = strings.ToUpper(word[:1]) + word[1:] + " " + already.Name
		already.Undo = word + " " + other
	}
	return already
}

// Do is what a sentence asks for when it is clear enough to run unseen.
func Do(sentence string) (action.Action, error) {
	now := time.Now()
	snap, err := cache.snapshot(now)
	if err != nil {
		return action.Action{}, err
	}
	snap.raw = sentence
	ctx := snap.context("", now)
	if a, ok := snap.clear(ctx, sentence); ok {
		return a, nil
	}
	return action.Action{}, fmt.Errorf("%q does not say one thing to do", sentence)
}

// clear is what a sentence asks for, one thing or several, without doubt.
func (s snapshot) clear(ctx queryContext, sentence string) (action.Action, bool) {
	if a, ok := s.composed(ctx, strings.ToLower(strings.TrimSpace(sentence))); ok {
		return a, true
	}
	return s.meansOne(ctx, sentence)
}

func (s snapshot) context(focused string, now time.Time) queryContext {
	return queryContext{model: s.model, now: now, ssid: s.ssid, settings: s.settings, focused: focused}
}

// follow is the rows of the lists that are about what was run last.
func (s snapshot) follow(a action.Action) (rows []action.Action, ok bool) {
	last := s.model
	s.model = learn.BuildModel(nil) // what was asked with "again" is not asked again
	ctx := s.context("", time.Now())
	switch a.List {
	case "@undo":
		if e := last.Undoable(ctx.now); e != nil {
			if back, ok := s.clear(ctx, e.Undo); ok {
				back.ID, back.Name, back.Hint = "undo", "Undo: "+back.Name, "you had: "+cmp.Or(e.Query, e.ID)
				return []action.Action{back}, true
			}
		}
		return nil, true
	case "@again":
		if e := last.Repeatable(); e != nil {
			found := s.found(ctx, e.Query)
			if i := slices.IndexFunc(found, func(a action.Action) bool { return a.ID == e.ID }); i >= 0 {
				same := found[i]
				same.ID, same.Name = "again", "Again: "+same.Name
				return []action.Action{same}, true
			}
		}
		return nil, true
	}
	return nil, false
}

var examples = strings.NewReplacer(" {sentence}", " me in 20 minutes to stretch", "{minutes}", "10 minutes", "{rest}", "firefox")

// spelled is a phrase with its slot filled in, once for each thing it can be.
func spelled(say string) []string {
	slot := blocks.GrammarSlot(say)
	switch slot {
	case "", sentenceSlot:
		return []string{examples.Replace(say)}
	case levelSlot:
		return []string{strings.Replace(say, slot, "up", 1), strings.Replace(say, slot, "down", 1), strings.Replace(say, slot, "40", 1), strings.Replace(say, slot, "mute", 1)}
	}
	var all []string
	for choice := range strings.SplitSeq(strings.Trim(slot, "{}"), "|") {
		all = append(all, strings.Replace(say, slot, choice, 1))
	}
	return all
}

// Sentences is one way to say each thing the blocks can do, but for what
// cannot be taken back: a model is not to come up with that.
func Sentences() ([]string, error) {
	snap, err := cache.snapshot(time.Now())
	if err != nil {
		return nil, err
	}
	var said []string
	add := func(a action.Action) {
		if snap.careful[a.ID] {
			return
		}
		if len(a.Say) > 0 {
			said = append(said, spelled(a.Say[0])...)
		} else if a.Group != "app" && a.Name != "" {
			said = append(said, a.Name)
		}
	}
	for _, a := range slices.Concat(snap.actions, snap.linked) {
		add(a)
	}
	for _, id := range slices.Sorted(maps.Keys(snap.slotted)) {
		add(snap.slotted[id])
	}
	return append(said, "open firefox"), nil
}

// Knows reports whether a sentence leads to something here that Sentences
// would name, a list to pick from included.
func Knows(sentence string) bool {
	now := time.Now()
	snap, err := cache.snapshot(now)
	if err != nil {
		return false
	}
	q := strings.ToLower(strings.TrimSpace(sentence))
	ctx := snap.context("", now)
	if matches := snap.asks.Match(q, files.Named); len(matches) > 0 && matches[0].Score >= askSure {
		return !snap.careful[matches[0].ID] && len(snap.actionsFor(matches[0])) > 0
	}
	a, sure := snap.clear(ctx, q)
	return sure && a.Group != "several" && !snap.careful[a.ID]
}
