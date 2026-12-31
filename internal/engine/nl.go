package engine

import (
	"fmt"
	"strings"

	"github.com/tuklu/nZlauncher/internal/action"
	"github.com/tuklu/nZlauncher/internal/intent"
	"github.com/tuklu/nZlauncher/internal/learn"
)

// Natural language verb layer: deterministic grammar, no model.
// "set wallpaper to fg1", "wifi off", "disable bluetooth", "launch chromium",
// "connect mx master", "go to workspace 3", "volume up 10", "louder",
// "remind me in 20 minutes to stretch". intent.Words resolves synonyms and
// typos; the first word routes, the rest is the argument as typed.

func (s snapshot) nlIntent(ctx queryContext, q string) []action.Action {
	actions, stats := s.actions, s.stats
	words := intent.Content(intent.Words(q))
	if len(words) == 0 {
		return nil
	}
	verb, rest := words[0].Canon, words[1:]
	arg := intent.RawJoin(rest)

	if id, slot, value, ok := s.fillSlot(q, words); ok {
		return s.withValue(id, slot, value)
	}
	// "turn the bar off": an entry of the catalog that switches it
	if domain, ok := toggleWords(words); ok {
		return catalogToggles(domain, actions)
	}
	// a list called by a name of more than one word, or by another word or
	// spelling for it: "don't sleep until 6pm", "nightlite 3500", "backlight"
	named := strings.Contains(words[0].Raw, " ") || intent.Misspelt(words[0])
	if len(rest) > 0 && named || len(rest) == 0 && words[0].Raw != verb {
		switch verb {
		case "kill", "connect", "disconnect":
		default:
			if acts := s.byWord(verb, arg); len(acts) > 0 || len(rest) == 0 {
				return acts
			}
		}
	}
	if len(rest) == 0 && verb != "connect" && verb != "disconnect" {
		return nil
	}

	switch verb {
	case "set":
		value := levelArg(rest[1:])
		if value == "" {
			value = intent.RawJoin(rest[1:])
		}
		return s.byWord(rest[0].Canon, value)

	case "open":
		pool := keepGroups(append(actions, cache.windowList()...), "app", "window")
		res := openOnce(rank(pool, stats, ctx, arg))
		if u, ok := urlAction(arg); ok {
			res = append(res, u)
		}
		return res

	case "switch", "go", "focus", "where", "show":
		// "ws 3" by number; "the workspace with my nvim" is a window
		if rest[0].Canon == "workspace" && len(rest) == 2 && isDigits(rest[1].Canon) {
			return s.byWord("workspace", rest[1].Canon)
		}
		return windowsFor(rest, stats, ctx)

	case "connect", "disconnect":
		// device entries from both radios; state decides connect vs disconnect
		res := keepContaining(append(s.byWord("bluetooth", arg), s.byWord("wifi", arg)...), "connect")
		if verb == "disconnect" {
			res = keepContaining(res, "disconnect")
		}
		return res

	case "search":
		return []action.Action{searchAction(s.asTyped(arg), ctx.settings)}

	case "find":
		return s.byWord("file", arg)

	case "kill":
		return s.byWord("kill", arg)
	}
	return nil
}

// suggestions are the rows of the two intents a query comes closest to
// without matching one: a typo or a phrasing the grammar does not know still
// lands on something to pick.
func (s snapshot) suggestions(q string) []action.Action {
	var acts []action.Action
	for i, canon := range intent.Suggest(q) {
		if i == 2 {
			break
		}
		acts = append(acts, s.byWord(canon, "")...)
	}
	return acts
}

