package intent

import (
	"cmp"
	"math"
	"slices"
	"strings"
	"time"
)

// Ask is one thing that can be asked for and the ways people say it. A
// phrase may hold a slot: "{rest}" takes the words left over, "{minutes}" a
// duration.
type Ask struct {
	ID  string
	Say []string
}

// Asked is an ask that a sentence matched.
type Asked struct {
	ID      string
	Score   float64 // 1 is every word that matters, and none besides
	Rest    string
	Minutes int
	Value   bool // the sentence has a number or time the ask does not take
}

const (
	restSlot    = "{rest}"
	minutesSlot = "{minutes}"
	// restScore is what a phrase with leftover words is worth: they are the
	// argument, not a miss, but a phrase that says it all is better
	restScore = 0.75
	// guessedScore is what a match needs when only corrected words carry it
	guessedScore = 0.75
)

type phrase struct {
	id            string
	words         []string
	weight        float64
	rest, minutes bool
}

// Asks matches sentences against every phrase by the words they share, rare
// words counting more.
type Asks struct {
	phrases []phrase
	weights map[string]float64
	unknown float64
	spell   *Vocab
	known   map[string]bool
	taught  map[string]bool // see Teach
}

func NewAsks(asks []Ask) *Asks {
	a := &Asks{weights: map[string]float64{}, known: map[string]bool{}, taught: map[string]bool{}}
	users := map[string]map[string]bool{}
	for _, ask := range asks {
		for _, say := range ask.Say {
			p := phrase{id: ask.ID, rest: strings.Contains(say, restSlot), minutes: strings.Contains(say, minutesSlot)}
			say = strings.NewReplacer(restSlot, " ", minutesSlot, " ").Replace(say)
			for _, t := range askTokens(say) {
				a.known[t] = true
			}
			for _, w := range askWords(askTokens(say)) {
				if !slices.Contains(p.words, w) {
					p.words = append(p.words, w)
				}
				if users[w] == nil {
					users[w] = map[string]bool{}
				}
				users[w][ask.ID] = true
			}
			if len(p.words) > 0 {
				a.phrases = append(a.phrases, p)
			}
		}
	}
	a.unknown = weightOf(len(asks), 1)
	for w, ids := range users {
		a.weights[w] = weightOf(len(asks), len(ids))
		if weakAskWords[w] {
			a.weights[w] /= 2
		}
	}
	for i := range a.phrases {
		for _, w := range a.phrases[i].words {
			a.phrases[i].weight += a.weights[w]
		}
	}
	for w := range askFiller {
		a.known[w] = true
	}
	for w := range sameWord {
		a.known[w] = true
	}
	a.spell = NewStrictVocab(a.known)
	return a
}

// Teach has Respell know the words of phrases that are not matched here.
func (a *Asks) Teach(say string) {
	for _, w := range askTokens(say) {
		a.taught[w] = true
	}
}

func weightOf(asks, users int) float64 {
	return math.Log(1 + float64(asks)/float64(users))
}

