package learn

import (
	"strings"

	"github.com/tuklu/nZlauncher/internal/action"
)

// Trail follows what is typed while the launcher is open, to notice the
// wordings that were given up for another one: they meant what was picked in
// the end.
type Trail struct {
	peak string // the longest form of the wording being typed
	left []string
}

// Typed is called with the box's text whenever it changes.
func (t *Trail) Typed(q string) {
	switch {
	case strings.HasPrefix(q, t.peak):
		t.peak = q
	case strings.HasPrefix(t.peak, q) && len(q)*2 > len(t.peak):
		// deleting a little, a slip being fixed
	case shared(t.peak, q)*2 < len(t.peak):
		t.leave()
		t.peak = q
	case !strings.HasPrefix(t.peak, q):
		t.peak = q
	}
}

func shared(a, b string) int {
	n := 0
	for n < len(a) && n < len(b) && a[n] == b[n] {
		n++
	}
	return n
}

func (t *Trail) leave() {
	if strings.Contains(strings.TrimSpace(t.peak), " ") {
		t.left = append(t.left, strings.TrimSpace(t.peak))
	}
}

// Picked records the pick, after the wordings that did not lead to it.
func (t *Trail) Picked(a action.Action, query, focused string) error {
	left := t.left
	*t = Trail{}
	for _, q := range left {
		if q == strings.TrimSpace(query) {
			continue
		}
		if err := record(Event{Query: q, Miss: true}); err != nil {
			return err
		}
	}
	return RecordFor(a, query, focused)
}

// GaveUp is for a launcher closed without a pick: the next one soon after
// may be the same wish in other words.
func (t *Trail) GaveUp() error {
	t.leave()
	left := t.left
	*t = Trail{}
	for _, q := range left {
		if err := record(Event{Query: q, Miss: true}); err != nil {
			return err
		}
	}
	return nil
}
