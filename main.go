// Command fbball_tui is a terminal viewer for an ESPN fantasy basketball league.
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"slices"
	"strings"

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

// model is the standings page. Before the first standingsMsg arrives both
// teams and err are nil, and the page shows a loading line.
type model struct {
	client *espn.Client
	teams  []espn.Team // sorted by playoff seed
	err    error
}

type standingsMsg struct {
	teams []espn.Team
	err   error
}

func (m model) Init() tea.Cmd {
	return func() tea.Msg {
		teams, err := m.client.Standings(context.Background())
		return standingsMsg{teams, err}
	}
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case standingsMsg:
		m.teams, m.err = msg.teams, msg.err
		slices.SortFunc(m.teams, func(a, b espn.Team) int { return a.PlayoffSeed - b.PlayoffSeed })
	case tea.KeyPressMsg:
		switch msg.String() {
		case "q", "esc", "ctrl+c":
			return m, tea.Quit
		}
	}
	return m, nil
}

func (m model) View() tea.View {
	switch {
	case m.err != nil:
		return tea.NewView(fmt.Sprintf("Could not load standings:\n%v\n\nq quit\n", m.err))
	case m.teams == nil:
		return tea.NewView("Loading standings...\n")
	}
	return tea.NewView(renderStandings(m.teams, m.client.Creds.SWID) + "\nq quit\n")
}

// renderStandings draws one row per team in the order given and marks the
// row of the team that mySWID owns with ">".
func renderStandings(teams []espn.Team, mySWID string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "  %-4s %-26s %-7s %5s %8s %8s  %s\n", "Seed", "Team", "W-L-T", "GB", "PF", "PA", "Streak")
	for _, t := range teams {
		marker := " "
		if slices.Contains(t.Owners, mySWID) {
			marker = ">"
		}
		r := t.Record.Overall
		fmt.Fprintf(&b, "%s %-4d %-26s %-7s %5.1f %8.1f %8.1f  %s\n",
			marker, t.PlayoffSeed, t.Name,
			fmt.Sprintf("%d-%d-%d", r.Wins, r.Losses, r.Ties),
			r.GamesBack, r.PointsFor, r.PointsAgainst, streak(r))
	}
	return b.String()
}

// streak formats a streak as "W3", "L1", or "T2".
func streak(r espn.Record) string {
	if r.StreakLength == 0 || r.StreakType == "" {
		return "-"
	}
	return fmt.Sprintf("%s%d", r.StreakType[:1], r.StreakLength)
}
