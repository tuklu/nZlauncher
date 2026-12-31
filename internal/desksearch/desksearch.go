// Package desksearch answers the searches desktops have themselves: the
// overview of GNOME Shell and KDE's KRunner. Both ask over D-Bus, each in its
// own words; the files that tell them where are in packaging/desktop.
package desksearch

import (
	"errors"
	"fmt"
	"hash/fnv"
	"strings"
	"sync"

	"github.com/godbus/dbus/v5"

	"github.com/tuklu/nZlauncher/internal/action"
	"github.com/tuklu/nZlauncher/internal/config"
	"github.com/tuklu/nZlauncher/internal/engine"
	"github.com/tuklu/nZlauncher/internal/identity"
	"github.com/tuklu/nZlauncher/internal/learn"
	"github.com/tuklu/nZlauncher/internal/shell"
)

const (
	busName    = identity.AppID + ".Search"
	objectPath = "/dev/tuklu/nzlauncher/Search"
	gnomeIface = "org.gnome.Shell.SearchProvider2"
	kdeIface   = "org.kde.krunner1"
)

// Serve answers on the session bus until the connection closes with the
// process.
func Serve() error {
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		return err
	}
	s := &search{ask: func(q string) ([]action.Action, error) { return engine.QueryFor(q, "") }, run: shell.LaunchAfterHide, record: record}
	if err := s.export(conn); err != nil {
		conn.Close()
		return err
	}
	return nil
}

func record(a action.Action, q string) error {
	return learn.Append(learn.Now(learn.Event{ID: a.ID, Query: q, Undo: a.Undo}))
}

type search struct {
	ask    func(q string) ([]action.Action, error)
	run    func(cmd string) error
	record func(a action.Action, q string) error

	mu sync.Mutex
	// by key, since a pick comes back as only that; earlier is the map before
	// this one, still there for a desktop that shows results from it
	shown, earlier map[string]offer
}

type offer struct {
	action.Action
	key   string // what the desktop knows it by
	query string
}

// key tells results apart that share an id, like the rows of the clipboard.
// GNOME Shell also keeps showing what it first got for one.
func key(a action.Action) string {
	h := fnv.New64a()
	h.Write([]byte(a.Name + "\x00" + a.Cmd))
	return fmt.Sprintf("%s#%x", a.ID, h.Sum64())
}

func (s *search) export(conn *dbus.Conn) error {
	if err := conn.Export(gnome{s}, objectPath, gnomeIface); err != nil {
		return err
	}
	if err := conn.Export(krunner{s}, objectPath, kdeIface); err != nil {
		return err
	}
	reply, err := conn.RequestName(busName, dbus.NameFlagDoNotQueue)
	if err == nil && reply != dbus.RequestNameReplyPrimaryOwner {
		err = errors.New(busName + " is taken")
	}
	return err
}

// offers is what the engine has for q, without what the desktop's own search
// shows next to it: apps it finds by name, and the web search.
func (s *search) offers(desktop, q string) ([]offer, error) {
	settings, err := config.LoadSettings()
	if err != nil {
		return nil, err // it may be turned off in there
	}
	if on, set := settings.SearchIn[desktop]; set && !on || strings.TrimSpace(q) == "" {
		return nil, nil
	}
	all, err := s.ask(q)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.shown == nil || len(s.shown) > 2000 {
		s.shown, s.earlier = map[string]offer{}, s.shown
	}
	var out []offer
	for _, a := range all {
		if a.Group == "fallback" || a.Group == "app" && strings.Contains(strings.ToLower(a.Name), strings.ToLower(strings.TrimSpace(q))) {
			continue
		}
		o := offer{a, key(a), q}
		s.shown[o.key] = o
		out = append(out, o)
	}
	return out, nil
}

func (s *search) offer(id string) (offer, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if o, ok := s.shown[id]; ok {
		return o, true
	}
	o, ok := s.earlier[id]
	return o, ok
}

// pick runs a result. q is what was typed for it, empty when the desktop does
// not say.
func (s *search) pick(id, q string) *dbus.Error {
	o, ok := s.offer(id)
	if !ok {
		return dbus.MakeFailedError(errors.New("no result " + id))
	}
	if err := s.run(o.Cmd); err != nil {
		return dbus.MakeFailedError(err)
	}
	if q == "" {
		q = o.query
	}
	if err := s.record(o.Action, q); err != nil {
		return dbus.MakeFailedError(err)
	}
	return nil
}

func icon(a action.Action) string {
	if a.IconName != "" {
		return a.IconName
	}
	return identity.AppID
}

// ---- GNOME Shell -------------------------------------------------------------

type gnome struct{ s *search }

func (g gnome) GetInitialResultSet(terms []string) ([]string, *dbus.Error) {
	found, err := g.s.offers("gnome", strings.Join(terms, " "))
	if err != nil {
		return nil, dbus.MakeFailedError(err)
	}
	ids := []string{}
	for _, a := range found {
		ids = append(ids, a.key)
	}
	return ids, nil
}

func (g gnome) GetSubsearchResultSet(_, terms []string) ([]string, *dbus.Error) {
	return g.GetInitialResultSet(terms)
}

func (g gnome) GetResultMetas(ids []string) ([]map[string]dbus.Variant, *dbus.Error) {
	metas := []map[string]dbus.Variant{}
	for _, id := range ids {
		o, ok := g.s.offer(id)
		if !ok {
			continue
		}
		metas = append(metas, map[string]dbus.Variant{
			"id":          dbus.MakeVariant(id),
			"name":        dbus.MakeVariant(o.Name),
			"description": dbus.MakeVariant(o.Badge()),
			"gicon":       dbus.MakeVariant(icon(o.Action)),
		})
	}
	return metas, nil
}

func (g gnome) ActivateResult(id string, terms []string, _ uint32) *dbus.Error {
	return g.s.pick(id, strings.Join(terms, " "))
}

// LaunchSearch is a click on the provider itself: all results, in the launcher.
func (g gnome) LaunchSearch(terms []string, _ uint32) *dbus.Error {
	cli, err := shell.CLI()
	if err == nil {
		err = g.s.run(shell.Quote(cli) + " bar " + shell.Quote(strings.Join(terms, " ")))
	}
	if err != nil {
		return dbus.MakeFailedError(err)
	}
	return nil
}

// ---- KRunner -----------------------------------------------------------------

type krunner struct{ s *search }

// match is a(sssida{sv}): type is how good it is next to what other runners
// found, from 0 to 100, relevance the order among ours.
type match struct {
	ID, Text, Icon string
	Type           int32
	Relevance      float64
	Properties     map[string]dbus.Variant
}

// KRunner shows every match it gets, among those of all its other runners.
const krunnerMatches = 5

func (k krunner) Match(q string) ([]match, *dbus.Error) {
	found, err := k.s.offers("krunner", q)
	if err != nil {
		return nil, dbus.MakeFailedError(err)
	}
	matches := []match{}
	for i, a := range found[:min(len(found), krunnerMatches)] {
		matches = append(matches, match{a.key, a.Name, icon(a.Action), 70, 1 - float64(i)/10,
			map[string]dbus.Variant{"subtext": dbus.MakeVariant(a.Badge())}})
	}
	return matches, nil
}

// krunnerAction is a(sss), a button beside a match. There are none.
type krunnerAction struct{ ID, Text, Icon string }

func (k krunner) Actions() ([]krunnerAction, *dbus.Error) { return []krunnerAction{}, nil }

func (k krunner) Run(id, _ string) *dbus.Error { return k.s.pick(id, "") }
