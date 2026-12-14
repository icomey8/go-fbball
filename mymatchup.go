package main

import (
	"fmt"
	"strings"

	"fbball_tui/espn"
)

func viewMyMatchup(m model) string {
	return render(m.league, "league", func(league espn.League) string {
		return render(m.matchups, "matchups", func(matchups []espn.Matchup) string {
			return renderMyMatchup(matchups, league.Teams, myTeamID(league, m.client.Creds.SWID))
		})
	})
}

// renderMyMatchup draws my matchup with my side on the left: a score line,
// then both lineups side by side in slot order with each player's points
// for the week.
func renderMyMatchup(matchups []espn.Matchup, teams []espn.Team, myID int) string {
	for _, mu := range matchups {
		switch {
		case mu.Home.TeamID == myID:
			return renderHeadToHead(teams, mu.Home, mu.Away)
		case mu.Away != nil && mu.Away.TeamID == myID:
			return renderHeadToHead(teams, *mu.Away, &mu.Home)
		}
	}
	return "Your team has no matchup this week.\n"
}

func renderHeadToHead(teams []espn.Team, mine espn.MatchupSide, theirs *espn.MatchupSide) string {
	var b strings.Builder
	header := fmt.Sprintf("%-5s %s", "Slot", lineupCell("Player", "Week"))
	if theirs == nil {
		fmt.Fprintf(&b, "%s  %.1f  Bye this week\n\n%s\n", teamName(teams, mine.TeamID), mine.TotalPointsLive, header)
		for _, row := range lineupCells(mine) {
			fmt.Fprintln(&b, row)
		}
		return b.String()
	}

	fmt.Fprintf(&b, "%s  %.1f - %.1f  %s\n\n", teamName(teams, mine.TeamID), mine.TotalPointsLive, theirs.TotalPointsLive, teamName(teams, theirs.TeamID))
	fmt.Fprintf(&b, "%s │ %s\n", header, header)
	left, right := lineupCells(mine), lineupCells(*theirs)
	for i := range max(len(left), len(right)) {
		l, r := strings.Repeat(" ", len(header)), ""
		if i < len(left) {
			l = left[i]
		}
		if i < len(right) {
			r = right[i]
		}
		fmt.Fprintf(&b, "%s │ %s\n", l, r)
	}
	return b.String()
}

// lineupCells returns one cell per player in today's lineup, in slot order,
// with the player's points for the week, or "-" for a player who has not
// scored for this team this week.
func lineupCells(s espn.MatchupSide) []string {
	week := map[int]float64{}
	for _, e := range s.RosterForMatchupPeriod.Entries {
		week[e.PlayerID] = e.PlayerPoolEntry.AppliedStatTotal
	}
	var cells []string
	for _, e := range byLineupSlot(s.RosterForCurrentScoringPeriod.Entries) {
		pts := "-"
		if p, ok := week[e.PlayerID]; ok {
			pts = fmt.Sprintf("%.1f", p)
		}
		cells = append(cells, slotLabel(e.LineupSlotID)+" "+lineupCell(e.PlayerPoolEntry.Player.FullName, pts))
	}
	return cells
}

// lineupCell is a cell after its slot label. It truncates the player name so
// the two columns stay aligned and fit in 100 columns.
func lineupCell(player, pts string) string {
	return fmt.Sprintf("%-26.26s %6s", player, pts)
}
