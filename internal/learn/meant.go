package learn

import (
	"strings"

	"github.com/tuklu/nZlauncher/internal/intent"
)

// Meant is what a sentence led to before: the entry picked, and the query it
// was picked with, which finds it again.
type Meant struct {
	ID, Query string
	Count     int
	// Sure is false for a wording that was only once given up for another
	Sure bool
}

// rewordWindow is how soon after a wording that found nothing a pick counts
// as the same wish, in seconds.
const rewordWindow = 60

// understandID is the entry that has a model reword the sentence. It may
// take its time, and what is picked after it is what was meant.
const (
	understandID     = "understand"
	understandWindow = 300
)

func (e Event) window() int64 {
	if e.ID == understandID {
		return understandWindow
	}
	return rewordWindow
}

// SkipsNeeded is how often the web search has to be picked over a guess
// before the guess goes below it.
const SkipsNeeded = 2

type tally struct {
	count int
	last  int64
	query string
}

type tallies map[string]map[string]*tally // sentence, id

func (t tallies) add(key, id, query string, ts int64) {
	if t[key] == nil {
		t[key] = map[string]*tally{}
	}
	if t[key][id] == nil {
		t[key][id] = &tally{}
	}
	n := t[key][id]
	n.count, n.last, n.query = n.count+1, ts, query
}

// top is the id picked most for a sentence, the latest among equals.
func (t tallies) top(key string) (id string, best *tally) {
	for i, n := range t[key] {
		if best == nil || n.count > best.count || n.count == best.count && n.last > best.last {
			id, best = i, n
		}
	}
	return id, best
}

// sentenceKey is the same for every way of writing the same words.
func sentenceKey(q string) string {
	if !strings.Contains(strings.TrimSpace(q), " ") {
		return "" // one word is a name being typed
	}
	return intent.Key(q)
}

// Meant is what q led to before, in these words or reworded.
func (m *Model) Meant(q string) (Meant, bool) {
	key := sentenceKey(q)
	if key == "" {
		return Meant{}, false
	}
	if id, n := m.picks.top(key); n != nil {
		return Meant{ID: id, Query: n.query, Count: n.count, Sure: true}, true
	}
	if id, n := m.reworded.top(key); n != nil {
		return Meant{ID: id, Query: n.query, Count: n.count, Sure: n.count > 1}, true
	}
	return Meant{}, false
}
