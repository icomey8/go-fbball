package main

import (
	"fmt"
	"slices"
	"strings"

	"fbball_tui/espn"
)

func viewMatchups(m model) string {
	return render(m.league, "league", func(league espn.League) string {
		return render(m.matchups, "matchups", func(matchups []espn.Matchup) string {
			return renderMatchups(matchups, league.Teams, m.client.Creds.SWID)
		})
	})
}

func renderMatchups(matchups []espn.Matchup, teams []espn.Team, mySWID string) string {
	names := map[int]string{}
	mine := map[int]bool{}
	for _, t := range teams {
		names[t.ID] = t.Name
		mine[t.ID] = slices.Contains(t.Owners, mySWID)
	}
	name := func(id int) string {
		if n, ok := names[id]; ok {
			return n
		}
		return fmt.Sprintf("Team %d", id)
	}

	var b strings.Builder
	for _, mu := range matchups {
		home, away := mu.Home, mu.Away
		marker := " "
		if mine[home.TeamID] || (away != nil && mine[away.TeamID]) {
			marker = ">"
		}
		if away == nil {
			fmt.Fprintf(&b, "%s %-26s %6.1f\n", marker, name(home.TeamID), home.TotalPointsLive)
			continue
		}
		fmt.Fprintf(&b, "%s %-26s %6.1f - %-6.1f %s\n",
			marker, name(home.TeamID), home.TotalPointsLive, away.TotalPointsLive, name(away.TeamID))
	}
	return b.String()
}
