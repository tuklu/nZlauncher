package tui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/tuklu/nZlauncher/internal/action"
)

func opened(t *testing.T, theme string, actions int) *tuiModel {
	t.Helper()
	home := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", home)
	path := filepath.Join(home, "nzlauncher", "theme", "nz-tui.toml")
	os.MkdirAll(filepath.Dir(path), 0o755)
	os.WriteFile(path, []byte(theme), 0o644)
	look, err := loadTheme()
	if err != nil {
		t.Fatal(err)
	}
	m := &tuiModel{width: 80, height: 20, theme: look}
	for i := range actions {
		m.actions = append(m.actions, action.Action{Name: fmt.Sprintf("result number %d", i), Icon: "x", Group: "audio"})
	}
	m.actions[1] = action.Action{Name: "= 94 EUR", From: "100 USD", To: "94 EUR", Hint: "100 USD · today"}
	m.actions[2].Preview = path
	return m
}

// Whatever a theme does, the picture fits the terminal and the selected
// result is in it.
func TestEveryThemeFits(t *testing.T) {
	themes := map[string]string{
		"default":  ``,
		"bottom":   `search = "bottom"`,
		"framed":   "frame = \"double\"\ntitle = \" hi \"\nmargin = 3\nheader = \"\"\"\none\ntwo\"\"\"",
		"bare":     "box = \"none\"\nfooter = \"\"\nrow = \"{n}. {name}\"\nmargin = 0",
		"line":     "box = \"line\"\nspacing = 1\nbackground = \"#102030\"",
		"below":    "preview = \"bottom\"\nconvert = false",
		"left":     "preview = \"left\"\npreview_size = 60",
		"odd size": "preview_from = 1\npreview_size = 900\nmargin = -4\nspacing = -1",
		"broken {": "row = \"{name} {nothing} { {gap}{badge}\"",
	}
	down := map[string]tea.KeyType{"bottom": tea.KeyUp}
	for name, theme := range themes {
		for _, size := range [][2]int{{80, 20}, {120, 40}, {30, 9}, {40, 6}} {
			m := opened(t, theme, 30)
			m.Update(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
			key, ok := down[name]
			if !ok {
				key = tea.KeyDown
			}
			for i := range m.actions {
				lines := strings.Split(m.View(), "\n")
				if len(lines) > size[1] {
					t.Fatalf("%s %v: %d lines", name, size, len(lines))
				}
				for _, l := range lines {
					if lipgloss.Width(l) > size[0] {
						t.Fatalf("%s %v: a line of %d: %q", name, size, lipgloss.Width(l), l)
					}
				}
				want := "result num"
				if m.halves(m.actions[i]) {
					want = "94 "
				} else if !strings.Contains(theme, "900") {
					want = m.actions[i].Name
				}
				if size[0] > 40 && !strings.Contains(m.View(), want) {
					t.Fatalf("%s %v: %q is selected but not shown\n%s", name, size, want, m.View())
				}
				m.Update(tea.KeyMsg{Type: key})
			}
		}
	}
}

func TestKeysFromTheTheme(t *testing.T) {
	m := opened(t, "[keys]\ndown = [\"tab\"]", 5)
	m.Update(tea.KeyMsg{Type: tea.KeyTab})
	if m.cursor != 1 {
		t.Error("tab does not go down")
	}
	m.Update(tea.KeyMsg{Type: tea.KeyUp})
	if m.cursor != 0 {
		t.Error("keys the theme leaves out stopped working")
	}
	for range 20 {
		m := opened(t, "[keys]\npage_down = [\"ctrl+u\"]", 5)
		if m.Update(tea.KeyMsg{Type: tea.KeyCtrlU}); m.cursor == 0 {
			t.Fatal("ctrl+u still does what it does by default")
		}
	}
}

func TestWordsThatAreAlsoKeys(t *testing.T) {
	m := opened(t, "", 5)
	_, quit := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("esc")})
	if m.query != "esc" || quit != nil {
		t.Errorf("typed esc, the box has %q", m.query)
	}
}

func TestPickColorsFzfTakes(t *testing.T) {
	for in, want := range map[string]string{"#fff": "#ffffff", "": "-1", "4": "4", "#89b4fa": "#89b4fa", "red": "-1", "300": "-1"} {
		if got := fzfColor(in); got != want {
			t.Errorf("%q became %q, want %q", in, got, want)
		}
	}
}

func TestBrokenThemeSaysSo(t *testing.T) {
	home := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", home)
	path := filepath.Join(home, "nzlauncher", "theme", "nz-tui.toml")
	os.MkdirAll(filepath.Dir(path), 0o755)
	os.WriteFile(path, []byte("accent = "), 0o644)
	if theme, err := loadTheme(); err == nil || theme.Row == "" {
		t.Errorf("err %v, row %q", err, theme.Row)
	}
}

func TestMoreActions(t *testing.T) {
	m := opened(t, "", 5)
	m.actions[3].Cmd, m.actions[3].Actions = "main", []action.Extra{{Name: "Copy it", Cmd: "copy"}}
	press := func(k tea.KeyType) tea.Cmd { _, cmd := m.Update(tea.KeyMsg{Type: k}); return cmd }
	press(tea.KeyTab) // the first has nothing more
	for range 3 {
		press(tea.KeyDown)
	}
	if !strings.Contains(m.View(), "tab more") {
		t.Error("nothing says there is more")
	}
	press(tea.KeyTab)
	if view := m.View(); len(m.actions) != 2 || !strings.Contains(view, "Copy it") {
		t.Fatalf("tab shows %+v", m.actions)
	}
	if quit := press(tea.KeyEsc); quit != nil || len(m.actions) != 5 || m.cursor != 3 {
		t.Errorf("esc goes to %d of %d", m.cursor, len(m.actions))
	}
	press(tea.KeyTab)
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	if quit := press(tea.KeyEnter); quit == nil || m.picked != "copy" {
		t.Errorf("enter runs %q", m.picked)
	}
}
