package main

import (
	"fmt"
	"slices"
	"strings"

	"charm.land/lipgloss/v2"

	"fbball_tui/espn"
)

// The League box is three borders, two margins per panel, and the two
// panels: this week's matchups on the left and the standings on the right.
const (
	matchupsWidth  = 33
	standingsWidth = appWidth - 3 - 4*len(margin) - matchupsWidth

	mineMark      = "▸ "
	markWidth     = 2
	scoreWidth    = 7
	matchupName   = matchupsWidth - markWidth - scoreWidth - 1
	seedWidth     = 2
	recordWidth   = 7
	gbWidth       = 4
	pointsWidth   = 7
	streakWidth   = 4
	columnGap     = "  "
	standingsName = standingsWidth - markWidth - seedWidth - recordWidth - gbWidth - 2*pointsWidth - streakWidth - 6*len(columnGap)
)

// viewLeague is the body of the League tab.
func viewLeague(m model) string {
	return render(m.league, "league", func(league espn.League) string {
		myID := myTeamID(league, m.client.Creds.SWID)
		matchups := strings.Split(strings.TrimSuffix(render(m.matchups, "matchups", func(matchups []espn.Matchup) string {
			return strings.Join(matchupLines(matchups, league.Teams, myID), "\n")
		}), "\n"), "\n")
		teams := slices.Clone(league.Teams)
		slices.SortFunc(teams, func(a, b espn.Team) int { return a.PlayoffSeed - b.PlayoffSeed })
		return panels("Matchups", matchupsWidth, matchups, "Standings", standingsWidth, standingsLines(teams, myID, league.Settings.ScheduleSettings.PlayoffTeamCount))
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

func teamName(teams []espn.Team, id int) string {
	for _, t := range teams {
		if t.ID == id {
			return t.Name
		}
	}
	return fmt.Sprintf("Team %d", id)
}

// matchupLines is each matchup as two rows, home over away, with a blank
// row between matchups. The leader's score is green, my team is orange,
// and a team on bye has a faint "bye" under it.
func matchupLines(matchups []espn.Matchup, teams []espn.Team, myID int) []string {
	row := func(s espn.MatchupSide, lead bool) string {
		mark, name := "  ", lipgloss.NewStyle()
		if s.TeamID == myID {
			mark, name = accent.Render(mineMark), accent
		}
		score := lipgloss.NewStyle()
		if lead {
			score = winner
		}
		return mark + padRight(name, cut(teamName(teams, s.TeamID), matchupName), matchupName) + " " +
			score.Render(fmt.Sprintf("%*.1f", scoreWidth, s.TotalPointsLive))
	}
	var lines []string
	for i, mu := range matchups {
		if i > 0 {
			lines = append(lines, "")
		}
		if mu.Away == nil {
			lines = append(lines, row(mu.Home, false), faint.Render("  bye"))
			continue
		}
		home, away := mu.Home.TotalPointsLive, mu.Away.TotalPointsLive
		lines = append(lines, row(mu.Home, home > away), row(*mu.Away, away > home))
	}
	return lines
}

// standingsLines is a faint header, then one row per team in the order
// given, with my team orange, the streak green or red, and a faint line
// under the last team in the playoffs.
func standingsLines(teams []espn.Team, myID, playoffTeams int) []string {
	cols := func(seed, name, record, gb, pf, pa, streak string) string {
		return strings.Join([]string{seed, name, record, gb, pf, pa, streak}, columnGap)
	}
	lines := []string{faint.Render(strings.Repeat(" ", markWidth) + cols(
		fmt.Sprintf("%*s", seedWidth, "#"), fmt.Sprintf("%-*s", standingsName, "Team"), fmt.Sprintf("%-*s", recordWidth, "W-L-T"),
		fmt.Sprintf("%*s", gbWidth, "GB"), fmt.Sprintf("%*s", pointsWidth, "PF"), fmt.Sprintf("%*s", pointsWidth, "PA"), "Strk"))}
	for i, t := range teams {
		if i == playoffTeams && i > 0 {
			label := " playoff line "
			lines = append(lines, faint.Render(strings.Repeat("┄", markWidth+seedWidth+len(columnGap))+label+strings.Repeat("┄", standingsWidth-markWidth-seedWidth-len(columnGap)-len(label))))
		}
		mark, name := "  ", lipgloss.NewStyle()
		if t.ID == myID {
			mark, name = accent.Render(mineMark), accent
		}
		r := t.Record.Overall
		gb := "-"
		if r.GamesBack > 0 {
			gb = fmt.Sprintf("%.1f", r.GamesBack)
		}
		lines = append(lines, mark+cols(
			faint.Render(fmt.Sprintf("%*d", seedWidth, t.PlayoffSeed)),
			padRight(name, cut(t.Name, standingsName), standingsName),
			fmt.Sprintf("%-*s", recordWidth, fmt.Sprintf("%d-%d-%d", r.Wins, r.Losses, r.Ties)),
			fmt.Sprintf("%*s", gbWidth, gb),
			fmt.Sprintf("%*.1f", pointsWidth, r.PointsFor),
			faint.Render(fmt.Sprintf("%*.1f", pointsWidth, r.PointsAgainst)),
			streakStyle(r).Render(streak(r))))
	}
	return lines
}

// streak formats a streak as "W3", "L1", or "T2".
func streak(r espn.Record) string {
	if r.StreakLength == 0 || r.StreakType == "" {
		return "-"
	}
	return fmt.Sprintf("%s%d", r.StreakType[:1], r.StreakLength)
}

func streakStyle(r espn.Record) lipgloss.Style {
	switch streak(r)[:1] {
	case "W":
		return green
	case "L":
		return red
	}
	return faint
}

// panels draws two titled panels side by side in one rounded box, with a
// blank row above and below the taller panel's lines. A line wider than its
// panel, such as a long error, is cut with "…".
func panels(leftTitle string, leftWidth int, left []string, rightTitle string, rightWidth int, right []string) string {
	border := faint.Render("│")
	n := max(len(left), len(right))
	var b strings.Builder
	b.WriteString(faint.Render("╭") + title(leftTitle, span(leftWidth)) + faint.Render("┬") + title(rightTitle, span(rightWidth)) + faint.Render("╮") + "\n")
	for i := -1; i <= n; i++ {
		l, r := "", ""
		if i >= 0 && i < len(left) {
			l = left[i]
		}
		if i >= 0 && i < len(right) {
			r = right[i]
		}
		b.WriteString(border + margin + lipgloss.PlaceHorizontal(leftWidth, lipgloss.Left, cut(l, leftWidth)) + margin +
			border + margin + lipgloss.PlaceHorizontal(rightWidth, lipgloss.Left, cut(r, rightWidth)) + margin + border + "\n")
	}
	b.WriteString(faint.Render("╰"+strings.Repeat("─", span(leftWidth))+"┴"+strings.Repeat("─", span(rightWidth))+"╯") + "\n")
	return b.String()
}
