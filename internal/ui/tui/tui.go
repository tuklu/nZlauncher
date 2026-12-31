// Package tui is the terminal face: bubbletea, engine called in-process
// on every keystroke.
package tui

import (
	"fmt"
	"os"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/tuklu/nZlauncher/internal/action"
	"github.com/tuklu/nZlauncher/internal/learn"
	"github.com/tuklu/nZlauncher/internal/server"
	"github.com/tuklu/nZlauncher/internal/shell"
)

// settledMsg redraws once the window size has held, see sizeSettled.
type settledMsg struct{}

// Look is driven by ~/.config/nzlauncher/theme/nz-tui.toml.
type tuiModel struct {
	query   string
	actions []action.Action
	// what the query found, while actions are what one of them can do
	results []action.Action
	from    int // the one
	cursor  int
	offset  int
	width   int
	height  int
	theme   tuiTheme
	problem string // what is wrong with the theme file, shown in the footer
	picked  string // command to run once the window is gone
	preview preview
	trail   learn.Trail
}

func Run(initial string) error {
	theme, err := loadTheme()
	m := &tuiModel{query: initial, width: 80, height: 16, theme: theme}
	if err != nil {
		m.problem = "nz-tui.toml: " + strings.ReplaceAll(err.Error(), "\n", " ")
	}
	m.refresh()
	program := tea.NewProgram(m, tea.WithAltScreen())
	redraw = func() { program.Send(settledMsg{}) }
	_, err = program.Run()
	fmt.Print(clearImage())
	if err != nil {
		return err
	}
	if m.picked != "" {
		return shell.LaunchAfterClose(m.picked)
	}
	return nil
}

func (m *tuiModel) refresh() {
	m.trail.Typed(m.query)
	acts, err := server.Query(m.query, os.Getenv("NZ_FOCUSED"))
	if err != nil {
		acts = nil
	}
	m.actions, m.results = acts, nil
	m.cursor = 0
	m.offset = 0
}

// more switches between the results and what the selected one can do.
func (m *tuiModel) more() {
	switch {
	case m.results != nil:
		m.actions, m.results, m.cursor = m.results, nil, m.from
	case m.cursor < len(m.actions) && len(m.actions[m.cursor].Actions) > 0:
		m.results, m.from = m.actions, m.cursor
		m.actions, m.cursor = m.actions[m.cursor].Choices(), 1
	default:
		return
	}
	m.offset = 0
	m.clamp()
}

func (m *tuiModel) Init() tea.Cmd { return nil }

func (m *tuiModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		lastResize = time.Now()
		m.clamp()
		// draw again once the size has settled, for the image
		return m, tea.Tick(settleFor, func(time.Time) tea.Msg { return settledMsg{} })

	case settledMsg:

	case tea.KeyMsg:
		return m.key(msg)
	}
	return m, nil
}

func (m *tuiModel) key(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	page := max(m.end()-m.offset-1, 1)
	step := 0
	does := m.theme.bound[msg.String()]
	if msg.Type == tea.KeyRunes && len(msg.Runes) > 1 {
		does = "" // typed fast: "up" as one message is the word, not the key
	}
	switch does {
	case "more":
		m.more()
	case "close":
		if m.results != nil {
			m.more()
			return m, nil
		}
		m.trail.GaveUp()
		return m, tea.Quit
	case "run":
		if m.cursor < len(m.actions) {
			a := m.actions[m.cursor]
			m.trail.Picked(a, m.query, os.Getenv("NZ_FOCUSED"))
			if q, ok := a.Refill(); ok {
				m.ask(q)
				return m, nil
			}
			m.picked = a.Cmd
		}
		return m, tea.Quit
	case "up":
		step = -1
	case "down":
		step = 1
	case "page_up":
		step = -page
	case "page_down":
		step = page
	case "clear":
		m.ask("")
	case "delete_word":
		words := strings.TrimRight(m.query, " ")
		m.ask(words[:strings.LastIndexByte(words, ' ')+1])
	default:
		switch msg.Type {
		case tea.KeyBackspace:
			if r := []rune(m.query); len(r) > 0 {
				m.ask(string(r[:len(r)-1]))
			}
		case tea.KeySpace:
			m.ask(m.query + " ")
		case tea.KeyRunes:
			m.ask(m.query + string(msg.Runes))
		}
	}
	if m.theme.bottom() {
		step = -step // the first result is the lowest
	}
	m.cursor = max(min(m.cursor+step, len(m.actions)-1), 0)
	m.clamp()
	return m, nil
}

func (m *tuiModel) ask(q string) {
	m.query = q
	m.refresh()
}
