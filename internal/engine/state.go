package engine

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/tuklu/nZlauncher/internal/action"
	"github.com/tuklu/nZlauncher/internal/blocks"
	"github.com/tuklu/nZlauncher/internal/cage"
	"github.com/tuklu/nZlauncher/internal/compositor"
	"github.com/tuklu/nZlauncher/internal/config"
	"github.com/tuklu/nZlauncher/internal/files"
	"github.com/tuklu/nZlauncher/internal/icons"
	"github.com/tuklu/nZlauncher/internal/intent"
	"github.com/tuklu/nZlauncher/internal/learn"
	"github.com/tuklu/nZlauncher/internal/platform"
	"github.com/tuklu/nZlauncher/internal/portable"
	"github.com/tuklu/nZlauncher/internal/providers"
	"github.com/tuklu/nZlauncher/internal/sysinfo"
)

// How long a looked-up SSID is trusted; spawning iw on every keystroke costs
// more than the rest of a query.
const ssidTTL = 10 * time.Second

// state keeps what a query needs between keystrokes of one process. Every
// query stats the source files (microseconds) and reloads only what changed.
type state struct {
	mu sync.Mutex

	settingsStamp string
	settings      config.Settings

	catalogStamp string
	catalog      config.Catalog
	catalogErr   error

	blocksStamp string
	blocks      []action.Action
	asks        *intent.Asks
	phrases     []slotPhrase
	added       map[string]bool
	careful     map[string]bool

	appsStamp string
	apps      []action.Action

	eventsFile    os.FileInfo
	eventsOffset  int64
	events        []learn.Event
	frecencyStamp string
	learnedValid  bool
	stats         map[string]learn.Stat
	model         *learn.Model

	ssid   string
	ssidAt time.Time

	boostStamp string // events offset and the recent files list it was built from

	windows []action.Action
}

// Set by the compositor's event watcher whenever the window list may differ from
// the cached one. Starts true so the first query fetches.
var (
	windowsStale    atomic.Bool
	watchingWindows atomic.Bool
	startWatch      sync.Once
)

// windowList is the open windows, refetched only after the compositor
// reported a change. Without the event socket it fetches every time, as before.
func (s *state) windowList() []action.Action {
	s.watchWindows()

	s.mu.Lock()
	defer s.mu.Unlock()
	// clear the flag before fetching, so an event during the fetch is not lost
	if windowsStale.Swap(false) || !watchingWindows.Load() || s.windows == nil {
		s.windows = providers.Windows()
	}
	return slices.Clone(s.windows)
}

func (s *state) watchWindows() {
	startWatch.Do(func() {
		windowsStale.Store(true)
		watchingWindows.Store(true)
		go func() {
			compositor.Watch(func() {
				windowsStale.Store(true)
				changed.give()
			})
			watchingWindows.Store(false)
		}()
	})
}

var cache state

var builtinActions = sync.OnceValue(blocks.Builtin)

var cmdSlots = []string{"{minutes}", "{rest}", levelSlot, choiceSlot, sentenceSlot}

// snapshot is one query's view: actions is a private copy, since ranking
// sorts and appends in place.
type snapshot struct {
	raw       string // the query as typed, capitals and all
	actions   []action.Action
	stats     map[string]learn.Stat
	model     *learn.Model
	ssid      string
	settings  config.Settings
	asks      *intent.Asks
	linked    []action.Action // entries that show a list or open a query
	phrases   []slotPhrase
	added     map[string]bool          // ids from blocks someone else wrote
	careful   map[string]bool          // ids of what cannot be taken back
	builtin   []action.Action          // what the built-in blocks have, in use or not
	slotted   map[string]action.Action // entries whose command waits for a value
	fallbacks []action.Action          // offered below the web search
}

