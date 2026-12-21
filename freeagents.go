package main

import (
	"fmt"
	"strings"

	"fbball_tui/espn"
)

// freeAgentLimit is how many free agents the page fetches: enough that a
// position filter still lists a full box.
const freeAgentLimit = 50

func viewFreeAgents(m model) string {
	return render(m.league, "league", func(league espn.League) string {
		return render(m.freeAgents, "free agents", func(players []espn.PoolPlayer) string {
			return renderFreeAgents(players, espn.SplitID(espn.SplitSeasonTotal, league.SeasonID))
		})
	})
}

func renderFreeAgents(players []espn.PoolPlayer, seasonSplit string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%-30s   %-3s   %-4s   %6s   %6s\n", "Player", "Pos", "Team", "Own", "Avg")
	for _, pp := range players {
		p := pp.Player
		avg := "-"
		if a, ok := p.Average(seasonSplit); ok {
			avg = oneDecimal(a)
		}
		own := fmt.Sprintf("%.1f%%", p.Ownership.PercentOwned)
		fmt.Fprintf(&b, "%-30s   %-3s   %-4s   %6s   %6s\n", p.FullName, espn.Positions[p.DefaultPositionID], espn.ProTeams[p.ProTeamID], own, avg)
	}
	return b.String()
}
