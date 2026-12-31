// Package server keeps the engine resident and answers queries over a unix
// socket, so frontends stay thin. The protocol is documented in
// docs/protocol.md: one JSON object per line each way, connections reusable.
package server

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"runtime/debug"
	"strings"
	"syscall"
	"time"
	"unicode/utf8"

	"github.com/tuklu/nZlauncher/internal/action"
	"github.com/tuklu/nZlauncher/internal/answer"
	"github.com/tuklu/nZlauncher/internal/config"
	"github.com/tuklu/nZlauncher/internal/desksearch"
	"github.com/tuklu/nZlauncher/internal/engine"
	"github.com/tuklu/nZlauncher/internal/files"
	"github.com/tuklu/nZlauncher/internal/learn"
	"github.com/tuklu/nZlauncher/internal/providers"
	"github.com/tuklu/nZlauncher/internal/tweaks"
)

type Request struct {
	Op      string `json:"op"`                // "query", "learn", "ping", "awake" or "subscribe"
	Q       string `json:"q,omitempty"`       // the query text
	Focused string `json:"focused,omitempty"` // class of the window the user came from
	ID      string `json:"id,omitempty"`      // learn: the result that was picked
	Undo    string `json:"undo,omitempty"`    // learn: its undo
	Miss    bool   `json:"miss,omitempty"`    // learn: q was given up for another wording
}

type Result struct {
	ID       string         `json:"id"`
	Name     string         `json:"name"`
	Icon     string         `json:"icon,omitempty"`
	IconName string         `json:"icon_name,omitempty"`
	Group    string         `json:"group,omitempty"`
	Cmd      string         `json:"cmd"`
	Display  string         `json:"display"`
	Hint     string         `json:"hint,omitempty"`
	Preview  string         `json:"preview,omitempty"`
	From     string         `json:"from,omitempty"`
	To       string         `json:"to,omitempty"`
	Undo     string         `json:"undo,omitempty"`    // query that takes it back
	Fill     string         `json:"fill,omitempty"`    // query to show in place, instead of running cmd
	Actions  []action.Extra `json:"actions,omitempty"` // what else it can do
}

// Protocol goes up when a client written for the one before would break. New
// fields and ops don't count.
const Protocol = 1

type Response struct {
	OK       bool     `json:"ok"`
	Protocol int      `json:"protocol,omitempty"`
	Changed  bool     `json:"changed,omitempty"` // subscribe: ask again
	Error    string   `json:"error,omitempty"`
	Version  string   `json:"version,omitempty"`
	Results  []Result `json:"results,omitempty"`
}

func SocketPath() string {
	dir := os.Getenv("XDG_RUNTIME_DIR")
	if dir == "" {
		dir = fmt.Sprintf("/run/user/%d", os.Getuid())
	}
	return filepath.Join(dir, "nzlauncher.sock")
}

func version() string {
	if info, ok := debug.ReadBuildInfo(); ok {
		return info.Main.Version
	}
	return "unknown"
}

// Serve listens until SIGINT or SIGTERM. A socket left by a dead daemon is
// replaced; a live one means another daemon already serves this session.
// keepRatesFresh refreshes the currency cache; the call itself does nothing
// while the cache is under a day old, so checking often is cheap and a
// laptop that was offline catches up soon after it is back.
func keepRatesFresh() {
	for {
		if providers.On("currency") {
			if err := answer.RefreshRates(); err != nil {
				log.Printf("currency rates: %v", err)
			}
		}
		time.Sleep(30 * time.Minute)
	}
}

