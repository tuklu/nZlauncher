// Package gtk is the GTK4 face: layer-shell overlay or managed window,
// real app icons, themed via ~/.config/nzlauncher/theme/nz-gtk.css.
package gtk

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	layershell "github.com/diamondburned/gotk4-layer-shell/pkg/gtk4layershell"
	"github.com/diamondburned/gotk4/pkg/gdk/v4"
	"github.com/diamondburned/gotk4/pkg/gio/v2"
	"github.com/diamondburned/gotk4/pkg/glib/v2"
	"github.com/diamondburned/gotk4/pkg/gtk/v4"

	"github.com/tuklu/nZlauncher/internal/action"
	"github.com/tuklu/nZlauncher/internal/config"
	"github.com/tuklu/nZlauncher/internal/identity"
	"github.com/tuklu/nZlauncher/internal/learn"
	"github.com/tuklu/nZlauncher/internal/server"
	"github.com/tuklu/nZlauncher/internal/shell"
)

// Run opens the face. A resident face stays alive hidden after a pick or
// Escape, and the bar shows it again through server.ToggleFace.
func Run(initial, mode string, resident bool) error {
	// no D-Bus name: the face socket already keeps one face per session, and
	// registering one only costs startup time
	app := gtk.NewApplication(identity.AppID, gio.ApplicationNonUnique)
	var picked string // one-shot face: command to run once the window is gone
	app.ConnectActivate(func() {
		settings, _ := config.LoadSettings()
		bell := setupErrorSound(settings.ErrorSound)
		f := buildWindow(app, mode, resident, &picked)
		f.bell = bell
		f.show(initial, os.Getenv("NZ_FOCUSED"))
		if resident {
			app.Hold()
			go serveFace(f)
		}
	})
	if code := app.Run(nil); code > 0 {
		os.Exit(code)
	}
	if picked != "" {
		return shell.LaunchAfterClose(picked)
	}
	return nil
}

const defaultGTKCSS = `/* nZlauncher GTK theme - edit freely */
window.nz {
  background: rgba(24, 24, 32, 0.94);
  color: #f4f1f6;
  border-radius: 16px;
}
.nz-entry {
  color: inherit;
  background: alpha(currentColor, 0.1);
  font-size: 17px;
  margin: 14px 14px 6px 14px;
  border-radius: 10px;
  padding: 6px 10px;
}
.nz-entry image {
  color: inherit;
}
.nz-list {
  color: inherit;
  background: transparent;
  margin: 0 8px 10px 8px;
}
.nz-list row {
  padding: 7px 12px;
  border-radius: 10px;
  margin: 1px 4px;
}
/* not @accent_bg_color: some GTK and theme mixes leave it invisible */
.nz-list row:selected {
  background: alpha(currentColor, 0.16);
}
.nz-name {
  font-size: 14px;
}
.nz-preview {
  margin: 0 14px 10px 0;
  padding: 8px;
  border-radius: 10px;
  background: alpha(currentColor, 0.05);
}
.nz-preview-text {
  font-family: monospace;
  font-size: 11px;
}
.nz-badge {
  font-size: 11px;
  opacity: 0.55;
}
/* a conversion: what you asked, an arrow, the answer */
.nz-convert {
  padding: 12px 0;
}
.nz-from, .nz-to {
  font-size: 24px;
}
.nz-from, .nz-arrow {
  opacity: 0.6;
}
`

// face is the one window, reused for every show in resident mode.
type face struct {
	bell    func() // plays the error sound; nil when off or left to GTK
	dismiss func()
	run     func(cmd string)

	win     *gtk.ApplicationWindow
	overlay bool // a layer surface, which the theme can place
	css     *gtk.CSSProvider
	stamp   string // the theme's files, as they were read
	layout
	actions []action.Action
	asked   string // what actions answer
	// what the query found, while actions are what one of them can do
	found []action.Action
	from  int // the one

	focused string // class of the window the user came from
	trail   learn.Trail
}

func (f *face) show(q, focused string) {
	f.focused = focused
	if f.stamp != themeStamp() {
		f.dress()
	}
	f.entry.SetText(q)
	f.refresh()
	f.win.SetVisible(true)
	f.win.Present()
	setClass(f.win, "nz-open", true)
	// focus selects the text; a prefilled query is to type on, not replace
	f.entry.GrabFocus()
	f.entry.SetPosition(-1)
}

func (f *face) hide() {
	setClass(f.win, "nz-open", false)
	f.win.SetVisible(false)
}

func (f *face) toggle(q, focused string) {
	if f.win.IsVisible() {
		f.trail.GaveUp()
		f.hide()
		return
	}
	f.show(q, focused)
}

// serveFace answers the bar's toggle requests; GTK is only touched from its
// own thread, so each request is handed over with IdleAdd.
func serveFace(f *face) {
	ln, err := server.ListenFace()
	if err != nil {
		fmt.Fprintln(os.Stderr, "nzlauncher-gtk:", err)
		return
	}
	for {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		go func() {
			defer conn.Close()
			var req server.Request
			if err := json.NewDecoder(conn).Decode(&req); err != nil || req.Op != "toggle" {
				json.NewEncoder(conn).Encode(server.Response{Error: "want {\"op\":\"toggle\"}"})
				return
			}
			glib.IdleAdd(func() { f.toggle(req.Q, req.Focused) })
			json.NewEncoder(conn).Encode(server.Response{OK: true})
		}()
	}
}

