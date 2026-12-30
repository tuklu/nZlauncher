package engine

import (
	"slices"
	"strings"

	"github.com/tuklu/nZlauncher/internal/action"
	"github.com/tuklu/nZlauncher/internal/files"
	"github.com/tuklu/nZlauncher/internal/intent"
	"github.com/tuklu/nZlauncher/internal/learn"
)

// withMeant puts what a sentence led to before in its place: first when that
// is sure, below the first result when it is one rewording. find runs the
// query it was picked with, for a sentence that does not lead there itself.
func withMeant(ranked []action.Action, meant learn.Meant, find func(q string) []action.Action) []action.Action {
	is := func(a action.Action) bool { return a.ID == meant.ID }
	before := ranked
	i := slices.IndexFunc(ranked, is)
	var known action.Action
	if i >= 0 {
		known = ranked[i]
		ranked = slices.Delete(slices.Clone(ranked), i, i+1)
	} else {
		found := find(meant.Query)
		j := slices.IndexFunc(found, is)
		if j < 0 {
			return ranked
		}
		known = found[j]
	}
	if known.Group == "fallback" && meant.Count < learn.SkipsNeeded {
		return before
	}
	at := 0
	for at < len(ranked) && ranked[at].Group == "answer" {
		at++
	}
	if !meant.Sure && at < len(ranked) && ranked[at].Group != "fallback" {
		at++
	}
	return slices.Insert(ranked, at, known)
}

// saferFirst moves a first result that cannot be taken back below the next
// one, unless the sentence says it: "restart the music" is not "restart".
func (s snapshot) saferFirst(q string, ranked []action.Action) []action.Action {
	careful := func(a action.Action) bool { return a.Careful || s.careful[a.ID] }
	if len(ranked) == 0 || !careful(ranked[0]) || s.says(q, ranked[0]) {
		return ranked
	}
	i := slices.IndexFunc(ranked, func(a action.Action) bool { return !careful(a) })
	if i < 0 {
		return ranked
	}
	safe := ranked[i]
	return slices.Insert(slices.Delete(slices.Clone(ranked), i, i+1), 0, safe)
}

// says is whether the sentence names a: in one of its phrases, or with no
// word that is about something else.
func (s snapshot) says(q string, a action.Action) bool {
	if a.Group == "kill" {
		process := strings.ToLower(strings.TrimPrefix(a.ID, "kill:"))
		return slices.ContainsFunc(strings.Fields(q), func(w string) bool { return len(w) > 2 && strings.Contains(process, w) })
	}
	for _, m := range s.asks.Match(q, files.Named) {
		if m.ID == a.ID && m.Score >= askExact {
			return true
		}
	}
	named := intent.Subject(a.Group + " " + a.Name + " " + strings.Join(a.Keywords, " "))
	typing := q[strings.LastIndexByte(q, ' ')+1:]
	if slices.ContainsFunc(named, func(n string) bool { return strings.HasPrefix(n, typing) }) {
		q = strings.TrimSuffix(q, typing)
	}
	return !slices.ContainsFunc(intent.Subject(q), func(w string) bool { return !slices.Contains(named, w) })
}