func (s *state) snapshot(now time.Time) (snapshot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.refreshSettings()
	s.refreshCatalog()
	if s.catalogErr != nil {
		return snapshot{}, s.catalogErr
	}
	s.refreshBlocks()
	s.refreshApps()
	s.refreshLearned()
	s.refreshFileBoosts(now)
	if now.Sub(s.ssidAt) > ssidTTL {
		s.ssid, s.ssidAt = sysinfo.CurrentSSID(), now
	}

	actions := make([]action.Action, 0, len(s.catalog.Actions)+len(s.blocks)+len(s.apps))
	slotted := map[string]action.Action{}
	var linked, fallbacks []action.Action
	// checked per query, so a tool installed later shows up within a minute
	add := func(a action.Action) {
		if len(a.Steps) > 0 {
			a.Cmd = steps(a)
		}
		switch {
		case a.Open != "" || a.List != "":
			if installed(a) && !slices.ContainsFunc(linked, func(b action.Action) bool { return a.ID == b.ID }) {
				linked = append(linked, a)
			}
		case a.Cmd == "" || !installed(a):
		case a.Fallback:
			if !slices.ContainsFunc(fallbacks, func(b action.Action) bool { return a.ID == b.ID }) {
				fallbacks = append(fallbacks, a)
			}
		case slices.ContainsFunc(cmdSlots, func(slot string) bool { return strings.Contains(a.Cmd, slot) }):
			if _, ok := slotted[a.ID]; !ok {
				slotted[a.ID] = a
			}
		default:
			actions = append(actions, runnable(a)...)
		}
	}
	for _, a := range s.catalog.Actions {
		add(a)
	}
	// the catalog's own action of the same id comes before a block's, and so
	// does the first variant of a block that fits this machine
	for _, a := range s.blocks {
		if !slices.ContainsFunc(actions, func(b action.Action) bool { return a.ID == b.ID }) {
			add(a)
		}
	}
	// added ones last, one called like an app is not the app
	of := slices.IndexFunc(actions, func(a action.Action) bool { return a.Dir != "" })
	if of < 0 {
		of = len(actions)
	}
	actions = slices.Insert(actions, of, s.apps...)
	return snapshot{actions: actions, stats: s.stats, model: s.model, ssid: s.ssid, settings: s.settings,
		asks: s.asks, linked: linked, phrases: s.phrases, builtin: builtinActions(), added: s.added, careful: s.careful, slotted: slotted, fallbacks: fallbacks}, nil
}

// OnSettings is told the settings when they are read and when they change. The
// server package sets it, to index other folders.
var OnSettings = func(config.Settings) {}

// The catalog stamp is part of it: a legacy [settings] block lives there.
func (s *state) refreshSettings() {
	stamp := stampOf(config.SettingsFiles()...)
	if stamp == s.settingsStamp && s.settingsStamp != "" {
		return
	}
	// a broken config.toml keeps the last good settings
	if settings, err := config.LoadSettings(); err == nil || s.settingsStamp == "" {
		s.settings = settings
	}
	s.settingsStamp = stampOf(config.SettingsFiles()...)
	settings := s.settings
	OnSettings(settings)
	providers.Configure(settings.Provider)
	platform.Configure(settings.Backends)
	portable.Configure(settings.Commands, settings.Terminal)
}

// groupIcons stand in for a catalog entry that names no icon of its own.
var groupIcons = map[string]string{
	"power": "\U000f0425", "toggle": "\U000f0a1e", "capture": "\U000f0100", "info": "\U000f02fd",
	"app": "\U000f003b", "tweak": "\U000f0493",
}

// installed reports whether a catalog entry's programs are on PATH: the
// first word of its command, past any VAR=value, and what it requires.
func installed(a action.Action) bool {
	if len(a.Desktop) > 0 && !slices.ContainsFunc(a.Desktop, platform.IsDesktop) {
		return false
	}
	_, refills := a.Refill()
	for _, word := range strings.Fields(a.Cmd) {
		// a terminal entry is a bash script, it may start with a keyword; one
		// that reopens the launcher is answered in place
		if a.Terminal || refills {
			break
		}
		if strings.Contains(word, "=") {
			continue
		}
		if a.Dir != "" && strings.Contains(word, "/") {
			word = filepath.Join(a.Dir, word)
		}
		if !portable.Have(word) {
			return false
		}
		break
	}
	for _, program := range a.Requires {
		if !portable.Have(program) {
			return false
		}
	}
	for _, program := range a.Unless {
		if portable.Have(program) {
			return false
		}
	}
	return true
}

