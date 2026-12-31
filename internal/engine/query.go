// Package engine ranks every action source against a query.
package engine

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode"

	"github.com/tuklu/nZlauncher/internal/action"
	"github.com/tuklu/nZlauncher/internal/answer"
	"github.com/tuklu/nZlauncher/internal/cage"
	"github.com/tuklu/nZlauncher/internal/config"
	"github.com/tuklu/nZlauncher/internal/files"
	"github.com/tuklu/nZlauncher/internal/intent"
	"github.com/tuklu/nZlauncher/internal/learn"
	"github.com/tuklu/nZlauncher/internal/providers"
	"github.com/tuklu/nZlauncher/internal/shell"
)

const topCount = 8

var groupNames = map[string]bool{
	"power": true, "toggle": true, "capture": true, "info": true, "app": true,
}

// Query is the engine: every frontend consumes this one function. The window
// the user came from is read from NZ_FOCUSED, set by the bar for its face.
func Query(raw string) ([]action.Action, error) {
	return QueryFor(raw, os.Getenv("NZ_FOCUSED"))
}

const longest = 4096 // bytes of a query that are read, matching slows with its length

// QueryFor is Query with the focused window given explicitly, for a daemon
// that answers many clients.
func QueryFor(raw, focusedClass string) ([]action.Action, error) {
	raw = strings.ToValidUTF8(raw[:min(len(raw), longest)], "")
	start := time.Now()
	snap, err := cache.snapshot(start)
	if err != nil {
		return nil, err
	}
	q := strings.ToLower(strings.TrimSpace(raw))
	ctx := snap.context(focusedClass, start)
	ranked := snap.found(ctx, raw)
	if mended, ok := snap.mended(raw, ranked); ok {
		found := withoutFallback(snap.found(ctx, mended))
		if !strings.HasPrefix(mended, q) {
			q = mended // a finished word is still only a guess
		}
		ranked = append(found, without(ranked, found)...)
	}
	if strings.Contains(q, " ") {
		meant, known := snap.model.Meant(q)
		if known {
			ranked = withMeant(ranked, meant, func(q string) []action.Action { return snap.found(ctx, q) })
		}
		if !known || !meant.Sure {
			ranked = snap.saferFirst(q, ranked)
		}
	}
	return clean(told(slices.DeleteFunc(ranked, func(a action.Action) bool { return !snap.ownRefill(a) }))), nil
}

// clean takes control characters out of what is shown: a file, a window or a
// network can have a name that a terminal would act on.
func clean(acts []action.Action) []action.Action {
	visible := func(s string) string {
		return strings.Map(func(r rune) rune {
			if unicode.IsControl(r) {
				return ' '
			}
			return r
		}, s)
	}
	for i := range acts {
		a := &acts[i]
		a.Name, a.Hint, a.Icon, a.From, a.To = visible(a.Name), visible(a.Hint), visible(a.Icon), visible(a.From), visible(a.To)
		if len(a.Actions) > 0 {
			*a = a.WithExtras(func(e action.Extra) action.Extra { return action.Extra{Name: visible(e.Name), Cmd: e.Cmd} })
		}
	}
	return acts
}

// found is what a query leads to, a sentence for more than one thing or for
// later included.
func (s snapshot) found(ctx queryContext, raw string) []action.Action {
	s.raw = raw
	s.actions = slices.Clone(s.actions) // ranking sorts them in place
	ranked := s.route(raw, ctx.focused, ctx.now)
	if a, ok := s.composed(ctx, strings.ToLower(strings.TrimSpace(raw))); ok {
		ranked = append([]action.Action{a}, without(ranked, []action.Action{a})...)
	}
	return ranked
}

