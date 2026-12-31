package intent

import (
	"cmp"
	"slices"
	"strings"
)

// Mend puts back the spaces of a sentence: "turnoff wi fi" is "turn off
// wifi". Only a word nobody knows is cut, into two that are known, and only
// words that make a known one are joined.
func (a *Asks) Mend(q string, named func(word string) bool) (string, bool) {
	knows := func(w string) bool { return a.known[w] || vocabulary[w] }
	var out []string
	mended := false
	words := strings.Fields(strings.ToLower(q))
	for i := 0; i < len(words); i++ {
		w := words[i]
		if i+1 < len(words) && knows(w+words[i+1]) && !(knows(w) && knows(words[i+1])) {
			out, mended = append(out, w+words[i+1]), true
			i++
			continue
		}
		if first, second, ok := cut(w, knows); ok && !named(w) {
			out, mended = append(out, first, second), true
			continue
		}
		out = append(out, w)
	}
	return strings.Join(out, " "), mended
}

// Finish is the ways to finish the word being typed, the last one: "turn off
// wi" may become "turn off wifi". None when it is a word already.
func (a *Asks) Finish(q string, named func(word string) bool) []string {
	at := strings.LastIndexByte(q, ' ') + 1
	typing := q[at:]
	if at == 0 || len(typing) < 2 || a.known[typing] || vocabulary[typing] || named(typing) {
		return nil
	}
	var finished []string
	for w := range a.known {
		if strings.HasPrefix(w, typing) {
			finished = append(finished, q[:at]+w)
		}
	}
	slices.SortFunc(finished, func(x, y string) int { return cmp.Or(len(x)-len(y), strings.Compare(x, y)) })
	return finished
}

const (
	respelled   = 2 // more wrong words than this and it is another sentence
	respellings = 4 // tried for each of them
)

// Respell is the sentences q may be with its unknown words spelled as known
// ones, likeliest first. It guesses far more freely than Match does while
// reading, so what it returns is only worth something when it makes sense as
// a whole: "trun of wifi" is "turn off wifi".
func (a *Asks) Respell(q string) []string {
	words := strings.Fields(strings.ToLower(q))
	for i, w := range words {
		words[i] = strings.TrimRight(w, ",?!;:.")
	}
	type guess struct {
		words []string
		cost  float64
	}
	guesses := []guess{{slices.Clone(words), 0}}
	wrong := 0
	for i, w := range words {
		if a.known[w] || a.taught[w] || vocabulary[w] || len(w) < 3 || strings.ContainsFunc(w, func(r rune) bool { return r < 'a' || r > 'z' }) {
			continue
		}
		if wrong++; wrong > respelled {
			return nil
		}
		var next []guess
		for _, g := range guesses {
			for _, c := range a.nearest(w) {
				spelled := slices.Clone(g.words)
				spelled[i] = c.word
				next = append(next, guess{spelled, g.cost + c.cost})
			}
		}
		guesses = next
	}
	slices.SortStableFunc(guesses, func(x, y guess) int { return cmp.Compare(x.cost, y.cost) })
	var out []string
	for _, g := range guesses {
		for i := 1; i < len(g.words); i++ {
			if g.words[i] == "of" && (g.words[i-1] == "turn" || g.words[i-1] == "switch") {
				g.words[i] = "off"
			}
		}
		if s := strings.Join(g.words, " "); s != strings.Join(words, " ") {
			out = append(out, s)
		}
	}
	return out
}

type spelling struct {
	word string
	cost float64
}

func (a *Asks) nearest(typed string) []spelling {
	if right, ok := soundsLike[typed]; ok {
		return []spelling{{right, 0}}
	}
	budget := 1.0
	if len(typed) >= 8 {
		budget = 2
	}
	var near []spelling
	for _, known := range []map[string]bool{a.known, a.taught, vocabulary} {
		for w := range known {
			if len(w) < 3 || slices.ContainsFunc(near, func(s spelling) bool { return s.word == w }) {
				continue
			}
			if d, ok := closenessWith(typed, w, budget, 1); ok {
				near = append(near, spelling{w, d})
			}
		}
	}
	slices.SortFunc(near, func(x, y spelling) int { return cmp.Or(cmp.Compare(x.cost, y.cost), strings.Compare(x.word, y.word)) })
	return near[:min(len(near), respellings)]
}

// soundsLike is spellings too far off to be slips of the finger.
var soundsLike = map[string]string{"nite": "night", "lite": "light", "tonite": "tonight", "thru": "through"}

const shortestCut = 5

func cut(w string, knows func(string) bool) (first, second string, ok bool) {
	if len(w) < shortestCut || knows(w) {
		return "", "", false
	}
	for at := len(w) - 2; at >= 2; at-- {
		if knows(w[:at]) && knows(w[at:]) {
			return w[:at], w[at:], true
		}
	}
	return "", "", false
}