// Match is every ask q comes near, best first, one entry per ask. named
// tells which words are names here, like a file's: those are spelled as
// meant.
func (a *Asks) Match(q string, named func(word string) bool) []Asked {
	tokens := askTokens(q)
	minutes, tokens := takeMinutes(tokens)
	typed := slices.Clone(tokens)
	guessed := map[string]bool{} // words that are only a corrected spelling
	for i, t := range tokens {
		if !a.known[t] {
			if fixed, ok := a.spell.Correct(t); ok && !named(t) {
				tokens[i] = fixed
				for _, w := range askWords([]string{fixed}) {
					guessed[w] = true
				}
			}
		}
	}
	// "night" is a time, unless a phrase is about it
	isValue := func(t string) bool { return isValue(t) && !a.known[t] }
	value := slices.ContainsFunc(tokens, isValue)
	words := askWords(slices.DeleteFunc(slices.Clone(tokens), isValue))
	total := 0.0
	for i, w := range words {
		if !slices.Contains(words[:i], w) {
			total += a.weight(w)
		}
	}

	best := map[string]Asked{}
	for _, p := range a.phrases {
		if p.minutes != (minutes > 0) {
			continue
		}
		// "don't shut down" is not a way to ask for shutting down
		if slices.Contains(words, "not") && !slices.Contains(p.words, "not") {
			continue
		}
		shared, subject, certain := 0.0, false, false
		for _, w := range p.words {
			if slices.Contains(words, w) {
				shared += a.weights[w]
				subject = subject || !weakAskWords[w]
				certain = certain || !weakAskWords[w] && !guessed[w]
			}
		}
		if !p.rest && !subject && shared < max(total, p.weight) {
			continue
		}
		got := Asked{ID: p.id, Value: value, Minutes: minutes, Score: 2 * shared / (total + p.weight)}
		// "albert" may be "alert" misspelt, but not on its own word
		if !certain && len(guessed) > 0 && got.Score < guessedScore {
			continue
		}
		if p.rest {
			if shared < p.weight {
				continue
			}
			var rest []string
			for i, t := range tokens {
				if w := askWords([]string{t}); len(w) > 0 && !slices.Contains(p.words, w[0]) {
					rest = append(rest, typed[i])
				}
			}
			if len(rest) == 0 {
				continue
			}
			got.Rest, got.Score = strings.Join(rest, " "), restScore
		}
		if got.Score > best[p.id].Score {
			best[p.id] = got
		}
	}
	out := make([]Asked, 0, len(best))
	for _, p := range a.phrases {
		if m, ok := best[p.id]; ok {
			out = append(out, m)
			delete(best, p.id)
		}
	}
	// of two that fit as well the one read first wins, the user's own
	slices.SortStableFunc(out, func(x, y Asked) int { return cmp.Compare(y.Score, x.Score) })
	return out
}

func (a *Asks) weight(w string) float64 {
	if n, ok := a.weights[w]; ok {
		return n
	}
	return a.unknown
}

// takeMinutes reads a duration out of the sentence: "in 10 minutes".
func takeMinutes(tokens []string) (int, []string) {
	if !slices.ContainsFunc(tokens, func(t string) bool { return strings.ContainsAny(t, "0123456789") || t == "hour" || t == "minute" }) {
		return 0, tokens
	}
	ws := Words(strings.Join(tokens, " "))
	for i := range ws {
		if d, n := Duration(ws, i); n > 0 && d >= time.Minute {
			left := append(slices.Clone(ws[:i]), ws[i+n:]...)
			return int(d / time.Minute), strings.Fields(strings.ToLower(RawJoin(left)))
		}
	}
	return 0, tokens
}

// Subject is the words of q that say what it is about, each in its root form.
func Subject(q string) []string {
	return askWords(askTokens(q))
}

// Key is the same for sentences with the same words that matter, whatever is
// around them.
func Key(q string) string {
	return strings.Join(Subject(q), " ")
}

func askTokens(q string) []string {
	var out []string
	for _, t := range strings.FieldsFunc(phraseToken(q), func(r rune) bool { return r == ' ' || r == '/' || r == '\t' }) {
		if t = strings.TrimSuffix(strings.Trim(t, `,.?!;:"()`), "'s"); t != "" {
			out = append(out, t)
		}
	}
	return out
}

func askWords(tokens []string) []string {
	var out []string
	for _, t := range tokens {
		if askFiller[t] {
			continue
		}
		if same, ok := sameWord[t]; ok {
			t = same
		}
		out = append(out, askStem(t))
	}
	return out
}

// askStem keeps "speaker" and "speaking" apart, which stem does not.
func askStem(w string) string {
	for _, suffix := range []string{"ing", "ed", "es", "s"} {
		if s, ok := strings.CutSuffix(w, suffix); ok && len(s) > 2 {
			return strings.TrimSuffix(s, "e")
		}
	}
	return strings.TrimSuffix(w, "e")
}

// isValue is a number or a time in a sentence: how much or when, not what.
func isValue(t string) bool {
	return t[0] >= '0' && t[0] <= '9' || valueWords[t]
}

var valueWords = wordSet(
	"one two three four five six seven eight nine ten eleven twelve fifteen twenty thirty forty fifty sixty seventy eighty ninety hundred",
	"percent % pm o'clock half quarter morning evening night tonight tomorrow",
	"monday tuesday wednesday thursday friday saturday sunday weekday weekend")