// mended is the query with its spaces put back or its last word finished,
// when that finds something and the query as typed has nothing of that name.
func (s snapshot) mended(raw string, ranked []action.Action) (string, bool) {
	q := strings.ToLower(strings.TrimSpace(raw))
	terms := strings.Fields(q)
	if len(ranked) == 0 || ranked[0].Group == "answer" || matchScore(ranked[0], terms) >= scoreWordPrefix*len(terms) && ranked[0].Group != "fallback" {
		return "", false
	}
	if mended, ok := s.asks.Mend(q, files.Named); ok {
		_, _, lists := s.typed(mended, func(a action.Action) bool { return a.Dir == "" })
		if lists || s.understands(mended) >= askSure {
			return mended, true
		}
	}
	// a reminder's text is the user's own words
	if _, slot, _, _ := s.fillSlot(q, intent.Content(intent.Words(q))); slot == sentenceSlot {
		return "", false
	}
	least := askSure
	if ranked[0].Group != "fallback" {
		least = askExact // there is something else to show
	}
	if ranked[0].Group == "fallback" {
		for _, spelled := range s.asks.Respell(q) {
			if spelled, ok := s.keepText(raw, spelled); ok {
				return spelled, true
			}
			if joined, ok := s.asks.Mend(spelled, files.Named); ok && s.understands(joined) >= askExact {
				return joined, true
			}
			if s.understands(spelled) >= askExact {
				return spelled, true
			}
		}
	}
	best, most := "", 0.0
	for _, finished := range s.asks.Finish(q, files.Named) {
		if score := s.understands(finished); score > most {
			best, most = finished, score
		}
	}
	return best, most >= least
}

// keepText is a respelled sentence for a {sentence} phrase, ok when it is one:
// only the words of the phrase are respelled, the rest is the user's own text.
func (s snapshot) keepText(raw, spelled string) (string, bool) {
	id, slot, _, _ := s.fillSlot(spelled, nil)
	if slot != sentenceSlot {
		return "", false
	}
	words := strings.Fields(raw)
	for i, w := range strings.Fields(spelled) {
		if slices.ContainsFunc(s.phrases, func(p slotPhrase) bool { return p.id == id && p.slot == slot && slices.Contains(p.words, w) }) {
			words[i] = w
		}
	}
	return strings.Join(words, " "), true
}

// understands is how well a sentence fits something here, 1 is in so many
// words.
func (s snapshot) understands(q string) float64 {
	if _, _, _, fills := s.fillSlot(q, intent.Content(intent.Words(q))); fills {
		return 1
	}
	for _, m := range s.own(s.asks.Match(q, files.Named)) {
		if len(s.actionsFor(m)) > 0 {
			return m.Score
		}
	}
	return 0
}

func withoutFallback(acts []action.Action) []action.Action {
	return slices.DeleteFunc(slices.Clone(acts), func(a action.Action) bool { return a.Group == "fallback" })
}

const tellsWithin = time.Second

// told has the first entry answer in place when it can.
func told(ranked []action.Action) []action.Action {
	if len(ranked) == 0 || ranked[0].Tells == "" {
		return ranked
	}
	a := &ranked[0]
	command := a.Tells
	if a.Dir != "" {
		command = cage.Wrap(command, a.Dir, a.Allow)
	}
	ctx, cancel := context.WithTimeout(context.Background(), tellsWithin)
	defer cancel()
	cmd := exec.CommandContext(ctx, "sh", "-c", command)
	cmd.Dir = a.Home
	cmd.WaitDelay = tellsWithin
	out, err := cmd.Output()
	if line, _, _ := strings.Cut(strings.TrimSpace(string(out)), "\n"); err == nil && line != "" {
		if a.Dir == "" { // an added block's keeps saying whose it is
			a.Hint = a.Name
		}
		a.Name = line
	}
	return ranked
}

