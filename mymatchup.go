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
	mine, theirs, ok := myMatchup(matchups, myID)
	if !ok {
		return "Your team has no matchup this week.\n"
	}
	return renderHeadToHead(league, mine, theirs, week)
}

// myMatchup is my side of this week's matchup and the opponent's, which is
// nil on a bye. ok is false when I have no matchup.
func myMatchup(matchups []espn.Matchup, myID int) (mine espn.MatchupSide, theirs *espn.MatchupSide, ok bool) {
	for _, mu := range matchups {
		switch {
		case mu.Home.TeamID == myID:
			return mu.Home, mu.Away, true
		case mu.Away != nil && mu.Away.TeamID == myID:
			return *mu.Away, &mu.Home, true
		}
	}
	return espn.MatchupSide{}, nil, false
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

const (
	slotWidth   = len("SG/SF")
	pointsWidth = 7
	nameWidth   = 28
)
