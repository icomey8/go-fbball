package main

import (
	"fmt"
	"strings"

	"fbball_tui/espn"
)

func viewMyMatchup(m model) string {
	return render(m.league, "league", func(league espn.League) string {
		return render(m.matchups, "matchups", func(matchups []espn.Matchup) string {
			mode, hint := "today", "hold w: week"
			if m.showWeek {
				mode = "week"
			}
			if !m.keyReleases {
				hint = "w: toggle week"
			}
			return "Player points: " + mode + " · " + hint + "\n\n" + renderMyMatchup(matchups, league, myTeamID(league, m.client.Creds.SWID), m.showWeek)
		})
	})
}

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
	header := fmt.Sprintf("%-*s %s", slotWidth, "Slot", lineupCell("Player", column))
	myName := teamName(league.Teams, mine.TeamID)
	if theirs == nil {
		fmt.Fprintf(&b, "%s  Bye this week\n%s\n%s\n", myName, scoreLines(league.ScoringPeriodID, mine), header)
		for _, row := range lineupCells(mine, week) {
			fmt.Fprintln(&b, row)
		}
		return b.String()
	}

	fmt.Fprintf(&b, "%s  vs  %s\n%s\n", myName, teamName(league.Teams, theirs.TeamID), scoreLines(league.ScoringPeriodID, mine, *theirs))
	fmt.Fprintf(&b, "%s │ %s\n", header, header)
	left, right := lineupCells(mine, week), lineupCells(*theirs, week)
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

func scoreLines(today int, sides ...espn.MatchupSide) string {
	lines := []struct {
		label  string
		scores []string
	}{{label: "Week"}, {label: "Today"}}
	width := 0
	for _, s := range sides {
		for i, pts := range []float64{s.TotalPointsLive, s.PointsByScoringPeriod[today]} {
			score := fmt.Sprintf("%.1f", pts)
			lines[i].scores = append(lines[i].scores, score)
			width = max(width, len(score))
		}
	}
	var b strings.Builder
	for _, l := range lines {
		fmt.Fprintf(&b, "%-8s", l.label)
		for i, score := range l.scores {
			if i > 0 {
				b.WriteString(" - ")
			}
			fmt.Fprintf(&b, "%*s", width, score)
		}
		b.WriteString("\n")
	}
	return b.String()
}

// ESPN's RosterForMatchupPeriod holds only the players who scored in the
// matchup, so a player missing from it shows "-".
func lineupCells(s espn.MatchupSide, week bool) []string {
	scored := s.RosterForCurrentScoringPeriod.Entries
	if week {
		scored = s.RosterForMatchupPeriod.Entries
	}
	points := map[int]float64{}
	for _, e := range scored {
		points[e.PlayerID] = e.PlayerPoolEntry.AppliedStatTotal
	}
	var cells []string
	for _, e := range byLineupSlot(s.RosterForCurrentScoringPeriod.Entries) {
		pts := "-"
		if p, ok := points[e.PlayerID]; ok {
			pts = fmt.Sprintf("%.1f", p)
		}
		cells = append(cells, slotLabel(espn.LineupSlots[e.LineupSlotID], slotWidth)+" "+lineupCell(e.PlayerPoolEntry.Player.FullName, pts))
	}
	return cells
}

func lineupCell(player, pts string) string {
	return fmt.Sprintf("%-*.*s %*s", nameWidth, nameWidth, player, pointsWidth, pts)
}

// The two lineups share appWidth, with " │ " between them.
const (
	slotWidth   = len("SG/SF")
	pointsWidth = 7
	nameWidth   = (appWidth-3)/2 - slotWidth - 1 - 1 - pointsWidth
)