// levelArg turns the words around "volume" or "brightness" into what the
// provider takes: "40", "+10", "-5", "mute"; "" when they say no level.
func levelArg(ws []intent.Word) string {
	sign, amount, muted := "", "", ""
	for i := 0; i < len(ws); i++ {
		switch c := ws[i].Canon; {
		case c == "up" || c == "down":
			sign = map[string]string{"up": "+", "down": "-"}[c]
		case c == "mute" || c == "unmute":
			muted = c
		case c == "off":
			muted = "mute"
		case c == "mic" || c == "microphone" || c == "input":
			return "" // not the speakers
		case c == "max" || c == "maximum" || c == "full":
			amount = "100"
		case c == "half":
			amount = "50"
		case c == "min" || c == "minimum":
			amount = "1"
		case c == "%" || c == "by" || c == "at" || levelFiller[c]:
		default:
			c = strings.TrimSuffix(c, "%")
			if strings.HasPrefix(c, "+") || strings.HasPrefix(c, "-") {
				sign, c = c[:1], c[1:]
			}
			n, used := intent.Numeral(ws, i) // "forty five"
			ok := used > 0
			if ok {
				i += used - 1
			} else {
				n, ok = intent.Number(c)
			}
			if muted != "" {
				continue // "mute it, i need to make a call"
			}
			if !ok || !(n <= 100) {
				return ""
			}
			amount = fmt.Sprint(int(n))
		}
	}
	switch {
	case muted != "":
		return muted
	case sign != "" && amount == "":
		return sign + "5"
	case sign != "":
		return sign + amount
	}
	return amount
}

// levelFiller are words around a level that say nothing about it:
// "turn up the volume", "volume up a bit", "make it louder".
var levelFiller = map[string]bool{
	"turn": true, "set": true, "it": true, "switch": true, "bit": true, "little": true,
	"slightly": true, "tad": true, "notch": true, "more": true, "now": true,
}

// toggleWords finds what "on" or "off" applies to, in any order. The state
// must open or close the sentence ("on" in the middle is usually a date).
func toggleWords(ws []intent.Word) (domain string, ok bool) {
	if len(ws) < 2 {
		return "", false
	}
	if ws[0].Canon == "turn" || ws[0].Canon == "switch" {
		ws = ws[1:]
	}
	if len(ws) < 2 {
		return "", false
	}
	first, last := ws[0].Canon, ws[len(ws)-1].Canon
	switch {
	case first == "on" || first == "off":
		return intent.RawJoin(ws[1:]), true
	case last == "on" || last == "off":
		return intent.RawJoin(ws[:len(ws)-1]), true
	}
	return "", false
}

// catalogToggles are the entries that switch something: nightlight, idle,
// screensaver, bar.
func catalogToggles(domain string, actions []action.Action) []action.Action {
	domain = strings.ToLower(domain)
	var res []action.Action
	for _, a := range actions {
		if a.Group == "toggle" && strings.Contains(strings.ToLower(a.Name), domain) {
			res = append(res, a)
		}
	}
	return res
}

func keepGroups(actions []action.Action, groups ...string) []action.Action {
	keep := map[string]bool{}
	for _, g := range groups {
		keep[g] = true
	}
	var res []action.Action
	for _, a := range actions {
		if keep[a.Group] {
			res = append(res, a)
		}
	}
	return res
}

func keepContaining(actions []action.Action, sub string) []action.Action {
	var res []action.Action
	for _, a := range actions {
		if strings.Contains(strings.ToLower(a.Name), sub) {
			res = append(res, a)
		}
	}
	return res
}

// keepWord keeps actions whose name has word as a whole word: "Wi-Fi Off"
// for "off", not "Connect Pixel" for "on".
func keepWord(actions []action.Action, word string) []action.Action {
	var res []action.Action
	for _, a := range actions {
		for _, w := range strings.Fields(strings.ToLower(a.Name)) {
			if w == word {
				res = append(res, a)
				break
			}
		}
	}
	return res
}

func isDigits(s string) bool {
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return len(s) > 0
}

// windowWords frame a window search: "the workspace with my nvim", "my yt
// window", "where is the youtube tab".
var windowWords = map[string]bool{
	"workspace": true, "window": true, "windows": true, "tab": true, "with": true, "is": true,
	"has": true, "running": true, "app": true, "that": true, "of": true, "open": true,
	"opened": true, "where": true, "me": true, "my": true, "the": true, "to": true, "one": true,
}

// windowsFor finds open windows by what the words say is in them; focusing
// one takes you to its workspace. nil when no window fits, so the sentence
// can still mean something else.
func windowsFor(ws []intent.Word, stats map[string]learn.Stat, ctx queryContext) []action.Action {
	var terms []string
	for _, w := range ws {
		if !windowWords[w.Canon] && w.Raw != "" {
			terms = append(terms, strings.ToLower(w.Raw))
		}
	}
	if len(terms) == 0 {
		return nil
	}
	return rank(cache.windowList(), stats, ctx, strings.Join(terms, " "))
}