func Serve() error {
	path := SocketPath()
	if conn, err := net.DialTimeout("unix", path, 100*time.Millisecond); err == nil {
		conn.Close()
		return errors.New("already running on " + path)
	}
	os.Remove(path)

	ln, err := net.Listen("unix", path)
	if err != nil {
		return err
	}
	if err := os.Chmod(path, 0o600); err != nil {
		ln.Close()
		return err
	}
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		<-stop
		ln.Close()
	}()
	defer os.Remove(path)

	// most of the heap is the file index, which never becomes garbage: at the
	// default the daemon would grow to twice its size between collections
	debug.SetGCPercent(20)
	engine.OnSettings = startFileIndex
	engine.Warm()
	go func() {
		providers.PruneClipCache()
		providers.WarmClipboard()
	}()
	go keepRatesFresh()
	if err := desksearch.Serve(); err != nil {
		log.Printf("no answers in GNOME or KDE search: %v", err)
	}
	for {
		conn, err := ln.Accept()
		if err != nil {
			if errors.Is(err, net.ErrClosed) {
				return nil
			}
			return err
		}
		go handle(conn)
	}
}

func handle(conn net.Conn) {
	defer conn.Close()
	in := bufio.NewScanner(conn)
	in.Buffer(make([]byte, 64*1024), 1024*1024)
	out := json.NewEncoder(conn)
	for in.Scan() {
		var req Request
		if err := json.Unmarshal(in.Bytes(), &req); err != nil {
			out.Encode(Response{Error: "bad request: " + err.Error()})
			continue
		}
		if req.Op == "subscribe" {
			gone := make(chan struct{})
			go func() {
				for in.Scan() {
				}
				close(gone)
			}()
			report(conn, engine.Changes(gone))
			return
		}
		out.Encode(respond(req))
	}
}

// atMost spaces the reports: a terminal can change its title many times a
// second.
const atMost = 250 * time.Millisecond

// report writes a line per change until the client is gone or stops reading.
func report(conn net.Conn, changes <-chan struct{}) {
	out := json.NewEncoder(conn)
	line := Response{OK: true}
	for {
		conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
		if out.Encode(line) != nil {
			return
		}
		if line.Changed {
			time.Sleep(atMost)
		}
		if _, on := <-changes; !on {
			return
		}
		line.Changed = true
	}
}

func init() {
	learn.Handoff = func(e learn.Event) error {
		_, err := Ask(Request{Op: "learn", ID: e.ID, Q: e.Query, Undo: e.Undo, Focused: e.Focused, Miss: e.Miss})
		return err
	}
}

func respond(req Request) Response {
	switch req.Op {
	case "ping":
		return Response{OK: true, Version: version(), Protocol: Protocol}
	case "query":
		acts, err := engine.QueryFor(req.Q, req.Focused)
		if err != nil {
			return Response{Error: err.Error()}
		}
		return Response{OK: true, Results: results(acts)}
	case "learn":
		if req.ID == "" && !req.Miss {
			return Response{Error: "learn needs an id, or miss"}
		}
		if err := learn.Append(learn.Now(learn.Event{ID: req.ID, Query: req.Q, Undo: req.Undo, Focused: req.Focused, Miss: req.Miss})); err != nil {
			return Response{Error: err.Error()}
		}
		return Response{OK: true}
	case "awake":
		// "off", seconds for the screen hold, or "<screen|sleep|all>:<secs|off>"
		if err := tweaks.ApplyAwake(req.Q); err != nil {
			return Response{Error: err.Error()}
		}
		return Response{OK: true}
	}
	return Response{Error: "unknown op: " + req.Op}
}

func results(acts []action.Action) []Result {
	out := make([]Result, len(acts))
	for i, a := range acts {
		fill, _ := a.Refill()
		a.Cmd = asJSON(a.Cmd)
		a = a.WithExtras(func(e action.Extra) action.Extra { return action.Extra{Name: e.Name, Cmd: asJSON(e.Cmd)} })
		out[i] = Result{Fill: fill, ID: a.ID, Name: a.Name, Icon: a.Icon, IconName: a.IconName, Group: a.Group, Cmd: a.Cmd, Display: a.Display(), Hint: a.Hint, Preview: a.Preview, From: a.From, To: a.To, Undo: a.Undo, Actions: a.Actions}
	}
	return out
}

