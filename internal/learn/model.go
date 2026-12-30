package learn

import (
	"strings"
	"time"
)

// Learned context model, rebuilt from the event log on every query.
// All bonuses are gated by minimum sample counts so sparse data stays silent.
type Model struct {
	total     map[string]int
	hours     map[string]*[24]int
	successor map[string]map[string]int
	ssid      map[string]map[string]int
	focus     map[string]map[string]int
	aliases   map[string]map[string]int // typed query → picked id → count
	picks     tallies                   // sentence → what was picked for it
	reworded  tallies                   // sentence given up → what was picked instead
	last      *Event
	undoable  *Event
	repeat    *Event
}

const successorWindow = 900 // seconds: launches this close count as a sequence

func BuildModel(events []Event) *Model {
	m := &Model{
		total:     map[string]int{},
		hours:     map[string]*[24]int{},
		successor: map[string]map[string]int{},
		ssid:      map[string]map[string]int{},
		focus:     map[string]map[string]int{},
		aliases:   map[string]map[string]int{},
		picks:     tallies{},
		reworded:  tallies{},
	}

	var prev *Event
	var missed []Event
	for i := range events {
		e := &events[i]
		if e.Miss || e.ID == understandID {
			missed = append(missed, *e)
			continue
		}
		for _, miss := range missed {
			if key := sentenceKey(miss.Query); key != "" && e.TS-miss.TS <= miss.window() && !strings.HasPrefix(e.ID, "fallback:") {
				m.reworded.add(key, e.ID, e.Query, e.TS)
				if miss.ID == understandID {
					m.reworded.add(key, e.ID, e.Query, e.TS) // confirmed by picking it
				}
			}
		}
		missed = nil
		if key := sentenceKey(e.Query); key != "" {
			m.picks.add(key, e.ID, e.Query, e.TS)
		}
		m.total[e.ID]++

		h := time.Unix(e.TS, 0).Hour()
		if m.hours[e.ID] == nil {
			m.hours[e.ID] = &[24]int{}
		}
		m.hours[e.ID][h]++

		if prev != nil && prev.ID != e.ID && e.TS-prev.TS < successorWindow {
			if m.successor[prev.ID] == nil {
				m.successor[prev.ID] = map[string]int{}
			}
			m.successor[prev.ID][e.ID]++
		}

		if e.SSID != "" {
			if m.ssid[e.ID] == nil {
				m.ssid[e.ID] = map[string]int{}
			}
			m.ssid[e.ID][e.SSID]++
		}
		if e.Focused != "" {
			if m.focus[e.ID] == nil {
				m.focus[e.ID] = map[string]int{}
			}
			m.focus[e.ID][e.Focused]++
		}
		if q := strings.ToLower(strings.TrimSpace(e.Query)); q != "" {
			if m.aliases[q] == nil {
				m.aliases[q] = map[string]int{}
			}
			m.aliases[q][e.ID]++
		}
		if e.Undo != "" {
			m.undoable = e
		}
		if e.Query != "" && e.ID != "undo" && e.ID != "again" && !strings.HasPrefix(e.ID, "fallback:") {
			m.repeat = e
		}
		prev = e
	}

	m.last = prev
	return m
}

func (m *Model) Bonus(id string, now time.Time, curSSID, curFocus string) float64 {
	b := 0.0
	total := m.total[id]

	// Hour affinity: how concentrated this item's launches are around now,
	// compared to a uniform spread (5 of 24 hours in the +/-2h window).
	if total >= 5 && m.hours[id] != nil {
		h := now.Hour()
		near := 0
		for d := -2; d <= 2; d++ {
			near += m.hours[id][(h+d+24)%24]
		}
		frac := float64(near) / float64(total)
		const uniform = 5.0 / 24.0
		if frac > uniform {
			b += 20 * (frac - uniform) / (1 - uniform)
		}
	}

	// Markov successor: you usually launch this right after the previous pick.
	if m.last != nil && m.last.ID != id && now.Unix()-m.last.TS < successorWindow {
		if succ := m.successor[m.last.ID]; succ != nil && succ[id] >= 2 {
			succTotal := 0
			for _, c := range succ {
				succTotal += c
			}
			b += 30 * float64(succ[id]) / float64(succTotal)
		}
	}

	// Environment affinity: same network, same focused app as past launches.
	if total >= 3 {
		if curSSID != "" && m.ssid[id] != nil {
			b += 10 * float64(m.ssid[id][curSSID]) / float64(total)
		}
		if curFocus != "" && m.focus[id] != nil {
			b += 15 * float64(m.focus[id][curFocus]) / float64(total)
		}
	}

	return b
}

// Learned aliases: this exact query (or one it prefixes) led to these picks
// before. A sentence is learned at once, a single word needs two picks: it is
// often just the start of a name. Exact matches can outrank anything.
func (m *Model) AliasBonuses(q string) map[string]float64 {
	bonuses := map[string]float64{}
	if q == "" {
		return bonuses
	}

	apply := func(stored string, picks map[string]int, scale float64) {
		needed := 2
		if strings.Contains(stored, " ") {
			needed = 1
		}
		total := 0
		for _, c := range picks {
			total += c
		}
		for id, c := range picks {
			if c < needed {
				continue
			}
			if v := scale * float64(c) / float64(total); v > bonuses[id] {
				bonuses[id] = v
			}
		}
	}

	if picks := m.aliases[q]; picks != nil {
		apply(q, picks, 150)
	}
	if len(q) >= 2 {
		for stored, picks := range m.aliases {
			if stored != q && strings.HasPrefix(stored, q) {
				apply(stored, picks, 70)
			}
		}
	}
	return bonuses
}

// undoWindow is how long a pick can be taken back by asking, in seconds.
const undoWindow = 3600

// Undoable is the last pick that says how to take it back, nil for none
// lately.
func (m *Model) Undoable(now time.Time) *Event {
	if m.undoable == nil || now.Unix()-m.undoable.TS > undoWindow {
		return nil
	}
	return m.undoable
}

// Repeatable is the last pick that a query leads to.
func (m *Model) Repeatable() *Event { return m.repeat }
