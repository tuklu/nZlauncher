// Package files keeps an in-memory index of the files under the user's
// roots, so a file query is a scan of memory instead of a walk of the disk.
// The daemon builds it in the background, rescans it every few minutes, and
// watches the directories where new files usually land so those appear at
// once. Without the daemon nobody builds it and callers fall back to fd.
package files

import (
	"bytes"
	"encoding/binary"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"runtime/debug"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"
)

// A full walk of a large home takes seconds of CPU; the watched directories
// cover where new files usually appear in between.
const rescanEvery = 20 * time.Minute

// Entry is one file, 16 bytes: its folder is shared with its siblings and
// its name lives in the packed buffers.
type Entry struct {
	dir   int32  // index into index.dirs
	mtime uint32 // unix seconds; fits until 2106
	size  int64
}

// lowercase in origAt says that a name has no capitals.
const lowercase = math.MaxUint32

type index struct {
	dirs    []string
	entries []Entry
	built   time.Time
	// every lowercased name, each followed by '\n'; entry i starts at offsets[i]
	names   []byte
	offsets []uint32
	// the names that are not all lowercase as they are on disk, each followed
	// by a zero byte; entry i starts at origAt[i], or is spelled as in names
	orig   []byte
	origAt []uint32
	freq   [256]int // how often each byte occurs in names
	// trigram of a lowercased name -> where its list starts in postings and
	// how many entries it holds. A list is the ascending entries containing
	// the trigram, stored as varint gaps: about 1.5 bytes an entry, not 4.
	trigrams map[uint32][2]uint32
	postings []byte
	// extension -> entries with it, so "pdfs" with no name is a lookup
	byExt map[string][]uint32
	// a directory under a dot folder or inside a build or vendor tree
	// ranks below the user's own files
	buried []bool
	// the walk is depth first, so a folder's whole subtree is one run of
	// entries; lastEntry[d] is where the run of dir d's files ends
	firstEntry, lastEntry []uint32
	// dir indexes by path: everything under a folder is one block of it
	sortedDirs []uint32
	// each folder lowercased and relative to its root, for terms that land
	// in the path: "nzlauncher config" finds ~/.config/nzlauncher/config.toml
	lowerDirs []string
	// files the user opens, resolved to entries once per boost list
	boost atomic.Pointer[resolvedBoost]
}

func (ix *index) path(i int) string {
	return filepath.Join(ix.dirs[ix.entries[i].dir], ix.origName(i))
}

// origName views entry i's name as it is on disk, without copying.
func (ix *index) origName(i int) string {
	at := ix.origAt[i]
	if at == lowercase {
		return ix.lowerName(i)
	}
	b := ix.orig[at:]
	return unsafe.String(&b[0], bytes.IndexByte(b, 0))
}

// list decodes the entries of one trigram.
func (ix *index) list(span [2]uint32) []uint32 {
	out := make([]uint32, 0, span[1])
	buf := ix.postings[span[0]:]
	prev := uint64(0)
	for range span[1] {
		gap, n := binary.Uvarint(buf)
		buf = buf[n:]
		prev += gap
		out = append(out, uint32(prev))
	}
	return out
}

// Config is what to index; Exclude matches a path component ("node_modules")
// or a path below a root ("go/pkg").
type Config struct {
	Roots   []string
	Exclude []string
	Watch   []string
}

var (
	current  atomic.Pointer[index]
	cfg      atomic.Pointer[Config]
	start    sync.Once
	rescanCh = make(chan struct{}, 1)
)

// Ready reports whether a built index can answer queries.
func Ready() bool {
	return current.Load() != nil
}

// Start builds the index in the background and keeps it current. Calling it
// again with a different config rebuilds with the new one.
func Start(c Config) {
	old := cfg.Swap(&c)
	start.Do(func() { go keepCurrent() })
	if old != nil && !slices.Equal(old.Roots, c.Roots) || old != nil && !slices.Equal(old.Exclude, c.Exclude) {
		Rescan()
	}
}

// OnBuilt is told of each new index. The engine package sets it.
var OnBuilt = func() {}

// Rescan asks for a rebuild soon; repeated asks collapse into one.
func Rescan() {
	select {
	case rescanCh <- struct{}{}:
	default:
	}
}

