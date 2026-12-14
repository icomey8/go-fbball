package main

import (
	"fmt"
	"strings"

	"fbball_tui/espn"
)

func viewMatchups(m model) string {
	return render(m.league, "league", func(league espn.League) string {
		return render(m.matchups, "matchups", func(matchups []espn.Matchup) string {
			return renderMatchups(matchups, league.Teams, myTeamID(league, m.client.Creds.SWID))
		})
	})
}

func teamName(teams []espn.Team, id int) string {
	for _, t := range teams {
		if t.ID == id {
			return t.Name
		}
	}
	return fmt.Sprintf("Team %d", id)
}

func renderMatchups(matchups []espn.Matchup, teams []espn.Team, myID int) string {
	name := func(id int) string { return teamName(teams, id) }
	var b strings.Builder
	for _, mu := range matchups {
		home, away := mu.Home, mu.Away
		marker := " "
		if home.TeamID == myID || (away != nil && away.TeamID == myID) {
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