func (s *state) refreshCatalog() {
	stamp := stampOf(config.CatalogPath(), config.SealedCatalogPath())
	if stamp == s.catalogStamp && s.catalogStamp != "" {
		return
	}
	s.catalog, s.catalogErr = config.Load()
	for i := range s.catalog.Actions {
		if a := &s.catalog.Actions[i]; a.Icon == "" && a.IconName == "" {
			a.Icon = groupIcons[a.Group]
		}
	}
	// stamp after loading: Load writes the default catalog on a first run
	s.catalogStamp = stampOf(config.CatalogPath(), config.SealedCatalogPath())
}

func (s *state) refreshBlocks() {
	stamp := fmt.Sprint(cage.Available(), stampOf(append(blocks.Files(), config.CatalogPath(), config.SealedCatalogPath())...))
	if stamp == s.blocksStamp && s.asks != nil {
		return
	}
	loaded, err := blocks.Load()
	if err != nil {
		log.Print(err)
	}
	all := slices.Concat(s.catalog.Actions, loaded)
	s.added, s.careful = map[string]bool{}, map[string]bool{}
	for _, a := range all {
		if a.Dir != "" {
			s.added[a.ID] = true
		}
		if a.Careful {
			s.careful[a.ID] = true
		}
	}
	s.blocks, s.asks, s.phrases, s.blocksStamp = loaded, blocks.Asks(all), slotPhrases(all), stamp
}

// Apps depend on the .desktop directories and on the icon library they are
// decorated from.
func (s *state) refreshApps() {
	iconDir := filepath.Join(config.Dir(), "icons")
	stamp := s.settings.IconLibrary + stampOf(append(providers.AppDirs(), iconDir)...)
	if stamp == s.appsStamp && s.apps != nil {
		return
	}
	lib := icons.Load(iconDir, s.settings.IconLibrary)
	s.apps = providers.Apps(lib)
	s.appsStamp = s.settings.IconLibrary + stampOf(append(providers.AppDirs(), iconDir)...)
}

// The event log is append-only: read the new tail, and rebuild the
// aggregates only when something arrived or the legacy baseline changed.
func (s *state) refreshLearned() {
	info, err := os.Stat(learn.EventsPath())
	if err != nil || info.Size() < s.eventsOffset || !os.SameFile(info, s.eventsFile) {
		s.events, s.eventsOffset, s.learnedValid = nil, 0, false
	}
	s.eventsFile = info
	fresh, offset := learn.EventsSince(s.eventsOffset)
	s.eventsOffset = offset
	s.events = append(s.events, fresh...)

	frecency := stampOf(learn.FrecencyPath())
	if len(fresh) == 0 && frecency == s.frecencyStamp && s.learnedValid {
		return
	}
	s.stats = learn.Stats(s.events)
	s.model = learn.BuildModel(s.events)
	s.frecencyStamp, s.learnedValid = frecency, true
}

// stampOf changes whenever any of the paths is created, removed, renamed
// into, or rewritten. For a directory, adding or removing an entry counts.
func stampOf(paths ...string) string {
	var b strings.Builder
	for _, p := range paths {
		if info, err := os.Stat(p); err == nil {
			fmt.Fprintf(&b, "%d:%d;", info.ModTime().UnixNano(), info.Size())
		} else {
			b.WriteString("-;")
		}
	}
	return b.String()
}

// refreshFileBoosts tells the file index which files the user opens: the
// ones picked through nzlauncher, by frecency, and the desktop's recent
// files, by how recent. Rebuilt only when either source changed.
func (s *state) refreshFileBoosts(now time.Time) {
	stamp := fmt.Sprint(s.eventsOffset, stampOf(providers.RecentFilesPath()))
	if stamp == s.boostStamp {
		return
	}
	s.boostStamp = stamp
	points := map[string]int{}
	for i, path := range providers.RecentPaths(20) {
		points[path] = max(15-i/2, 5)
	}
	for id, st := range s.stats {
		if path, ok := strings.CutPrefix(id, "file:"); ok {
			points[path] = max(points[path], min(int(learn.Score(st, now.Unix()))+5, 30))
		}
	}
	files.SetBoosts(points)
}
