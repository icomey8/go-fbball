// Command fbball_tui is a terminal viewer for an ESPN fantasy basketball league.
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"slices"

	tea "charm.land/bubbletea/v2"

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
	standings result[[]espn.Team] // teams sorted by playoff seed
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
		switch msg.String() {
		case "q", "esc", "ctrl+c":
			return m, tea.Quit
		}
	}
	return m, nil
}

func (m model) View() tea.View {
	return tea.NewView(viewStandings(m) + "\nq quit\n")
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