func keepCurrent() {
	go watchHot()
	for {
		began := time.Now()
		current.Store(build(*cfg.Load()))
		OnBuilt()
		// something that keeps writing must not keep the disk busy
		rest := max(time.Second, 10*time.Since(began))
		// a walk allocates far more than the index keeps: hand it back
		// instead of carrying it until the next rescan
		debug.FreeOSMemory()
		select {
		case <-rescanCh:
			// a burst of new files should not cause a rebuild per file
			time.Sleep(max(time.Second, rest-time.Since(began)))
		case <-time.After(rescanEvery):
		}
	}
}

func build(c Config) *index {
	ix := &index{built: time.Now(), byExt: map[string][]uint32{}}
	lists := map[uint32]*postingList{}
	dirOf := map[string]int32{}
	roots := map[string]bool{} // false once walked
	isRoot := func(path string) bool { _, is := roots[path]; return is }
	for _, root := range c.Roots {
		roots[filepath.Clean(root)] = true
	}
	for _, root := range c.Roots {
		root = filepath.Clean(root)
		if !roots[root] {
			continue // named twice
		}
		roots[root] = false
		// the slash also goes into a root that is a link
		top := strings.TrimSuffix(root, "/") + "/"
		filepath.WalkDir(top, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				if d != nil && d.IsDir() {
					return fs.SkipDir
				}
				return nil
			}
			if d.IsDir() {
				// a root in another one has its own turn
				if path != top && (isRoot(path) || excluded(root, path, d.Name(), c.Exclude)) {
					return fs.SkipDir
				}
				return nil
			}
			if !d.Type().IsRegular() {
				return nil
			}
			info, err := d.Info()
			if err != nil {
				return nil
			}
			dir := filepath.Dir(path)
			idx, ok := dirOf[dir]
			if !ok {
				idx = int32(len(ix.dirs))
				dir = strings.Clone(dir) // path is one string per file
				dirOf[dir] = idx
				ix.dirs = append(ix.dirs, dir)
				ix.buried = append(ix.buried, isBuried(strings.TrimPrefix(dir, root)))
				ix.lowerDirs = append(ix.lowerDirs, strings.ToLower(strings.TrimPrefix(dir, root)))
				ix.firstEntry = append(ix.firstEntry, uint32(len(ix.entries)))
				ix.lastEntry = append(ix.lastEntry, 0)
			}
			ix.lastEntry[idx] = uint32(len(ix.entries))
			name := d.Name()
			e := Entry{dir: idx, mtime: uint32(max(info.ModTime().Unix(), 0)), size: info.Size()}
			l := strings.ToLower(name)
			if l == name {
				ix.origAt = append(ix.origAt, lowercase)
			} else {
				ix.origAt = append(ix.origAt, uint32(len(ix.orig)))
				ix.orig = append(append(ix.orig, name...), 0)
			}
			ix.offsets = append(ix.offsets, uint32(len(ix.names)))
			ix.names = append(append(ix.names, l...), '\n')
			for k := 0; k < len(l); k++ {
				ix.freq[l[k]]++
			}
			id := uint32(len(ix.entries))
			for k := 0; k+3 <= len(l); k++ {
				t := trigram(l[k:])
				p := lists[t]
				if p == nil {
					p = &postingList{}
					lists[t] = p
				}
				p.add(id)
			}
			if dot := strings.LastIndexByte(l, '.'); dot > 0 && len(l)-dot <= 6 {
				ext := l[dot+1:]
				ix.byExt[ext] = append(ix.byExt[ext], id)
			}
			ix.entries = append(ix.entries, e)
			return nil
		})
	}
	ix.sortedDirs = make([]uint32, len(ix.dirs))
	for d := range ix.sortedDirs {
		ix.sortedDirs[d] = uint32(d)
	}
	slices.SortFunc(ix.sortedDirs, func(a, b uint32) int { return strings.Compare(ix.dirs[a], ix.dirs[b]) })

	ix.trigrams = make(map[uint32][2]uint32, len(lists))
	total := 0
	for _, p := range lists {
		total += len(p.gaps)
	}
	ix.postings = make([]byte, 0, total)
	for t, p := range lists {
		ix.trigrams[t] = [2]uint32{uint32(len(ix.postings)), p.count}
		ix.postings = append(ix.postings, p.gaps...)
	}
	ix.pack()
	return ix
}

