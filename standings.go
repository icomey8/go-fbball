package main

import (
	"fmt"
	"slices"
	"strings"

	"fbball_tui/espn"
)

// viewStandings is the body of the Standings tab.
func viewStandings(m model) string {
	return render(m.league, "standings", func(league espn.League) string {
		teams := slices.Clone(league.Teams)
		slices.SortFunc(teams, func(a, b espn.Team) int { return a.PlayoffSeed - b.PlayoffSeed })
		return renderStandings(teams, myTeamID(league, m.client.Creds.SWID))
	})
}

func myTeamID(league espn.League, swid string) int {
	for _, t := range league.Teams {
		if slices.Contains(t.Owners, swid) {
			return t.ID
		}
	}
	return 0
}

func renderStandings(teams []espn.Team, myID int) string {
	var b strings.Builder
	fmt.Fprintf(&b, "  %-4s   %-30s   %-7s   %5s   %8s   %8s   %s\n", "Seed", "Team", "W-L-T", "GB", "PF", "PA", "Streak")
	for _, t := range teams {
		marker := " "
		if t.ID == myID {
			marker = ">"
		}
		r := t.Record.Overall
		fmt.Fprintf(&b, "%s %-4d   %-30s   %-7s   %5.1f   %8.1f   %8.1f   %s\n",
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
