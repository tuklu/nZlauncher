// Package learn turns the launch event log into frecency and context signals.
package learn

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"time"

	"github.com/tuklu/nZlauncher/internal/action"
	"github.com/tuklu/nZlauncher/internal/config"
	"github.com/tuklu/nZlauncher/internal/sysinfo"
	"github.com/tuklu/nZlauncher/internal/vault"
)

// Append-only launch log: the source of truth for all learning.
// frecency.json is kept read-only as the pre-log baseline.
type Event struct {
	ID      string `json:"id"`
	TS      int64  `json:"ts"`
	Query   string `json:"q,omitempty"`
	Battery bool   `json:"bat,omitempty"`
	SSID    string `json:"ssid,omitempty"`
	Focused string `json:"focus,omitempty"`
	// Miss is a wording given up for another one, it has no ID
	Miss bool `json:"miss,omitempty"`
	// Undo is the query that takes the pick back
	Undo string `json:"undo,omitempty"`
}

func dataDir() string {
	return config.DataDir()
}

func eventsPath() string {
	if Sealed() {
		return sealedPath()
	}
	return plainPath()
}

func frecencyPath() string {
	if exists(sealedFrecency()) {
		return sealedFrecency()
	}
	return plainFrecency()
}

// Record appends one launch to the event log, tagged with current context.
func Record(a action.Action, query string) error {
	return RecordFor(a, query, os.Getenv("NZ_FOCUSED"))
}

// RecordFor is Record with the window the user came from given explicitly,
// for a face that outlives one invocation.
func RecordFor(a action.Action, query, focusedClass string) error {
	return record(Event{ID: a.ID, Undo: a.Undo, Query: query, Focused: focusedClass})
}

func record(e Event) error {
	if Sealed() && Handoff(e) == nil {
		return nil
	}
	return Append(Now(e))
}

// Now stamps an event with the time and, for a pick, the context.
func Now(e Event) Event {
	e.TS = time.Now().Unix()
	if !e.Miss {
		e.Battery, e.SSID = sysinfo.OnBattery(), sysinfo.CurrentSSID()
	}
	return e
}

func LoadEvents() []Event {
	events, _ := EventsSince(0)
	return events
}

// EventsSince reads the complete lines of the log from offset on and returns
// them with the offset just past the last complete line. A trailing line
// without its newline is left for the next call: a launch may be mid-append.
func EventsSince(offset int64) ([]Event, int64) {
	var log *vault.Log
	if Sealed() {
		var err error
		if log, err = openLog(); err != nil {
			return nil, offset
		}
	}
	f, err := os.Open(eventsPath())
	if err != nil {
		return nil, 0
	}
	defer f.Close()
	if _, err := f.Seek(offset, io.SeekStart); err != nil {
		return nil, offset
	}
	data, err := io.ReadAll(f)
	if err != nil {
		return nil, offset
	}
	end := bytes.LastIndexByte(data, '\n')
	if end < 0 {
		return nil, offset
	}

	var events []Event
	for line := range bytes.SplitSeq(data[:end], []byte{'\n'}) {
		if log != nil {
			// the header is no event and does not open either
			if line, err = log.Open(line); err != nil {
				continue
			}
		}
		var e Event
		if json.Unmarshal(line, &e) == nil && (e.ID != "" || e.Miss) {
			events = append(events, e)
		}
	}
	return events, offset + int64(end) + 1
}

// EventsPath and FrecencyPath are exposed so callers can tell when they change.
func EventsPath() string   { return eventsPath() }
func FrecencyPath() string { return frecencyPath() }

// Legacy aggregates as baseline, then replay the event log on top.
func Stats(events []Event) map[string]Stat {
	stats := map[string]Stat{}
	if data, err := frecencyText(); err == nil {
		json.Unmarshal(data, &stats)
	}
	for _, e := range events {
		if e.Miss {
			continue
		}
		s := stats[e.ID]
		s.Hits++
		if e.TS > s.Last {
			s.Last = e.TS
		}
		stats[e.ID] = s
	}
	return stats
}