// route finds and ranks what a query leads to, before what was learned from
// whole sentences.
func (snap snapshot) route(raw, focusedClass string, start time.Time) []action.Action {
	actions, stats := snap.actions, snap.stats
	ctx := snap.context(focusedClass, start)
	now := ctx.now.Unix()
	q := strings.ToLower(strings.TrimSpace(raw))

	// before sentences: "keys" also reads as .key files, "keys mute" as mute
	var binds []action.Action
	if keys, rest, ok := snap.typed(q, fromList("@keys")); ok {
		binds = snap.rows(keys, rest)
	}

	var ranked []action.Action
	switch {
	case q == "":
		ranked = topItems(append(actions, cache.windowList()...), stats, ctx)
	case q == "apps":
		ranked = byGroup(actions, "app", stats, now)
	case groupNames[q]:
		ranked = byGroup(actions, q, stats, now)
	case len(binds) > 0:
		ranked = append(binds, snap.fallback(raw)...)
	default:
		ranked = answers(raw, start)
		// one word is a name being typed, not a sentence
		var asked []intent.Asked
		if strings.Contains(q, " ") {
			asked = snap.asks.Match(q, files.Named)
		}
		sure := func(least float64) []action.Action {
			acts := snap.answerAsk(asked, least)
			if len(acts) == 0 {
				return nil
			}
			pool := append(actions, cache.windowList()...)
			acts = append(acts, without(rank(pool, stats, ctx, q), acts)...)
			acts = append(snap.learned(q, acts), withoutRun(snap.fallback(raw))...)
			return acts
		}
		// with a value the grammar goes first, it can use it: "set timer for 10"
		var exact []action.Action
		filled, _, _, _ := snap.fillSlot(q, intent.Content(intent.Words(q)))
		if own := snap.own(asked); len(own) > 0 && !own[0].Value && own[0].Score >= askExact && own[0].ID != filled {
			exact = sure(askExact)
		}
		// "f pdfs" goes to the file list, which reads the rest itself; with the
		// whole query here the "f" would become a name term
		_, _, filePrefixed := snap.typed(q, fromList("@files"))
		if len(exact) > 0 {
			ranked = append(ranked, exact...)
		} else if fq := intent.Files(strings.TrimSpace(raw), start); fq.Sure && providers.On("files") && !filePrefixed {
			// an app called like the query still comes first: "docs" may be one
			pool := append(actions, cache.windowList()...)
			ranked = append(ranked, namePrefixed(rank(pool, stats, ctx, q), q)...)
			found := providers.FilterFiles(fq.Filter)
			if len(found) == 0 {
				found = []action.Action{providers.NoFiles(fq.Filter)}
			}
			ranked = append(ranked, found...)
			ranked = append(ranked, snap.fallback(raw)...)
		} else if own := snap.own(asked); len(own) > 0 && own[0].Rest != "" && own[0].Score >= askSure && len(snap.actionsFor(own[0])) > 0 {
			// "stop the container web" is a block's, not something to kill
			ranked = append(ranked, sure(askSure)...)
		} else if nl := snap.nlIntent(ctx, q); len(nl) > 0 {
			// a sentence that was understood is not a shell command too
			ranked = append(append(ranked, nl...), withoutRun(snap.fallback(raw))...)
		} else if acts := sure(askSure); len(acts) > 0 {
			ranked = append(ranked, acts...)
		} else if id, slot, value, ok := snap.fillAdded(q, intent.Content(intent.Words(q))); ok {
			pool := append(actions, cache.windowList()...)
			ranked = append(ranked, namePrefixed(rank(pool, stats, ctx, q), q)...)
			ranked = append(append(ranked, snap.withValue(id, slot, value)...), withoutRun(snap.fallback(raw))...)
		} else if provided, ok := snap.byPrefix(strings.TrimSpace(raw)); ok {
			ranked = append(append(ranked, provided...), snap.fallback(raw)...)
		} else if listed := snap.addedByPrefix(strings.TrimSpace(raw)); len(listed) > 0 {
			pool := append(actions, cache.windowList()...)
			ranked = append(ranked, namePrefixed(rank(pool, stats, ctx, q), q)...)
			ranked = append(append(ranked, listed...), snap.fallback(raw)...)
		} else {
			pool := append(actions, cache.windowList()...)
			matched := withFiles(openOnce(rank(pool, stats, ctx, q)), q)
			// nothing matched: what it came closest to, before the web search
			if len(matched) == 0 {
				matched = snap.learned(q, snap.answerAsk(asked, askMaybe))
			}
			if len(matched) == 0 {
				matched = snap.suggestions(q)
			}
			// a slip in a file name; only a name looks like "wifi_confg"
			named := slices.ContainsFunc(matched, func(a action.Action) bool { return a.Group == "file" })
			if len(matched) == 0 || !named && strings.ContainsAny(q, "._-") {
				matched = append(misspeltFiles(q), matched...)
			}
			ranked = append(append(ranked, matched...), snap.fallback(raw)...)
		}
	}

	return ranked
}

