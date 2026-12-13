package main

import (
	"fmt"
	"strings"

	"fbball_tui/espn"
)

func viewFreeAgents(m model) string {
	return render(m.league, "league", func(league espn.League) string {
		return render(m.freeAgents, "free agents", func(players []espn.PoolPlayer) string {
			return renderFreeAgents(players, fmt.Sprintf("%s%d", espn.SplitSeasonTotal, league.SeasonID))
		})
	})
}

// renderFreeAgents keeps ESPN's order, which is most owned first. seasonSplit
// is the StatSplit ID holding this season's actual totals.
func renderFreeAgents(players []espn.PoolPlayer, seasonSplit string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%-26s %-3s %-4s %6s %6s\n", "Player", "Pos", "Team", "Own", "Avg")
	for _, pp := range players {
		p := pp.Player
		avg := "-"
		for _, s := range p.Stats {
			if s.ID == seasonSplit {
				avg = fmt.Sprintf("%.1f", s.AppliedAverage)
				break
			}
		}
		own := fmt.Sprintf("%.1f%%", p.Ownership.PercentOwned)
		fmt.Fprintf(&b, "%-26s %-3s %-4s %6s %6s\n", p.FullName, espn.Positions[p.DefaultPositionID], espn.ProTeams[p.ProTeamID], own, avg)
	}
	return b.String()
}