func buildWindow(app *gtk.Application, mode string, resident bool, picked *string) *face {
	win := gtk.NewApplicationWindow(app)
	win.AddCSSClass("nz")
	win.SetDecorated(false)
	f := &face{win: win, css: gtk.NewCSSProvider()}

	if mode == "overlay" && layershell.IsSupported() {
		f.overlay = true
		w := &win.Window
		layershell.InitForWindow(w)
		layershell.SetNamespace(w, identity.Namespace)
		layershell.SetLayer(w, layershell.LayerShellLayerOverlay)
		layershell.SetKeyboardMode(w, layershell.LayerShellKeyboardModeExclusive)
	}
	gtk.StyleContextAddProviderForDisplay(gdk.DisplayGetDefault(), f.css, 800)

	// resident: hide instead of closing, so the next show is instant
	f.dismiss = func() {
		if resident {
			f.hide()
			return
		}
		win.Close()
	}
	if resident {
		win.ConnectCloseRequest(func() bool {
			f.hide()
			return true
		})
	}
	f.run = func(cmd string) {
		if resident {
			f.hide()
			shell.LaunchAfterHide(cmd)
			return
		}
		*picked = cmd
		win.Close()
	}

	f.dress()
	// a theme being worked on shows as soon as one of its files is saved
	glib.TimeoutAdd(400, func() bool {
		if win.IsVisible() && f.stamp != themeStamp() {
			q, at := f.entry.Text(), f.focused
			f.dress()
			f.show(q, at)
		}
		return true
	})

	keys := gtk.NewEventControllerKey()
	// capture phase: the SearchEntry consumes Escape itself otherwise
	keys.SetPropagationPhase(gtk.PhaseCapture)
	keys.ConnectKeyPressed(func(keyval, _ uint, _ gdk.ModifierType) bool {
		step := 1
		if f.look.Columns > 0 {
			step = f.look.Columns
		}
		switch keyval {
		case gdk.KEY_Tab:
			return f.more()
		case gdk.KEY_Escape:
			if f.found != nil {
				return f.more()
			}
			f.trail.GaveUp()
			f.dismiss()
			return true
		case gdk.KEY_Down:
			f.move(step)
			return true
		case gdk.KEY_Up:
			f.move(-step)
			return true
		case gdk.KEY_Right, gdk.KEY_Left:
			if f.look.Columns == 0 {
				return false
			}
			if keyval == gdk.KEY_Left {
				f.move(-1)
			} else {
				f.move(1)
			}
			return true
		case gdk.KEY_BackSpace:
			if f.entry.Text() == "" && f.bell != nil {
				f.bell()
			}
		}
		return false
	})
	win.AddController(keys)
	return f
}

// execute runs the result at idx, or puts what it reopens with in the box.
func (f *face) execute(idx int) {
	if idx < 0 || idx >= len(f.actions) {
		f.dismiss()
		return
	}
	a := f.actions[idx]
	f.trail.Picked(a, f.entry.Text(), f.focused)
	if q, ok := a.Refill(); ok {
		f.entry.SetText(q)
		f.entry.SetPosition(-1)
		return
	}
	f.run(a.Cmd)
}

func (f *face) move(delta int) {
	idx := f.results.selected() + delta
	if idx < 0 || idx >= len(f.actions) {
		return
	}
	// focusing the entry again selects its text, so put the cursor back at
	// the end
	f.results.reveal(idx)
	f.entry.GrabFocus()
	f.entry.SetPosition(-1)
}

// refresh asks the engine and shows what it answers.
func (f *face) refresh() {
	f.asked = f.entry.Text()
	acts, err := server.Query(f.asked, f.focused)
	if err != nil {
		acts = nil
	}
	f.found = nil
	f.list(acts, 0)
}

// more switches between the results and what the selected one can do, false
// when that is nothing else.
func (f *face) more() bool {
	at := f.results.selected()
	switch {
	case f.found != nil:
		found := f.found
		f.found = nil
		f.list(found, f.from)
	case at >= 0 && at < len(f.actions) && len(f.actions[at].Actions) > 0:
		f.found, f.from = f.actions, at
		f.list(f.actions[at].Choices(), 1)
	default:
		return false
	}
	return true
}

// list shows acts with the one at chosen.
func (f *face) list(acts []action.Action, at int) {
	f.actions = acts
	f.results.clear()
	for i, a := range acts {
		f.results.add(f.row(i, a), "nz-"+kind(a))
	}
	setClass(f.win, "nz-more", f.found != nil)
	setClass(f.win, "nz-empty", f.entry.Text() == "")
	setClass(f.win, "nz-nothing", len(acts) == 0)
	f.count(len(acts))
	if len(acts) > 0 {
		f.results.choose(at)
	} else {
		f.selected()
	}
	if f.look.Fit {
		f.win.SetDefaultSize(f.look.Width, -1)
	}
}