func frecencySorted(actions []action.Action, stats map[string]learn.Stat, now int64) []action.Action {
	sort.SliceStable(actions, func(i, j int) bool {
		si, sj := learn.Score(stats[actions[i].ID], now), learn.Score(stats[actions[j].ID], now)
		if si != sj {
			return si > sj
		}
		return actions[i].Name < actions[j].Name
	})
	return actions
}

type queryContext struct {
	settings config.Settings
	model    *learn.Model
	now      time.Time
	ssid     string
	focused  string
}

func (c queryContext) bonus(id string) float64 {
	return c.model.Bonus(id, c.now, c.ssid, c.focused)
}

// First view: only what the user actually uses, reordered by current context
// (hour of day, what was just launched, network, focused app); pad out with
// defaults on a fresh install so the bar never opens empty.
func topItems(actions []action.Action, stats map[string]learn.Stat, ctx queryContext) []action.Action {
	now := ctx.now.Unix()
	sort.SliceStable(actions, func(i, j int) bool {
		si := learn.Score(stats[actions[i].ID], now) + ctx.bonus(actions[i].ID)
		sj := learn.Score(stats[actions[j].ID], now) + ctx.bonus(actions[j].ID)
		if si != sj {
			return si > sj
		}
		return actions[i].Name < actions[j].Name
	})

	top := make([]action.Action, 0, topCount)
	for _, a := range actions {
		if stats[a.ID].Hits > 0 {
			top = append(top, a)
			if len(top) == topCount {
				return top
			}
		}
	}
	for _, a := range actions {
		if stats[a.ID].Hits == 0 {
			top = append(top, a)
			if len(top) == topCount {
				break
			}
		}
	}
	return top
}

func byGroup(actions []action.Action, group string, stats map[string]learn.Stat, now int64) []action.Action {
	filtered := []action.Action{}
	for _, a := range actions {
		if a.Group == group {
			filtered = append(filtered, a)
		}
	}
	return frecencySorted(filtered, stats, now)
}

func rank(actions []action.Action, stats map[string]learn.Stat, ctx queryContext, q string) []action.Action {
	now := ctx.now.Unix()
	tokens := strings.Fields(q)
	type scored struct {
		action action.Action
		total  int
	}

	aliases := ctx.model.AliasBonuses(q)
	var hits []scored
	for _, a := range actions {
		m := matchScore(a, tokens)
		alias := int(aliases[a.ID])
		// a learned alias can surface an item the matcher rejects ("brw" → Chromium)
		if m == 0 && alias == 0 {
			continue
		}
		boost := int(learn.Score(stats[a.ID], now))
		if boost > frecencyCap {
			boost = frecencyCap
		}
		ctxBonus := int(ctx.bonus(a.ID))
		if ctxBonus > contextCap {
			ctxBonus = contextCap
		}
		hits = append(hits, scored{a, m + alias + boost + ctxBonus})
	}

	sort.SliceStable(hits, func(i, j int) bool {
		if hits[i].total != hits[j].total {
			return hits[i].total > hits[j].total
		}
		return hits[i].action.Name < hits[j].action.Name
	})

	ranked := make([]action.Action, len(hits))
	for i, h := range hits {
		ranked[i] = h.action
	}
	return ranked
}