// postingList is the entries of one trigram while they are collected.
type postingList struct {
	gaps        []byte
	last, count uint32
}

func (p *postingList) add(id uint32) {
	if p.count > 0 && p.last == id {
		return // a name repeating a trigram lists itself once
	}
	p.gaps = binary.AppendUvarint(p.gaps, uint64(id-p.last))
	p.last = id
	p.count++
}

// pack moves what is kept away from what the walk threw away. A folder's
// name left where it was made keeps the page of garbage around it in memory.
func (ix *index) pack() {
	ix.dirs = packed(ix.dirs)
	for d, lower := range ix.lowerDirs {
		if dir := ix.dirs[d]; strings.HasSuffix(dir, lower) {
			ix.lowerDirs[d] = dir[len(dir)-len(lower):]
		} else {
			ix.lowerDirs[d] = strings.Clone(lower)
		}
	}
	ix.entries, ix.names, ix.orig = slices.Clone(ix.entries), bytes.Clone(ix.names), bytes.Clone(ix.orig)
	ix.offsets, ix.origAt = slices.Clone(ix.offsets), slices.Clone(ix.origAt)
	byExt := make(map[string][]uint32, len(ix.byExt))
	for ext, ids := range ix.byExt {
		byExt[strings.Clone(ext)] = slices.Clone(ids)
	}
	ix.byExt = byExt
}

// packed is the same strings, back to back in one.
func packed(list []string) []string {
	all := strings.Join(list, "")
	out := make([]string, len(list))
	for i, s := range list {
		out[i], all = all[:len(s)], all[len(s):]
	}
	return out
}

// nameBytes is entry i's lowercased name inside the packed buffer.
func (ix *index) nameBytes(i int) []byte {
	end := len(ix.names) - 1
	if i+1 < len(ix.offsets) {
		end = int(ix.offsets[i+1]) - 1
	}
	return ix.names[ix.offsets[i]:end]
}

// lowerName views the packed name as a string without copying it: the
// buffer is never written after the build, which is what makes that safe.
func (ix *index) lowerName(i int) string {
	b := ix.nameBytes(i)
	if len(b) == 0 {
		return ""
	}
	return unsafe.String(&b[0], len(b))
}

func excluded(root, path, name string, exclude []string) bool {
	rel := strings.TrimPrefix(path, root+"/")
	for _, ex := range exclude {
		if name == ex || rel == ex || strings.HasPrefix(rel, ex+"/") {
			return true
		}
	}
	return false
}

// watchHot follows the directories where downloads and screenshots arrive;
// a file created there triggers a rescan instead of waiting for the timer.
func watchHot() {
	fd, err := syscall.InotifyInit1(syscall.IN_CLOEXEC)
	if err != nil {
		return
	}
	for _, dir := range cfg.Load().Watch {
		syscall.InotifyAddWatch(fd, dir, syscall.IN_CREATE|syscall.IN_MOVED_TO|syscall.IN_DELETE|syscall.IN_MOVED_FROM|syscall.IN_CLOSE_WRITE)
	}
	buf := make([]byte, 64*1024)
	for {
		n, err := syscall.Read(fd, buf)
		if err == syscall.EINTR {
			continue
		}
		if err != nil || n <= 0 {
			return
		}
		if namesFile(buf[:n]) {
			Rescan()
		}
	}
}

// namesFile is whether the events are about more than hidden files, which
// programs rewrite in the home folder all day.
func namesFile(events []byte) bool {
	for len(events) >= syscall.SizeofInotifyEvent {
		end := syscall.SizeofInotifyEvent + int(binary.NativeEndian.Uint32(events[12:]))
		if name := events[syscall.SizeofInotifyEvent:end]; len(name) == 0 || name[0] != '.' {
			return true
		}
		events = events[end:]
	}
	return false
}