func wordSet(lists ...string) map[string]bool {
	set := map[string]bool{}
	for _, l := range lists {
		for _, w := range strings.Fields(l) {
			set[w] = true
		}
	}
	return set
}

// askFiller frames a request without saying what it is for.
var askFiller = wordSet(
	"a an the this that these those my your our me i you we it its some any",
	"is are am was be been do does did have has had can could would should will shall may might must",
	"how what which who when where why there here",
	"to of for in at from with by as and or so if then into through",
	"please pls plz kindly hey hi ok okay just really now again want wanna need like let let's lets help",
	"while bit little i'm i'd i'll i've it's what's that's there's",
	"show tell give see view list get way possible command terminal line using use via",
	// slips too short to correct by spelling
	"teh waht wat hwo hte cna u ur",
)

// weakAskWords are in too many sentences to say what one is about: a phrase
// has to share another word, or every word. In root form.
var weakAskWords = func() map[string]bool {
	set := map[string]bool{}
	for w := range wordSet(
		"on off up down in out not back again next last previous new now today day time long left much many more",
		"change make turn start stop cancel delete open close install check find search add copy move keep put pick save go take test use change",
		"too all everything anything something normal current whole entire full big small bigger smaller best good fast slow wrong",
		"version status type level list information info code working work available earlier once first",
		"cannot computer app size name number number file order wait hurt eyes hear leaving people about eat play start charge charging") {
		set[askStem(w)] = true
	}
	return set
}()

// sameWord folds words that mean the same thing when asking a computer.
var sameWord = map[string]string{
	"pc": "computer", "laptop": "computer", "machine": "computer", "system": "computer", "notebook": "computer",
	"display": "screen", "monitor": "screen",
	"picture": "image", "photo": "image", "pic": "image",
	"program": "app", "application": "app", "software": "app", "programs": "app", "applications": "app",
	"modify": "change", "adjust": "change", "set": "change", "switch": "change", "configure": "change",
	"begin": "start", "launch": "open", "run": "open", "opens": "open", "starts": "start",
	"larger": "bigger", "enlarge": "bigger", "increase": "bigger", "large": "big",
	"decrease": "smaller", "reduce": "smaller", "shrink": "smaller", "tiny": "small",
	"folder": "directory", "keybinding": "shortcut", "keybindings": "shortcut", "keybind": "shortcut",
	"keybinds": "shortcut", "hotkey": "shortcut", "hotkeys": "shortcut", "keys": "shortcut", "key": "shortcut",
	"binding": "shortcut", "bindings": "shortcut", "binds": "shortcut",
	"enable": "on", "disable": "off", "deactivate": "off", "activate": "on",
	"remove": "delete", "erase": "delete", "clear": "delete", "wipe": "delete",
	"audio": "sound", "music": "song", "pointer": "cursor", "mouse": "cursor",
	"online": "internet", "font": "text", "wi-fi": "wifi", "wireless": "wifi", "wlan": "wifi",
	"reboot": "restart", "background": "wallpaper", "drive": "disk", "storage": "disk", "ram": "memory",
	"photos": "image", "pictures": "image", "images": "image", "upgrade": "update", "upgrades": "update",
	"theme": "mode", "colour": "color", "snap": "screenshot", "typeface": "text",
	"don't": "not", "dont": "not", "never": "not", "no": "not", "without": "not", "can't": "cannot", "cant": "cannot",
}

// Mentions is how much of what q asks about text speaks of, 0 to 1. A word
// still being typed counts.
func Mentions(text, q string) float64 {
	low, words := strings.ToLower(text), Subject(text)
	asked, found := 0, 0
	for _, t := range strings.Fields(strings.ToLower(q)) {
		// a single character is a key, not the start of a word
		if len(t) == 1 {
			asked++
			if slices.Contains(strings.Fields(low), t) {
				found++
			}
			continue
		}
		w := askWords(askTokens(t))
		if len(w) == 0 {
			continue
		}
		asked++
		if strings.Contains(low, t) || slices.Contains(words, w[0]) {
			found++
		}
	}
	if asked == 0 {
		return 1
	}
	return float64(found) / float64(asked)
}
