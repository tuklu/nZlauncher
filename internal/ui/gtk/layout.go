package gtk

import (
	_ "embed"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/BurntSushi/toml"
	layershell "github.com/diamondburned/gotk4-layer-shell/pkg/gtk4layershell"
	"github.com/diamondburned/gotk4/pkg/gtk/v4"

	"github.com/tuklu/nZlauncher/internal/action"
	"github.com/tuklu/nZlauncher/internal/config"
)

// A theme is up to five files. The style and the numbers change how the
// built-in window looks; the .ui files, in GTK's own format, replace it, one
// for the window and one for each kind of row.
const (
	styleFile   = "nz-gtk.css"
	numbersFile = "nz-gtk.toml"
	windowFile  = "nz-gtk.ui"
	rowFile     = "nz-gtk-row.ui"
	convertFile = "nz-gtk-convert.ui"
)

//go:embed nz-gtk.toml
var defaultNumbers string

// look is nz-gtk.toml, which explains every key and holds the defaults.
type look struct {
	Width        int    `toml:"width"`
	Height       int    `toml:"height"`
	Fit          bool   `toml:"fit"`
	At           string `toml:"at"`
	Margin       int    `toml:"margin"`
	Columns      int    `toml:"columns"`
	IconSize     int    `toml:"icon_size"`
	PreviewWidth int    `toml:"preview_width"`
	Placeholder  string `toml:"placeholder"`
}

func loadLook() (look, error) {
	var l look
	toml.Decode(defaultNumbers, &l)
	_, err := toml.DecodeFile(config.ThemeFile(numbersFile), &l)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return l, fmt.Errorf("%s: %w", numbersFile, err)
	}
	return l, nil
}

func themeStamp() string {
	var b strings.Builder
	for _, name := range []string{styleFile, numbersFile, windowFile, rowFile, convertFile} {
		path := config.ThemeFile(name)
		if info, err := os.Stat(path); err == nil {
			fmt.Fprintf(&b, "%s:%d:%d;", path, info.ModTime().UnixNano(), info.Size())
		}
	}
	return b.String()
}

// layout is the parts of the window the face works with. A theme's window
// has to have the entry and the results; the rest are nil when it leaves
// them out.
type layout struct {
	look    look
	entry   entry
	results results
	pv      *previewPane
	parts   *gtk.Builder // the theme's window, nil for the built-in one
	rowUI   string
	bothUI  string
}

type entry interface {
	gtk.Widgetter
	Text() string
	SetText(string)
	SetPosition(int)
	GrabFocus() bool
}

