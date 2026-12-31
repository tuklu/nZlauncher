package tui

import (
	_ "embed"
	"errors"
	"io/fs"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/BurntSushi/toml"
	"github.com/charmbracelet/lipgloss"

	"github.com/tuklu/nZlauncher/internal/config"
)

//go:embed nz-tui.toml
var defaultTUITheme []byte

// tuiTheme is nz-tui.toml, which explains every key and holds the defaults.
type tuiTheme struct {
	Accent        string `toml:"accent"`
	Text          string `toml:"text"`
	Muted         string `toml:"muted"`
	Border        string `toml:"border"`
	Icon          string `toml:"icon"`
	Background    string `toml:"background"`
	SelectionFg   string `toml:"selection_fg"`
	SelectionBg   string `toml:"selection_bg"`
	SelectionBold bool   `toml:"selection_bold"`

	Box             string `toml:"box"`
	Search          string `toml:"search"`
	PromptIcon      string `toml:"prompt_icon"`
	PlaceholderText string `toml:"placeholder_text"`
	Cursor          string `toml:"cursor"`

	Frame  string `toml:"frame"`
	Title  string `toml:"title"`
	Margin int    `toml:"margin"`
	Header string `toml:"header"`

	Row     string `toml:"row"`
	Marker  string `toml:"marker"`
	Spacing int    `toml:"spacing"`
	Empty   string `toml:"empty"`
	Convert bool   `toml:"convert"`
	Footer  string `toml:"footer"`

	Preview     string `toml:"preview"`
	PreviewSize int    `toml:"preview_size"`
	PreviewFrom int    `toml:"preview_from"`

	Group map[string]struct {
		Color string `toml:"color"`
	} `toml:"group"`
	Keys  map[string][]string `toml:"keys"`
	bound map[string]string   // what each key does
}

// loadTheme is the built-in theme with the user's file over it. A broken file
// is reported and leaves the built-in one.
func loadTheme() (tuiTheme, error) {
	builtin := func() (t tuiTheme) {
		if err := toml.Unmarshal(defaultTUITheme, &t); err != nil {
			panic(err) // it is compiled in
		}
		return t
	}
	t := builtin()
	file, err := toml.DecodeFile(config.ThemeFile("nz-tui.toml"), &t)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		t = builtin()
		t.bind(func(string) bool { return false })
		return t, err
	}
	t.bind(func(what string) bool { return file.IsDefined("keys", what) })
	t.Margin, t.Spacing = max(t.Margin, 0), max(t.Spacing, 0)
	t.PreviewSize = min(max(t.PreviewSize, 20), 70)
	return t, nil
}

func (t tuiTheme) bottom() bool { return t.Search == "bottom" }

// bind sets what each key does. One the user's file gives a job loses the one
// it has by default.
func (t *tuiTheme) bind(own func(what string) bool) {
	t.bound = map[string]string{}
	for _, users := range []bool{false, true} {
		for _, what := range slices.Sorted(maps.Keys(t.Keys)) {
			if own(what) != users {
				continue
			}
			for _, key := range t.Keys[what] {
				t.bound[key] = what
			}
		}
	}
}

var borders = map[string]lipgloss.Border{
	"rounded": lipgloss.RoundedBorder(),
	"square":  lipgloss.NormalBorder(),
	"thick":   lipgloss.ThickBorder(),
	"double":  lipgloss.DoubleBorder(),
	"ascii":   lipgloss.ASCIIBorder(),
}

func color(c string) lipgloss.Style {
	if c == "" {
		return lipgloss.NewStyle()
	}
	return lipgloss.NewStyle().Foreground(lipgloss.Color(c))
}

func (t tuiTheme) selected() lipgloss.Style {
	s := color(t.SelectionFg).Bold(t.SelectionBold)
	if t.SelectionBg != "" {
		s = s.Background(lipgloss.Color(t.SelectionBg))
	}
	return s
}

var sixDigits = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

// fzfColor is a color the way fzf takes it, which refuses to start on others.
func fzfColor(c string) string {
	if len(c) == 4 && c[0] == '#' {
		c = string([]byte{'#', c[1], c[1], c[2], c[2], c[3], c[3]})
	}
	if n, err := strconv.Atoi(c); sixDigits.MatchString(c) || err == nil && n >= 0 && n < 256 {
		return c
	}
	return "-1"
}

// PickArgs makes fzf, which `nzlauncher pick` runs, look like the theme.
func PickArgs() []string {
	t, _ := loadTheme()
	layout := "reverse"
	if t.bottom() {
		layout = "default"
	}
	pointer := []rune(strings.TrimSpace(t.Marker) + " ")[0]
	return []string{"--layout", layout, "--pointer", string(pointer), "--color",
		"fg:" + fzfColor(t.Text) + ",bg:" + fzfColor(t.Background) + ",fg+:" + fzfColor(t.SelectionFg) + ",bg+:" + fzfColor(t.SelectionBg) +
			",hl:" + fzfColor(t.Accent) + ",hl+:" + fzfColor(t.SelectionFg) + ",prompt:" + fzfColor(t.Accent) + ",pointer:" + fzfColor(t.Accent) +
			",gutter:" + fzfColor(t.Background)}
}