// asJSON is a command that survives JSON, which only has valid UTF-8: a file
// name from an old archive may not be. The shell puts the bytes back.
func asJSON(cmd string) string {
	if utf8.ValidString(cmd) {
		return cmd
	}
	var octal strings.Builder
	for _, b := range []byte(cmd) {
		fmt.Fprintf(&octal, `\%03o`, b)
	}
	return `eval "$(printf '` + octal.String() + `')"`
}

// Ask sends one request to a running daemon. It fails fast when there is
// none, so callers can fall back to running the engine themselves.
func Ask(req Request) (Response, error) {
	conn, err := net.DialTimeout("unix", SocketPath(), 50*time.Millisecond)
	if err != nil {
		return Response{}, err
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(5 * time.Second))
	if err := json.NewEncoder(conn).Encode(req); err != nil {
		return Response{}, err
	}
	var resp Response
	if err := json.NewDecoder(bufio.NewReader(conn)).Decode(&resp); err != nil {
		return Response{}, err
	}
	if !resp.OK {
		return resp, errors.New(resp.Error)
	}
	return resp, nil
}

// FaceSocketPath is where a resident GTK face listens for the bar.
func FaceSocketPath() string {
	return filepath.Join(filepath.Dir(SocketPath()), "nzlauncher-gtk.sock")
}

// ToggleFace asks a resident GTK face to show (with this query and focus
// context) or hide. It fails fast when no face is running.
func ToggleFace(q, focused string) error {
	conn, err := net.DialTimeout("unix", FaceSocketPath(), 50*time.Millisecond)
	if err != nil {
		return err
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(2 * time.Second))
	if err := json.NewEncoder(conn).Encode(Request{Op: "toggle", Q: q, Focused: focused}); err != nil {
		return err
	}
	var resp Response
	if err := json.NewDecoder(conn).Decode(&resp); err != nil {
		return err
	}
	if !resp.OK {
		return errors.New(resp.Error)
	}
	return nil
}

// ListenFace binds the face socket, replacing a stale one. It refuses when a
// live face already owns it.
func ListenFace() (net.Listener, error) {
	path := FaceSocketPath()
	if conn, err := net.DialTimeout("unix", path, 100*time.Millisecond); err == nil {
		conn.Close()
		return nil, errors.New("a resident face already runs on " + path)
	}
	os.Remove(path)
	ln, err := net.Listen("unix", path)
	if err != nil {
		return nil, err
	}
	if err := os.Chmod(path, 0o600); err != nil {
		ln.Close()
		return nil, err
	}
	return ln, nil
}

// The file index lives as long as the daemon, with config.toml's roots and
// excludes when set.
func startFileIndex(s config.Settings) {
	c := files.DefaultConfig()
	if roots := s.FileRoots(); len(roots) > 0 {
		c.Roots = roots
	}
	if len(s.Files.Exclude) > 0 {
		c.Exclude = s.Files.Exclude
	}
	files.Start(c)
}

// Query is what a face calls per keystroke: the daemon's answer when it
// runs, so every frontend shares its index and caches, otherwise the engine
// in this process.
func Query(q, focused string) ([]action.Action, error) {
	resp, err := Ask(Request{Op: "query", Q: q, Focused: focused})
	if err != nil && resp.Error == "" {
		return engine.QueryFor(q, focused)
	}
	if err != nil {
		return nil, err
	}
	acts := make([]action.Action, len(resp.Results))
	for i, r := range resp.Results {
		acts[i] = action.Action{ID: r.ID, Name: r.Name, Icon: r.Icon, IconName: r.IconName,
			Group: r.Group, Cmd: r.Cmd, Hint: r.Hint, Preview: r.Preview, From: r.From, To: r.To, Undo: r.Undo, Actions: r.Actions}
	}
	return acts, nil
}
