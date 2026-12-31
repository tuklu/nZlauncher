package engine

import (
	"slices"
	"sync"
	"time"

	"github.com/tuklu/nZlauncher/internal/blocks"
	"github.com/tuklu/nZlauncher/internal/config"
	"github.com/tuklu/nZlauncher/internal/files"
	"github.com/tuklu/nZlauncher/internal/learn"
	"github.com/tuklu/nZlauncher/internal/providers"
)

// lookEvery is how often the files that results come from are looked at while
// someone wants to know. Windows and the file index say so themselves.
const lookEvery = 2 * time.Second

// signal wakes everyone who waits on it.
type signal struct {
	mu   sync.Mutex
	next chan struct{}
}

func (s *signal) wait() <-chan struct{} {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.next == nil {
		s.next = make(chan struct{})
	}
	return s.next
}

func (s *signal) give() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.next != nil {
		close(s.next)
		s.next = nil
	}
}

var changed signal

func init() { files.OnBuilt = changed.give }

// Changes gets a value when a query may have other results than before, for
// as long as done is open. Several changes the reader has not got to are one.
func Changes(done <-chan struct{}) <-chan struct{} {
	cache.watchWindows()
	out := make(chan struct{}, 1)
	next, stamp := changed.wait(), sourcesStamp()
	go func() {
		defer close(out)
		look := time.NewTicker(lookEvery)
		defer look.Stop()
		for {
			select {
			case <-done:
				return
			case <-next:
				next = changed.wait()
			case <-look.C:
				now := sourcesStamp()
				if now == stamp {
					continue
				}
				stamp = now
			}
			select {
			case out <- struct{}{}:
			default:
			}
		}
	}()
	return out
}

func sourcesStamp() string {
	return stampOf(slices.Concat(config.SettingsFiles(), blocks.Files(), providers.AppDirs(),
		[]string{config.SealedCatalogPath(), learn.EventsPath(), learn.FrecencyPath(), providers.RecentFilesPath()})...)
}
