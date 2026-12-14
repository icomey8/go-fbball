package main

import (
	"fmt"
	"strings"

	"fbball_tui/espn"
)

func viewMyMatchup(m model) string {
	return render(m.league, "league", func(league espn.League) string {
		return render(m.matchups, "matchups", func(matchups []espn.Matchup) string {
			mode, hint := "Today", "hold w: week score"
			if m.showWeek {
				mode = "This week"
			}
			if !m.keyReleases {
				hint = "w: toggle week"
			}
			return mode + " · " + hint + "\n\n" + renderMyMatchup(matchups, league, myTeamID(league, m.client.Creds.SWID), m.showWeek)
		})
	})
}

// renderMyMatchup draws my matchup with my side on the left: a score line,
// then both lineups side by side in slot order with each player's points.
// The scores are today's, or the week's so far when week is set.
func renderMyMatchup(matchups []espn.Matchup, league espn.League, myID int, week bool) string {
	for _, mu := range matchups {
		switch {
		case mu.Home.TeamID == myID:
			return renderHeadToHead(league, mu.Home, mu.Away, week)
		case mu.Away != nil && mu.Away.TeamID == myID:
			return renderHeadToHead(league, *mu.Away, &mu.Home, week)
		}
	}
	return "Your team has no matchup this week.\n"
}

func renderHeadToHead(league espn.League, mine espn.MatchupSide, theirs *espn.MatchupSide, week bool) string {
	var b strings.Builder
	column := "Today"
	if week {
		column = "Week"
	}
	header := fmt.Sprintf("%-5s %s", "Slot", lineupCell("Player", column))
	myTotal, myPoints := sidePoints(mine, league.ScoringPeriodID, week)
	if theirs == nil {
		fmt.Fprintf(&b, "%s  %.1f  Bye this week\n\n%s\n", teamName(league.Teams, mine.TeamID), myTotal, header)
		for _, row := range lineupCells(mine, myPoints) {
			fmt.Fprintln(&b, row)
		}
		return b.String()
	}

	theirTotal, theirPoints := sidePoints(*theirs, league.ScoringPeriodID, week)
	fmt.Fprintf(&b, "%s  %.1f - %.1f  %s\n\n", teamName(league.Teams, mine.TeamID), myTotal, theirTotal, teamName(league.Teams, theirs.TeamID))
	fmt.Fprintf(&b, "%s │ %s\n", header, header)
	left, right := lineupCells(mine, myPoints), lineupCells(*theirs, theirPoints)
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

// sidePoints returns a side's total and each player's points by player id,
// for the day today or, when week is set, for the matchup week so far.
// Today's roster holds every player on the team; the week's holds only the
// players who scored for it.
func sidePoints(s espn.MatchupSide, today int, week bool) (float64, map[int]float64) {
	total, entries := s.PointsByScoringPeriod[today], s.RosterForCurrentScoringPeriod.Entries
	if week {
		total, entries = s.TotalPointsLive, s.RosterForMatchupPeriod.Entries
	}
	points := map[int]float64{}
	for _, e := range entries {
		points[e.PlayerID] = e.PlayerPoolEntry.AppliedStatTotal
	}
	return total, points
}

// lineupCells returns one cell per player in today's lineup, in slot order,
// with the player's points, or "-" for a player missing from points.
func lineupCells(s espn.MatchupSide, points map[int]float64) []string {
	var cells []string
	for _, e := range byLineupSlot(s.RosterForCurrentScoringPeriod.Entries) {
		pts := "-"
		if p, ok := points[e.PlayerID]; ok {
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
