package main

import (
	"fmt"
	"slices"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/tuklu/nZlauncher/internal/blocks"
	"github.com/tuklu/nZlauncher/internal/config"
)

// choice is one row of the setup: a block that is on or off, or one of the
// values of a setting.
type choice struct {
	section, name, about string
	setting              string // "" for a block
	value                string
	on, was              bool
}

type setupPicker struct {
	rows   []choice
	at     int
	height int
	save   bool
}

func setupChoices(settings config.Settings, hasGTK bool, themes []string) []choice {
	var rows []choice
	for _, b := range blocks.List() {
		if b.Builtin && b.Problem == nil && (!b.Yours || b.Off()) && !(b.System && b.Off()) {
			rows = append(rows, choice{section: "What it can be asked for", name: b.Name, about: b.About, on: !b.Off()})
		}
	}
	slices.SortStableFunc(rows, func(x, y choice) int { return strings.Compare(x.name, y.name) })
	one := func(section, setting, value, name, about, current string) {
		rows = append(rows, choice{section: section, setting: setting, value: value, name: name, about: about, on: value == current})
	}
	if hasGTK {
		one("Face", "interface", "tui", "tui", "in a terminal", settings.UI())
		one("Face", "interface", "gtk", "gtk", "a window of its own", settings.UI())
	}
	if len(themes) > 0 {
		one("Theme", "theme", "", "default", "the files in theme/, or the built-in look", settings.Theme)
		for _, t := range themes {
			one("Theme", "theme", t, t, "", settings.Theme)
		}
	}
	for i := range rows {
		rows[i].was = rows[i].on
	}
	return rows
}

func (p setupPicker) Init() tea.Cmd { return nil }

func (p setupPicker) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		p.height = msg.Height
	case tea.KeyMsg:
		switch msg.String() {
		case "up", "k":
			p.at = max(p.at-1, 0)
		case "down", "j":
			p.at = min(p.at+1, len(p.rows)-1)
		case " ", "x":
			p.rows = toggled(p.rows, p.at)
		case "enter":
			p.save = true
			return p, tea.Quit
		case "esc", "q", "ctrl+c":
			return p, tea.Quit
		}
	}
	return p, nil
}

// toggled switches a block, or picks one value of a setting over the others.
func toggled(rows []choice, at int) []choice {
	rows = slices.Clone(rows)
	if rows[at].setting == "" {
		rows[at].on = !rows[at].on
		return rows
	}
	for i := range rows {
		if rows[i].setting == rows[at].setting {
			rows[i].on = i == at
		}
	}
	return rows
}

func (p setupPicker) View() string {
	bold, dim := lipgloss.NewStyle().Bold(true), lipgloss.NewStyle().Faint(true)
	var lines []string
	cursor := 0
	for i, r := range p.rows {
		if i == 0 || r.section != p.rows[i-1].section {
			lines = append(lines, "", bold.Render(r.section))
		}
		mark, pointer := map[bool]string{true: "[x]", false: "[ ]"}[r.on], "  "
		if r.setting != "" {
			mark = map[bool]string{true: "(x)", false: "( )"}[r.on]
		}
		if i == p.at {
			pointer, cursor = "> ", len(lines)
		}
		lines = append(lines, fmt.Sprintf("%s%s %-12s %s", pointer, mark, r.name, dim.Render(r.about)))
	}
	// a short terminal scrolls with the cursor
	if room := p.height - 3; p.height > 0 && len(lines) > room {
		top := min(max(cursor-room/2, 0), len(lines)-max(room, 1))
		lines = lines[top : top+max(room, 1)]
	}
	return strings.Join(lines, "\n") + "\n\n" + dim.Render("space changes, enter saves, esc leaves it as it was") + "\n"
}

func pickSetup() error {
	settings, err := config.LoadSettings()
	if err != nil {
		return err
	}
	_, noGTK := gtkBinary()
	done, err := tea.NewProgram(setupPicker{rows: setupChoices(settings, noGTK == nil, config.Themes())}).Run()
	if err != nil {
		return err
	}
	picked := done.(setupPicker)
	if !picked.save {
		fmt.Println("nothing changed")
		return nil
	}
	return applySetup(picked.rows)
}

func applySetup(rows []choice) error {
	changed := false
	for _, r := range rows {
		if r.on == r.was || r.setting != "" && !r.on {
			continue
		}
		changed = true
		if r.setting != "" {
			if err := config.Set(r.setting, r.value); err != nil {
				return err
			}
			fmt.Printf("%s: %s\n", r.setting, r.name)
			continue
		}
		if err := blocks.Switch(r.name, r.on); err != nil {
			return err
		}
		fmt.Printf("%s: %s\n", r.name, map[bool]string{true: "on", false: "off"}[r.on])
	}
	if !changed {
		fmt.Println("nothing changed")
	}
	return nil
}
