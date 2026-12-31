package engine

import (
	"slices"
	"strings"
	"time"

	"github.com/tuklu/nZlauncher/internal/action"
	"github.com/tuklu/nZlauncher/internal/blocks"
	"github.com/tuklu/nZlauncher/internal/intent"
	"github.com/tuklu/nZlauncher/internal/portable"
	"github.com/tuklu/nZlauncher/internal/providers"
	"github.com/tuklu/nZlauncher/internal/shell"
)

// slotPhrase is a phrase of a block whose value the grammar works out:
//
//	volume {level}       up, down 10, 40%, mute
//	wifi {on|off}        one of the choices
//	remind {sentence}    all of it, wherever the word is
type slotPhrase struct {
	id      string
	slot    string // levelSlot, sentenceSlot or choiceSlot
	words   []string
	choices []choice
}

type choice struct {
	words   []string // as the grammar knows them
	written string
}

const (
	levelSlot    = "{level}"
	choiceSlot   = "{choice}"
	sentenceSlot = "{sentence}"
)

func slotPhrases(acts []action.Action) []slotPhrase {
	var found []slotPhrase
	for _, a := range acts {
		for _, say := range a.Say {
			slot := blocks.GrammarSlot(say)
			if slot == "" {
				continue
			}
			p := slotPhrase{id: a.ID, slot: slot}
			text := strings.Replace(say, slot, " ", 1)
			switch slot {
			case sentenceSlot:
				p.words = strings.Fields(strings.ToLower(text))
			case levelSlot:
				p.words = canons(text)
			default:
				p.slot, p.words, p.choices = choiceSlot, canons(text), nil
				for c := range strings.SplitSeq(strings.Trim(slot, "{}"), "|") {
					p.choices = append(p.choices, choice{canons(c), c})
				}
			}
			if len(p.words) > 0 || p.slot == choiceSlot {
				found = append(found, p)
			}
		}
	}
	return found
}

func canons(text string) []string {
	var out []string
	for _, w := range intent.Content(intent.Words(text)) {
		out = append(out, w.Canon)
	}
	return out
}

// fillSlot finds the phrase the sentence fills. {sentence} goes first,
// "remind me to turn wifi off" is no toggle, and a level last. Phrases of
// added blocks are for fillAdded.
func (s snapshot) fillSlot(q string, words []intent.Word) (id, slot, value string, ok bool) {
	return s.fill(q, words, false)
}

// fillAdded is fillSlot for the added blocks, once nothing else took the
// sentence: theirs may be "open {sentence}".
func (s snapshot) fillAdded(q string, words []intent.Word) (id, slot, value string, ok bool) {
	return s.fill(q, words, true)
}

func (s snapshot) fill(q string, words []intent.Word, added bool) (id, slot, value string, ok bool) {
	typed := strings.Fields(strings.ToLower(q))
	for i, w := range typed {
		typed[i] = strings.TrimRight(w, ",?!;:.")
	}
	for _, slot := range []string{sentenceSlot, choiceSlot, levelSlot} {
		for _, p := range s.phrases {
			if p.slot != slot || s.added[p.id] != added || !s.has(p.id) {
				continue
			}
			value := ""
			if slot == sentenceSlot {
				if !slices.ContainsFunc(p.words, func(w string) bool { return !slices.Contains(typed, w) }) {
					value = q
				}
			} else if others, all := withoutWords(words, p.words); !all {
				continue
			} else if slot == choiceSlot {
				value = p.choice(others)
			} else {
				value = levelArg(others)
			}
			if value != "" {
				return p.id, slot, value, true
			}
		}
	}
	return "", "", "", false
}

// ownRefill is false for a row of an added block that would fill the box with
// anything but a word of that same block: what is typed there runs outside
// the cage, as a plugin or a shell command.
func (s snapshot) ownRefill(a action.Action) bool {
	q, refills := a.Refill()
	if a.Dir == "" || !refills {
		return true
	}
	word, _, _ := strings.Cut(strings.ToLower(strings.TrimSpace(q)), " ")
	list, _, ok := s.typed(q, func(action.Action) bool { return true })
	return ok && list.Dir == a.Dir && !providers.IsPlugin(word) && !portable.Have(word)
}

// has reports whether an entry that takes a value fits this machine.
func (s snapshot) has(id string) bool {
	_, ok := s.slotted[id]
	return ok || slices.ContainsFunc(s.linked, func(a action.Action) bool { return a.ID == id })
}

// withoutWords is the sentence less the phrase's words; all is false when
// one of them is not there.
func withoutWords(ws []intent.Word, phrase []string) (others []intent.Word, all bool) {
	found := map[string]bool{}
	for _, w := range ws {
		if slices.Contains(phrase, w.Canon) {
			found[w.Canon] = true
		} else {
			others = append(others, w)
		}
	}
	return others, !slices.ContainsFunc(phrase, func(p string) bool { return !found[p] })
}

// choiceFiller are the words around a choice: "switch to balanced mode".
var choiceFiller = map[string]bool{"turn": true, "switch": true, "set": true, "go": true, "mode": true, "on": true}

// choice is the one the words name, "" when they say anything else too. Of
// "warm" and "warm white" the longer one wins.
func (p slotPhrase) choice(ws []intent.Word) string {
	said := make([]string, len(ws))
	for i, w := range ws {
		said[i] = w.Canon
	}
	picked, at := choice{}, 0
	for _, c := range p.choices {
		for i := 0; i+len(c.words) <= len(said); i++ {
			if len(c.words) > len(picked.words) && slices.Equal(said[i:i+len(c.words)], c.words) {
				picked, at = c, i
			}
		}
	}
	for i, w := range said {
		if (i < at || i >= at+len(picked.words)) && !choiceFiller[w] {
			return ""
		}
	}
	return picked.written
}

