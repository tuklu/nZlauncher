package intent

import "strings"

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