// answers are computed results for the top of the list: conversions, the
// time somewhere, date math. Enter copies the value.
func answers(raw string, now time.Time) []action.Action {
	icons := map[string]string{"units": "󰟢", "currency": "󰄉", "time": "󰥔", "dates": "󰃭"}
	var acts []action.Action
	for _, a := range answer.For(raw, now, providers.On) {
		act := action.Action{
			ID: "answer:" + a.Kind, Group: "answer", Icon: icons[a.Kind],
			Name: "= " + a.Name, Hint: a.Hint,
			Cmd: "wl-copy -n " + shell.Quote(a.Value),
		}
		if a.From != "" {
			act.From, act.To = a.From, a.Name
		}
		acts = append(acts, act)
	}
	return acts
}

// Files in a plain search: a strong file match (a name or a word in it
// starting with what was typed, or a file the user opens) joins the
// results without a prefix. Strong app and command matches keep the first
// places, at most two of them, so a file shows first when nothing else
// fits and second or third when something does.
const (
	filesInSearch   = 2
	filesAfterApps  = 2
	filesMinLetters = 3
	filesInName     = 3 // words
)

func withFiles(ranked []action.Action, q string) []action.Action {
	if !providers.On("files") || !files.Ready() {
		return ranked
	}
	// every word needs three letters for the index's trigram lists: a
	// shorter one would mean reading every name, a cost plain typing is not
	// worth (the file prefix still does it)
	tokens := strings.Fields(q)
	for _, t := range tokens {
		if len(t) < filesMinLetters {
			return ranked
		}
	}
	hits, _ := files.Search(files.Filter{Terms: tokens, Limit: 6})
	var strong []files.Hit
	for _, h := range hits {
		if h.Strong && !h.Buried && len(strong) < filesInSearch {
			strong = append(strong, h)
		}
	}
	if len(strong) == 0 {
		return ranked
	}
	at := 0
	for at < len(ranked) && at < filesAfterApps && matchScore(ranked[at], tokens) >= scoreWordPrefix*len(tokens) {
		at++
	}
	return slices.Concat(ranked[:at], providers.FileActions(strong), ranked[at:])
}

// misspeltFiles reads every name, so a sentence, which is no file name, does
// not get to.
func misspeltFiles(q string) []action.Action {
	terms := strings.Fields(q)
	if !providers.On("files") || len(terms) > filesInName {
		return nil
	}
	hits, _ := files.Search(files.Filter{Terms: terms, Limit: 6, Typos: true})
	ext := ""
	if _, site := urlAction(q); site {
		ext = filepath.Ext(q) // "example.work" is not example-workshop.txt
	}
	hits = slices.DeleteFunc(hits, func(h files.Hit) bool {
		return !h.Strong || h.Buried || !strings.HasSuffix(strings.ToLower(h.Path), ext)
	})
	return providers.FileActions(hits[:min(len(hits), filesInSearch)])
}

func withoutRun(fb []action.Action) []action.Action {
	var out []action.Action
	for _, a := range fb {
		if a.ID != "fallback:run" {
			out = append(out, a)
		}
	}
	return out
}

// openOnce puts an app's open window right above the app: picking the app
// you already have open switches to it, and opening another is the next
// row down. Windows and apps meet on the window class.
func openOnce(ranked []action.Action) []action.Action {
	out := make([]action.Action, 0, len(ranked))
	moved := map[int]bool{}
	for i, a := range ranked {
		if moved[i] {
			continue
		}
		if a.Group == "app" && a.Class != "" {
			for j := i + 1; j < len(ranked); j++ {
				if w := ranked[j]; w.Group == "window" && !moved[j] && strings.EqualFold(w.Class, a.Class) {
					out = append(out, w)
					moved[j] = true
				}
			}
		}
		out = append(out, a)
	}
	return out
}

// namePrefixed keeps the ranked actions whose name starts with q.
func namePrefixed(ranked []action.Action, q string) []action.Action {
	var res []action.Action
	for _, a := range ranked {
		if strings.HasPrefix(strings.ToLower(a.Name), q) {
			res = append(res, a)
		}
	}
	return res
}

// Warm loads every cached source now, so a daemon's first answer is as fast
// as the rest.
func Warm() {
	cache.snapshot(time.Now())
	cache.windowList()
}
