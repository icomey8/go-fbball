package main

import (
	"fmt"
	"strings"
	"time"

	"fbball_tui/espn"
)

// The Free Agents page fits a 30-line window: 8 lines of tab bar, headers,
// blank lines, help, and the newline after it, plus these rows.
const (
	freeAgentRows = 12
	activityRows  = 10
)

func viewFreeAgents(m model) string {
	return render(m.league, "league", func(league espn.League) string {
		freeAgents := render(m.freeAgents, "free agents", func(players []espn.PoolPlayer) string {
			return renderFreeAgents(players, espn.SplitID(espn.SplitSeasonTotal, league.SeasonID))
		})
		activity := render(m.activity, "recent activity", func(activity []espn.Activity) string {
			return render(m.players, "player names", func(names map[int]string) string {
				return renderActivity(activity, league.Teams, names)
			})
		})
		return freeAgents + "\nRecent activity\n" + activity
	})
}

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

// renderActivity shows one line per transaction leg, newest activity first,
// up to activityRows lines.
func renderActivity(activity []espn.Activity, teams []espn.Team, names map[int]string) string {
	var lines []string
	for _, a := range activity {
		date := time.UnixMilli(a.Date).Format("Jan 02")
		for _, msg := range a.Messages {
			name, ok := names[msg.TargetID]
			if !ok {
				name = "-"
			}
			team := teamAbbrev(teams, msg.TeamID())
			lines = append(lines, fmt.Sprintf("%-6s  %-4s  %-7s  %s\n", date, team, espn.ActivityTypes[msg.MessageTypeID], name))
		}
	}
	if len(lines) > activityRows {
		lines = lines[:activityRows]
	}
	return strings.Join(lines, "")
}

func teamAbbrev(teams []espn.Team, id int) string {
	for _, t := range teams {
		if t.ID == id {
			return t.Abbrev
		}
	}
	return fmt.Sprintf("T%d", id)
}