// Defaults for a desktop user: everything under home except caches, build
// output and dependency trees.
func DefaultConfig() Config {
	home := os.Getenv("HOME")
	var watch []string
	for _, d := range []string{"", "Downloads", "Desktop", "Documents", "Pictures", "Pictures/Screenshots", "Videos", "Music"} {
		if info, err := os.Stat(filepath.Join(home, d)); err == nil && info.IsDir() {
			watch = append(watch, filepath.Join(home, d))
		}
	}
	return Config{
		Roots: []string{home},
		Exclude: []string{
			".git", ".cache", "go/pkg", "node_modules", ".cargo", ".rustup", ".npm", ".bun",
			".local/share", ".local/state", ".mozilla", ".gradle", ".java", "__pycache__",
			".venv", ".pnpm-store", "target", ".steam", ".wine", "snap", ".pub-cache", ".android",
			"Android/Sdk", "go/pkg", ".dartServer", ".m2",
			// browser and Electron profiles: thousands of cache files each
			".config/chromium", ".config/google-chrome", ".config/BraveSoftware", ".config/vivaldi",
			".config/microsoft-edge", ".config/Claude", ".config/discord", ".config/Code",
			".config/Slack", ".config/Signal", ".config/obsidian", ".config/Electron",
		},
		Watch: watch,
	}
}

// buildTrees are folders full of generated or vendored files: a pdf in a
// vcpkg buildtree is rarely the one wanted.
var buildTrees = map[string]bool{
	"build": true, "builds": true, "buildtrees": true, "vendor": true, "third_party": true,
	"thirdparty": true, "dist": true, "deps": true, "site-packages": true, "vcpkg": true,
	"_deps": true, "obj": true,
}

// isBuried: a dot folder or a build tree anywhere in rel.
func isBuried(rel string) bool {
	for part := range strings.SplitSeq(rel, "/") {
		if strings.HasPrefix(part, ".") || buildTrees[strings.ToLower(part)] || strings.HasPrefix(strings.ToLower(part), "cmake-build") {
			return true
		}
	}
	return false
}

func trigram(s string) uint32 {
	return uint32(s[0])<<16 | uint32(s[1])<<8 | uint32(s[2])
}

// span is the run of entries under the given directories: [lo, hi).
func (ix *index) span(dirs []string) (lo, hi int) {
	lo, hi = len(ix.entries), 0
	at := func(path string) int {
		k, _ := slices.BinarySearchFunc(ix.sortedDirs, path, func(d uint32, p string) int { return strings.Compare(ix.dirs[d], p) })
		return k
	}
	for _, want := range dirs {
		// the folder itself, then every path from want+"/" up to want+"0",
		// the byte after '/'
		for _, d := range ix.sortedDirs[at(want):at(want+"0")] {
			if path := ix.dirs[d]; path == want || strings.HasPrefix(path, want+"/") {
				lo = min(lo, int(ix.firstEntry[d]))
				hi = max(hi, int(ix.lastEntry[d])+1)
			}
		}
	}
	return lo, hi
}

// Boosts are points for files the user opens, by absolute path; the engine
// sets them from its launch history and the desktop's recent files.
var boosts atomic.Pointer[map[string]int]

func SetBoosts(points map[string]int) {
	boosts.Store(&points)
}

type resolvedBoost struct {
	from    *map[string]int
	entries map[int32]int
}

// boostOf is entry i's points. The path list is resolved to entries the
// first time a search sees it with this index: a folder lookup by binary
// search, then a scan of that folder's own run.
func (ix *index) boostOf(i int32) int {
	src := boosts.Load()
	if src == nil {
		return 0
	}
	r := ix.boost.Load()
	if r == nil || r.from != src {
		r = &resolvedBoost{from: src, entries: map[int32]int{}}
		for path, points := range *src {
			if e, ok := ix.find(path); ok {
				r.entries[e] = points
			}
		}
		ix.boost.Store(r)
	}
	return r.entries[i]
}

// find is the entry for an absolute path.
func (ix *index) find(path string) (int32, bool) {
	dir, name := filepath.Dir(path), filepath.Base(path)
	k, found := slices.BinarySearchFunc(ix.sortedDirs, dir, func(d uint32, p string) int { return strings.Compare(ix.dirs[d], p) })
	if !found {
		return 0, false
	}
	d := ix.sortedDirs[k]
	for e := ix.firstEntry[d]; e <= ix.lastEntry[d] && int(e) < len(ix.entries); e++ {
		if ix.entries[e].dir == int32(d) && ix.origName(int(e)) == name {
			return int32(e), true
		}
	}
	return 0, false
}