// dress reads the theme and builds the window's content from it.
func (f *face) dress() {
	f.stamp = themeStamp()
	if path := config.ThemeFile(styleFile); exists(path) {
		f.css.LoadFromPath(path)
	} else {
		f.css.LoadFromString(defaultGTKCSS)
	}
	numbers, problem := loadLook()
	f.layout = layout{look: numbers}
	var content gtk.Widgetter
	if text, ok := themeUI(windowFile); ok {
		var err error
		if content, err = f.themed(text); err != nil {
			problem = fmt.Errorf("%s: %w", windowFile, err)
		}
	}
	if content == nil {
		content = f.builtin()
	}
	var err error
	if f.rowUI, err = rowTemplate(rowFile); err != nil {
		problem = err
	}
	if f.bothUI, err = rowTemplate(convertFile); err != nil {
		problem = err
	}
	if problem != nil {
		// said where it is seen: the theme is being worked on
		fmt.Fprintln(os.Stderr, "nzlauncher-gtk:", problem)
		f.look.Placeholder = strings.ReplaceAll(problem.Error(), "\n", " ")
	}
	f.entry.(interface{ SetObjectProperty(string, any) }).SetObjectProperty("placeholder-text", f.look.Placeholder)
	f.results.columns(f.look.Columns)
	f.results.onChoice(f.selected)
	f.results.onRun(f.execute)
	onEntry(f.entry, func() {
		f.trail.Typed(f.entry.Text())
		f.refresh()
	}, func() {
		// a search box reports typing a moment later, Enter comes at once
		if f.entry.Text() != f.asked {
			f.refresh()
		}
		f.execute(max(f.results.selected(), 0))
	})
	f.win.SetChild(content)
	f.place()
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// themeUI is a .ui file of the theme. {theme} in it is the theme's folder,
// for pictures.
func themeUI(name string) (string, bool) {
	path := config.ThemeFile(name)
	text, err := os.ReadFile(path)
	if err != nil {
		return "", false
	}
	return strings.ReplaceAll(string(text), "{theme}", filepath.Dir(path)), true
}

func rowTemplate(name string) (string, error) {
	text, ok := themeUI(name)
	if !ok {
		return "", nil
	}
	b := gtk.NewBuilder()
	if err := b.AddFromString(text); err != nil {
		return "", fmt.Errorf("%s: %w", name, err)
	}
	if part[gtk.Widgetter](b, "row") == nil {
		return "", fmt.Errorf("%s: nothing in it has the id row", name)
	}
	return text, nil
}

// part is the object of a .ui file with this id, nil when there is none or it
// is something else.
func part[T any](b *gtk.Builder, id string) (none T) {
	if b == nil {
		return none
	}
	o := b.GetObject(id)
	if o == nil {
		return none
	}
	w, _ := o.Cast().(T)
	return w
}

func (f *face) themed(text string) (gtk.Widgetter, error) {
	b := gtk.NewBuilder()
	if err := b.AddFromString(text); err != nil {
		return nil, err
	}
	content := part[gtk.Widgetter](b, "window")
	if content == nil {
		return nil, errors.New("nothing in it has the id window")
	}
	switch e := part[gtk.Widgetter](b, "entry").(type) {
	case *gtk.SearchEntry:
		f.entry = e
	case *gtk.Entry:
		f.entry = e
	case *gtk.Text:
		f.entry = e
	default:
		return nil, errors.New("it needs a GtkSearchEntry, GtkEntry or GtkText with the id entry")
	}
	switch r := part[gtk.Widgetter](b, "results").(type) {
	case *gtk.ListBox:
		f.results = &list{box: r}
		f.look.Columns = 0
	case *gtk.FlowBox:
		f.results = &grid{box: r}
		f.look.Columns = max(f.look.Columns, 1)
	default:
		return nil, errors.New("it needs a GtkListBox or GtkFlowBox with the id results")
	}
	gtk.BaseWidget(f.entry).AddCSSClass("nz-entry")
	gtk.BaseWidget(part[gtk.Widgetter](b, "results")).AddCSSClass("nz-list")
	f.parts = b
	if room := part[*gtk.Box](b, "preview"); room != nil {
		f.pv = newPreviewPane(f.look.PreviewWidth)
		room.Append(f.pv.root)
	}
	return content, nil
}

// builtin is the window without a nz-gtk.ui: the entry over the results, and
// the preview beside them.
func (f *face) builtin() gtk.Widgetter {
	e := gtk.NewSearchEntry()
	e.AddCSSClass("nz-entry")
	f.entry = e

	scroll := gtk.NewScrolledWindow()
	scroll.SetVExpand(true)
	scroll.SetHExpand(true)
	scroll.SetPolicy(gtk.PolicyNever, gtk.PolicyAutomatic)
	if f.look.Columns > 0 {
		box := gtk.NewFlowBox()
		box.AddCSSClass("nz-list")
		box.SetVAlign(gtk.AlignStart)
		box.SetHomogeneous(true)
		scroll.SetChild(box)
		f.results = &grid{box: box}
	} else {
		box := gtk.NewListBox()
		box.AddCSSClass("nz-list")
		scroll.SetChild(box)
		f.results = &list{box: box}
	}
	if f.look.Fit {
		scroll.SetPropagateNaturalHeight(true)
		scroll.SetMaxContentHeight(f.look.Height)
	}

	// beside the list: the selected result's image or text, when it has one
	f.pv = newPreviewPane(f.look.PreviewWidth)
	body := gtk.NewBox(gtk.OrientationHorizontal, 0)
	body.SetVExpand(true)
	body.Append(scroll)
	body.Append(f.pv.root)

	box := gtk.NewBox(gtk.OrientationVertical, 0)
	box.Append(e)
	box.Append(body)
	return box
}

// place gives the window its size, and as an overlay its place.
func (f *face) place() {
	l := f.look
	height := l.Height
	if l.Fit {
		height = -1
	}
	if !f.overlay {
		if l.Width == 0 && l.Height == 0 {
			f.win.Fullscreen()
			return
		}
		f.win.Unfullscreen()
		f.win.SetDefaultSize(max(l.Width, 1), height)
		return
	}
	w := &f.win.Window
	f.win.SetDefaultSize(max(l.Width, 1), max(height, -1))
	for edge, name := range map[layershell.Edge]string{
		layershell.LayerShellEdgeTop: "top", layershell.LayerShellEdgeBottom: "bottom",
		layershell.LayerShellEdgeLeft: "left", layershell.LayerShellEdgeRight: "right",
	} {
		across := name == "left" || name == "right"
		stretched := across && l.Width == 0 || !across && l.Height == 0 && !l.Fit
		on := strings.Contains(l.At, name) || stretched
		layershell.SetAnchor(w, edge, on)
		layershell.SetMargin(w, edge, l.Margin)
	}
}

// ---- rows ------------------------------------------------------------------

var notInClass = regexp.MustCompile(`[^a-z0-9]+`)

// kind is what a result is, for the style: the class nz-<kind>.
func kind(a action.Action) string {
	if a.From != "" {
		return "conversion"
	}
	return strings.Trim(notInClass.ReplaceAllString(strings.ToLower(a.Group), "-"), "-")
}

func setClass(w interface {
	AddCSSClass(string)
	RemoveCSSClass(string)
}, class string, on bool) {
	if on {
		w.AddCSSClass(class)
	} else {
		w.RemoveCSSClass(class)
	}
}

func (f *face) row(i int, a action.Action) gtk.Widgetter {
	text := f.rowUI
	if a.From != "" {
		text = f.bothUI
	}
	if text != "" {
		b := gtk.NewBuilder()
		b.AddFromString(text)
		f.fill(b, "", a)
		label(b, "number", strconv.Itoa(i+1))
		return part[gtk.Widgetter](b, "row")
	}
	if a.From != "" && f.look.Columns == 0 {
		return conversion(a)
	}
	name := gtk.NewLabel(a.Name)
	name.AddCSSClass("nz-name")
	name.SetEllipsize(3) // PANGO_ELLIPSIZE_END
	if f.look.Columns > 0 {
		tile := gtk.NewBox(gtk.OrientationVertical, 8)
		tile.Append(f.icon(a))
		name.SetMaxWidthChars(1) // the tile gives the width
		name.SetHExpand(true)
		tile.Append(name)
		return tile
	}
	h := gtk.NewBox(gtk.OrientationHorizontal, 10)
	h.Append(f.icon(a))
	name.SetXAlign(0)
	name.SetHExpand(true)
	h.Append(name)

	badge := gtk.NewLabel(a.Badge())
	badge.AddCSSClass("nz-badge")
	// the name wins the space: a long hint gives way from its left
	badge.SetEllipsize(1) // PANGO_ELLIPSIZE_START
	badge.SetMaxWidthChars(32)
	h.Append(badge)
	return h
}

// icon is an app's own icon, or a glyph.
func (f *face) icon(a action.Action) gtk.Widgetter {
	if a.IconName != "" {
		img := gtk.NewImageFromIconName(a.IconName)
		img.SetPixelSize(f.look.IconSize)
		img.AddCSSClass("nz-icon")
		return img
	}
	glyph := gtk.NewLabel(a.Icon)
	glyph.SetWidthChars(2)
	glyph.AddCSSClass("nz-icon")
	glyph.AddCSSClass("nz-glyph")
	return glyph
}

// fill puts a result into the parts of a .ui file, which all may be missing.
func (f *face) fill(b *gtk.Builder, prefix string, a action.Action) {
	label(b, prefix+"name", a.Name)
	label(b, prefix+"badge", a.Badge())
	label(b, prefix+"group", a.Group)
	label(b, prefix+"from", a.From)
	label(b, prefix+"to", a.To)
	label(b, prefix+"source", a.Source())
	if room := part[*gtk.Box](b, prefix+"icon"); room != nil {
		for old := room.FirstChild(); old != nil; old = room.FirstChild() {
			room.Remove(old)
		}
		if a.Icon != "" || a.IconName != "" {
			room.Append(f.icon(a))
		}
	}
}

func label(b *gtk.Builder, id, text string) {
	if l := part[*gtk.Label](b, id); l != nil {
		l.SetText(text)
	}
}

func (f *face) count(n int) { label(f.parts, "count", strconv.Itoa(n)) }

// selected shows the selected result where the theme has a place for it, and
// gives the window its kind as a class: nz-on-audio.
func (f *face) selected() {
	var a action.Action
	if i := f.results.selected(); i >= 0 && i < len(f.actions) {
		a = f.actions[i]
	}
	for _, class := range f.win.CSSClasses() {
		if strings.HasPrefix(class, "nz-on-") {
			f.win.RemoveCSSClass(class)
		}
	}
	if k := kind(a); k != "" {
		f.win.AddCSSClass("nz-on-" + k)
	}
	if f.parts != nil {
		f.fill(f.parts, "selected_", a)
	}
	if f.pv != nil {
		f.pv.show(a.Preview)
	}
}

func onEntry(e entry, changed, run func()) {
	switch e := e.(type) {
	case *gtk.SearchEntry:
		e.ConnectSearchChanged(changed)
		e.ConnectActivate(run)
	case *gtk.Entry:
		e.ConnectChanged(changed)
		e.ConnectActivate(run)
	case *gtk.Text:
		e.ConnectChanged(changed)
		e.ConnectActivate(run)
	}
}

// ---- results as a list or a grid ---------------------------------------------

type results interface {
	clear()
	add(w gtk.Widgetter, class string)
	choose(i int)
	reveal(i int) // chooses it and brings it into view, which takes the focus
	selected() int
	columns(n int)
	onChoice(func())
	onRun(func(i int))
}

type list struct {
	box  *gtk.ListBox
	rows []*gtk.ListBoxRow
}

func (l *list) clear() {
	for _, r := range l.rows {
		l.box.Remove(r)
	}
	l.rows = nil
}

func (l *list) add(w gtk.Widgetter, class string) {
	row := gtk.NewListBoxRow()
	row.AddCSSClass(class)
	row.SetChild(w)
	l.box.Append(row)
	l.rows = append(l.rows, row)
}

func (l *list) choose(i int) { l.box.SelectRow(l.rows[i]) }

func (l *list) reveal(i int) {
	l.choose(i)
	l.rows[i].GrabFocus()
}

func (l *list) selected() int {
	if row := l.box.SelectedRow(); row != nil {
		return row.Index()
	}
	return -1
}

func (l *list) columns(int) { l.box.SetSelectionMode(gtk.SelectionSingle) }

func (l *list) onChoice(do func()) {
	l.box.ConnectRowSelected(func(*gtk.ListBoxRow) { do() })
}

func (l *list) onRun(do func(int)) {
	l.box.ConnectRowActivated(func(row *gtk.ListBoxRow) { do(row.Index()) })
}

type grid struct {
	box      *gtk.FlowBox
	children []*gtk.FlowBoxChild
}

func (g *grid) clear() {
	for _, c := range g.children {
		g.box.Remove(c)
	}
	g.children = nil
}

func (g *grid) add(w gtk.Widgetter, class string) {
	child := gtk.NewFlowBoxChild()
	child.AddCSSClass(class)
	child.SetChild(w)
	g.box.Insert(child, -1)
	g.children = append(g.children, child)
}

func (g *grid) choose(i int) { g.box.SelectChild(g.children[i]) }

func (g *grid) reveal(i int) {
	g.choose(i)
	g.children[i].GrabFocus()
}

func (g *grid) selected() int {
	if on := g.box.SelectedChildren(); len(on) > 0 {
		return on[0].Index()
	}
	return -1
}

func (g *grid) columns(n int) {
	g.box.SetSelectionMode(gtk.SelectionSingle)
	g.box.SetMinChildrenPerLine(uint(n))
	g.box.SetMaxChildrenPerLine(uint(n))
}

func (g *grid) onChoice(do func()) { g.box.ConnectSelectedChildrenChanged(do) }

func (g *grid) onRun(do func(int)) {
	g.box.ConnectChildActivated(func(c *gtk.FlowBoxChild) { do(c.Index()) })
}