// conversion is the row for an answer with two sides, one in each half.
func conversion(a action.Action) *gtk.Box {
	side := func(class, text string) *gtk.Label {
		l := gtk.NewLabel(text)
		l.AddCSSClass(class)
		l.SetHExpand(true)
		l.SetEllipsize(3) // PANGO_ELLIPSIZE_END
		return l
	}
	arrow := gtk.NewLabel("→")
	arrow.AddCSSClass("nz-arrow")
	sides := gtk.NewCenterBox()
	sides.SetStartWidget(side("nz-from", a.From))
	sides.SetCenterWidget(arrow)
	sides.SetEndWidget(side("nz-to", a.To))

	box := gtk.NewBox(gtk.OrientationVertical, 6)
	box.AddCSSClass("nz-convert")
	box.Append(sides)
	// the first side is on show already
	if note := a.Source(); note != "" {
		badge := gtk.NewLabel(note)
		badge.AddCSSClass("nz-badge")
		box.Append(badge)
	}
	return box
}

// previewPane shows an image or the start of a text file.
type previewPane struct {
	root    *gtk.Box
	picture *gtk.Picture
	text    *gtk.Label
	scroll  *gtk.ScrolledWindow
	frame   *gtk.ScrolledWindow // holds the picture without passing its size up
	path    string
}

const previewBytes = 4096

func newPreviewPane(width int) *previewPane {
	pv := &previewPane{root: gtk.NewBox(gtk.OrientationVertical, 0), picture: gtk.NewPicture(), text: gtk.NewLabel("")}
	pv.root.AddCSSClass("nz-preview")
	pv.root.SetSizeRequest(width, -1)
	pv.root.SetHExpand(false)
	pv.picture.SetContentFit(gtk.ContentFitContain)
	pv.picture.SetCanShrink(true)
	// a big image would otherwise ask for its full size and squeeze the list
	pv.frame = gtk.NewScrolledWindow()
	pv.frame.SetPolicy(gtk.PolicyNever, gtk.PolicyNever)
	pv.frame.SetPropagateNaturalWidth(false)
	pv.frame.SetPropagateNaturalHeight(false)
	pv.frame.SetVExpand(true)
	pv.frame.SetSizeRequest(width, -1)
	pv.frame.SetChild(pv.picture)
	pv.text.AddCSSClass("nz-preview-text")
	pv.text.SetXAlign(0)
	pv.text.SetYAlign(0)
	pv.text.SetWrap(true)
	pv.text.SetWrapMode(2) // PANGO_WRAP_WORD_CHAR: long lines break anywhere
	pv.text.SetMaxWidthChars(36)
	// text scrolls inside the pane; the pane itself never grows
	pv.scroll = gtk.NewScrolledWindow()
	pv.scroll.SetPolicy(gtk.PolicyNever, gtk.PolicyAutomatic)
	pv.scroll.SetVExpand(true)
	pv.scroll.SetPropagateNaturalWidth(false)
	pv.scroll.SetSizeRequest(width, -1)
	pv.scroll.SetChild(pv.text)
	pv.root.Append(pv.frame)
	pv.root.Append(pv.scroll)
	pv.root.SetVisible(false)
	return pv
}

func (pv *previewPane) show(path string) {
	if path == pv.path {
		return
	}
	pv.path = path
	if path == "" {
		pv.root.SetVisible(false)
		return
	}
	if isImage(path) {
		pv.picture.SetFilename(path)
		pv.frame.SetVisible(true)
		pv.scroll.SetVisible(false)
	} else {
		f, err := os.Open(path)
		if err != nil {
			pv.root.SetVisible(false)
			return
		}
		buf := make([]byte, previewBytes)
		n, _ := io.ReadFull(f, buf)
		f.Close()
		pv.text.SetText(strings.ToValidUTF8(string(buf[:n]), "?"))
		pv.scroll.SetVisible(true)
		pv.frame.SetVisible(false)
	}
	pv.root.SetVisible(true)
}

func isImage(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".png", ".jpg", ".jpeg", ".webp", ".gif", ".svg", ".bmp":
		return true
	}
	return false
}

// setupErrorSound turns GTK's own bell off unless "system" asks for it, and
// returns a player for a sound file.
func setupErrorSound(sound string) func() {
	gtk.SettingsGetDefault().SetObjectProperty("gtk-error-bell", sound == "system")
	if sound == "" || sound == "off" || sound == "system" {
		return nil
	}
	path := config.ExpandHome(sound)
	for _, player := range []string{"pw-play", "paplay", "canberra-gtk-play"} {
		if bin, err := exec.LookPath(player); err == nil {
			args := []string{path}
			if player == "canberra-gtk-play" {
				args = []string{"-f", path}
			}
			return func() {
				cmd := exec.Command(bin, args...)
				if cmd.Start() == nil {
					go cmd.Wait() // reap it
				}
			}
		}
	}
	return nil
}
