// Command fbball_tui is a terminal viewer for an ESPN fantasy basketball league.
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"slices"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"fbball_tui/espn"
)

func main() {
	season := flag.Int("season", 2027, "season id: the year the NBA season ends")
	flag.Parse()

	creds, err := espn.LoadCredentials()
	if err != nil {
		log.Fatal(err)
	}
	m := model{client: espn.NewClient(creds, *season)}
	if _, err := tea.NewProgram(m).Run(); err != nil {
		log.Fatal(err)
	}
}

// result is one dataset fetched from ESPN. The zero value means the fetch
// is still running. Once it finishes, done is true and either val or err
// is set. A fetch also sends its result back to Update as a message.
type result[T any] struct {
	val  T
	err  error
	done bool
}

type model struct {
	client    *espn.Client
	active    int                 // index into tabs of the tab on screen
	standings result[[]espn.Team] // teams sorted by playoff seed
}

// tab is one page of the app. view draws the page body below the tab bar.
type tab struct {
	title string
	view  func(m model) string
}

// tabs lists every page in tab bar order. Adding a page means adding a row.
var tabs = []tab{
	{"Standings", viewStandings},
	placeholder("Matchups"),
	placeholder("My Roster"),
	placeholder("Free Agents"),
	placeholder("Activity"),
}

// placeholder is a tab whose page is not built yet.
func placeholder(title string) tab {
	return tab{title, func(model) string { return title + ": coming soon.\n" }}
}

func (m model) Init() tea.Cmd {
	return func() tea.Msg {
		teams, err := m.client.Standings(context.Background())
		return result[[]espn.Team]{val: teams, err: err, done: true}
	}
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case result[[]espn.Team]:
		m.standings = msg
		slices.SortFunc(m.standings.val, func(a, b espn.Team) int { return a.PlayoffSeed - b.PlayoffSeed })
	case tea.KeyPressMsg:
		switch key := msg.String(); key {
		case "q", "esc", "ctrl+c":
			return m, tea.Quit
		case "tab":
			m.active = (m.active + 1) % len(tabs)
		case "shift+tab":
			m.active = (m.active - 1 + len(tabs)) % len(tabs)
		default:
			// "1" jumps to the first tab, "2" to the second, and so on.
			if n, err := strconv.Atoi(key); err == nil && n >= 1 && n <= len(tabs) {
				m.active = n - 1
			}
		}
	}
	return m, nil
}

var activeTabStyle = lipgloss.NewStyle().Reverse(true)

func (m model) View() tea.View {
	titles := make([]string, len(tabs))
	for i, t := range tabs {
		titles[i] = " " + t.title + " "
		if i == m.active {
			titles[i] = activeTabStyle.Render(titles[i])
		}
	}
	bar := strings.Join(titles, " ")
	help := fmt.Sprintf("tab/shift+tab switch · 1-%d jump · q quit", len(tabs))
	return tea.NewView(bar + "\n\n" + tabs[m.active].view(m) + "\n" + help + "\n")
}

// render shows a loading line until r is done, then the error if the fetch
// failed, and otherwise f applied to the data. what names the data, as in
// "Loading standings...".
func render[T any](r result[T], what string, f func(T) string) string {
	switch {
	case !r.done:
		return fmt.Sprintf("Loading %s...\n", what)
	case r.err != nil:
		return fmt.Sprintf("Could not load %s:\n%v\n", what, r.err)
	}
	return f(r.val)
}