// asTyped is text from the query with the capitals it was typed with: matching
// is done in lower case, but a note about Bob is not about bob.
func (s snapshot) asTyped(text string) string {
	lower := strings.ToLower(s.raw)
	if at := strings.Index(lower, strings.ToLower(text)); at >= 0 && len(lower) == len(s.raw) {
		return s.raw[at : at+len(text)]
	}
	words := strings.Fields(text)
	for i, w := range words {
		for _, typed := range strings.Fields(s.raw) {
			if typed = strings.Trim(typed, `,.?!;:"()`); strings.EqualFold(typed, w) {
				words[i] = typed
				break
			}
		}
	}
	return strings.Join(words, " ")
}

// withValue is an entry with its slot filled.
func (s snapshot) withValue(id, slot, value string) []action.Action {
	if slot == sentenceSlot {
		value = s.asTyped(value)
	}
	if a, ok := s.slotted[id]; ok {
		a.Name = strings.ReplaceAll(a.Name, slot, value)
		a.Cmd = strings.ReplaceAll(a.Cmd, slot, shell.Quote(value))
		return runnable(a)
	}
	i := slices.IndexFunc(s.linked, func(a action.Action) bool { return a.ID == id })
	if i < 0 {
		return nil
	}
	a := s.linked[i]
	if a.List == "" || slot != choiceSlot || value != "on" && value != "off" {
		if strings.Contains(a.Open, slot) || slot == choiceSlot && a.List == "" {
			a.Open, value = strings.ReplaceAll(a.Open, slot, value), ""
		}
		return s.rows(a, value)
	}
	all := s.rows(a, "")
	// already in that state: show what there is, its hint says so
	if kept := keepWord(all, value); len(kept) > 0 {
		return kept
	}
	return all
}

// rows are the results of an entry that lists or opens something.
func (s snapshot) rows(a action.Action, rest string) []action.Action {
	if a.List != "" {
		return s.listed(a, rest)
	}
	q := strings.TrimSpace(strings.ReplaceAll(a.Open, "{rest}", rest))
	lists := func(b action.Action) bool { return b.List != "" }
	builtin := snapshot{linked: s.builtin}
	if a.Dir != "" {
		// an added block opens its own lists and the built-in ones, not the
		// user's, which run outside its cage
		if list, arg, ok := s.typed(q, func(b action.Action) bool { return lists(b) && b.Dir == a.Dir }); ok {
			return s.listed(list, arg)
		}
		if list, arg, ok := builtin.typed(q, lists); ok {
			return s.listed(list, arg)
		}
		return nil
	}
	if list, arg, ok := s.typed(q, lists); ok {
		return s.listed(list, arg)
	}
	// a built-in list keeps answering a block that opens it, also when the
	// block that gave it its word is replaced
	if list, arg, ok := builtin.typed(q, lists); ok {
		return s.listed(list, arg)
	}
	word, arg, _ := strings.Cut(q, " ")
	acts, _ := providers.Plugin(word, arg)
	return acts
}

func (s snapshot) listed(a action.Action, rest string) []action.Action {
	if rows, ok := s.follow(a); ok {
		return rows
	}
	return providers.List(a, rest)
}

// typed finds the entry whose word q starts with, and what follows as typed.
func (s snapshot) typed(q string, among func(action.Action) bool) (a action.Action, rest string, ok bool) {
	lower := strings.ToLower(q)
	for _, a := range s.linked {
		if !among(a) {
			continue
		}
		for _, w := range a.Words {
			if _, ok := providers.PrefixArg(lower, w); ok {
				return a, strings.TrimSpace(q[min(len(w), len(q)):]), true
			}
		}
	}
	return action.Action{}, "", false
}

// byPrefix answers a query whose first word opens a list. A bare word with
// nothing behind it here ("bt" without Bluetooth) is a search like any other.
func (s snapshot) byPrefix(q string) ([]action.Action, bool) {
	if a, rest, ok := s.typed(q, func(a action.Action) bool { return a.Dir == "" }); ok {
		acts := s.rows(a, rest)
		return acts, len(acts) > 0 || rest != ""
	}
	word, rest, _ := strings.Cut(strings.ToLower(q), " ")
	return providers.Plugin(word, strings.TrimSpace(rest))
}

// addedByPrefix is byPrefix for the added blocks. They come after what the
// user has under that name, an app or a plugin.
func (s snapshot) addedByPrefix(q string) []action.Action {
	if a, rest, ok := s.typed(q, func(a action.Action) bool { return a.Dir != "" }); ok {
		return s.rows(a, rest)
	}
	return nil
}

// byWord is the list a word of the grammar stands for.
func (s snapshot) byWord(word, rest string) []action.Action {
	for _, a := range s.linked {
		if slices.Contains(a.Words, word) {
			return s.rows(a, rest)
		}
	}
	return nil
}

func fromList(name string) func(action.Action) bool {
	return func(a action.Action) bool { return a.List == name }
}

// Filled is the entry whose slot a sentence fills, and with what.
func Filled(sentence string) (id, value string, ok bool) {
	snap, err := cache.snapshot(time.Now())
	if err != nil {
		return "", "", false
	}
	q := strings.ToLower(strings.TrimSpace(sentence))
	words := intent.Content(intent.Words(q))
	if id, _, value, ok = snap.fillSlot(q, words); !ok {
		id, _, value, ok = snap.fillAdded(q, words)
	}
	return id, value, ok
}
