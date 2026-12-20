package main

import (
	"fmt"
	"math"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"fbball_tui/espn"
)

func viewMyMatchup(m model) string {
	return render(m.league, "league", func(league espn.League) string {
		return render(m.matchups, "matchups", func(matchups []espn.Matchup) string {
			mine, theirs, ok := myMatchup(matchups, myTeamID(league, m.client.Creds.SWID))
			if !ok {
				return "Your team has no matchup this week.\n"
			}
			return m.headToHead(league, mine, theirs)
		})
	})
}

// matchupHints is My Matchup's footer key: hold w for the week's points,
// or, in a terminal without key release events, press w to switch.
func matchupHints(m model) []keyHint {
	switch {
	case m.keyReleases:
		return []keyHint{{"hold w", "week"}}
	case m.showWeek:
		return []keyHint{{"w", "today"}}
	}
	return []keyHint{{"w", "week"}}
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

// matchupRow is one player of one side's lineup.
type matchupRow struct {
	slotID  int
	section section
	name    string
	status  string
	player  int
	proTeam int
	points  float64
	scored  bool
}

// matchupRows is a side's lineup in slot order with each player's points
// today or this week. A player has no points today until his game tips
// off. ESPN's RosterForMatchupPeriod holds only the players who scored in
// the matchup, so a player missing from it has no points this week.
func matchupRows(s espn.MatchupSide, scoringPeriod int, week bool) []matchupRow {
	weekPoints := map[int]float64{}
	for _, e := range s.RosterForMatchupPeriod.Entries {
		weekPoints[e.PlayerID] = e.PlayerPoolEntry.AppliedStatTotal
	}
	var rows []matchupRow
	for _, e := range byLineupSlot(s.RosterForCurrentScoringPeriod.Entries) {
		p := e.PlayerPoolEntry.Player
		r := matchupRow{slotID: e.LineupSlotID, name: p.FullName, status: p.InjuryLabel(), player: e.PlayerID, proTeam: p.ProTeamID}
		switch e.LineupSlotID {
		case espn.SlotBench:
			r.section = bench
		case espn.SlotIR:
			r.section = ir
		}
		if week {
			r.points, r.scored = weekPoints[e.PlayerID]
		} else {
			r.points, r.scored = p.GamePoints(scoringPeriod)
		}
		rows = append(rows, r)
	}
	return rows
}

// pairs lines up two lineups, both in slot order, slot by slot. Players in
// the same lineup slot pair in order, so the bench and IR pair by index,
// and a slot one side fills more often gets a blank on the other side.
func pairs(mine, theirs []matchupRow) [][2]*matchupRow {
	var out [][2]*matchupRow
	for i, j := 0, 0; i < len(mine) || j < len(theirs); {
		var slot int
		switch {
		case i == len(mine):
			slot = theirs[j].slotID
		case j == len(theirs):
			slot = mine[i].slotID
		default:
			slot = min(mine[i].slotID, theirs[j].slotID)
		}
		var p [2]*matchupRow
		if i < len(mine) && mine[i].slotID == slot {
			p[0] = &mine[i]
			i++
		}
		if j < len(theirs) && theirs[j].slotID == slot {
			p[1] = &theirs[j]
			j++
		}
		out = append(out, p)
	}
	return out
}

// A row is my half, the slot badge between two gaps, and their half. Each
// half is the name, the game tag, the injury status, and the points, which
// take the rest of the half so that they sit beside the badge.
const (
	badgeGap     = "  "
	centerWidth  = slotCellWidth + 2*len(badgeGap)
	myHalf       = (appWidth - centerWidth) / 2
	theirHalf    = appWidth - centerWidth - myHalf
	rowNameWidth = 22
	tagWidth     = len("2OT 10:48") + 2
	rowStatus    = len("SUSP")
)

var (
	accent      = lipgloss.NewStyle().Foreground(orange).Bold(true)
	theirAccent = lipgloss.NewStyle().Foreground(lipgloss.Color("#89B4FA")).Bold(true)
	liveClock   = lipgloss.NewStyle().Foreground(lipgloss.Color("#F9E2AF"))
	winner      = green.Bold(true)
)

func (m model) headToHead(league espn.League, mine espn.MatchupSide, theirs *espn.MatchupSide) string {
	today := league.ScoringPeriodID
	var b strings.Builder
	myScore, myToday := oneDecimal(mine.TotalPointsLive), oneDecimal(mine.PointsByScoringPeriod[today])+" today"
	b.WriteString(accent.Render(fmt.Sprintf("%-*s%s", myHalf-len(myScore), cut(teamName(league.Teams, mine.TeamID), myHalf-len(myScore)-1), myScore)))
	if theirs == nil {
		b.WriteString(strings.Repeat(" ", centerWidth) + faint.Render(fmt.Sprintf("%*s", theirHalf, "Bye this week")) + "\n")
		b.WriteString(faint.Render(fmt.Sprintf("%*s", myHalf, myToday)) + "\n")
	} else {
		theirScore, theirToday := oneDecimal(theirs.TotalPointsLive), "today "+oneDecimal(theirs.PointsByScoringPeriod[today])
		b.WriteString(strings.Repeat(" ", centerWidth) +
			theirAccent.Render(fmt.Sprintf("%s%*s", theirScore, theirHalf-len(theirScore), cut(teamName(league.Teams, theirs.TeamID), theirHalf-len(theirScore)-1))) + "\n")
		b.WriteString(faint.Render(fmt.Sprintf("%*s", myHalf, myToday)) + strings.Repeat(" ", centerWidth) + faint.Render(theirToday) + "\n")
		b.WriteString(tug(mine.TotalPointsLive, theirs.TotalPointsLive) + "\n")
	}

	myRows := matchupRows(mine, today, m.showWeek)
	var theirRows []matchupRow
	if theirs != nil {
		theirRows = matchupRows(*theirs, today, m.showWeek)
	}
	games := map[int]espn.Game{}
	for _, g := range m.games.val {
		for _, t := range g.Teams {
			games[t] = g
		}
	}
	tag := func(r *matchupRow, mirror bool) string {
		if r == nil {
			return ""
		}
		g, ok := games[r.proTeam]
		if !ok || r.section == ir {
			return ""
		}
		return gameTag(g, m.onCourt.val, r.player, mirror)
	}
	labels := map[section]string{bench: "Bench", ir: "Injured reserve"}
	current := starters
	for _, p := range pairs(myRows, theirRows) {
		row := p[0]
		if row == nil {
			row = p[1]
		}
		if row.section != current {
			current = row.section
			b.WriteString(faint.Render(lipgloss.PlaceHorizontal(appWidth, lipgloss.Center, "┄┄┄  "+labels[current]+"  ┄┄┄")) + "\n")
		}
		myPts, theirPts := pointCells(p[0], p[1])
		b.WriteString(half(p[0], tag(p[0], false), myPts, myHalf, false) + badgeGap + slotCell(espn.LineupSlots[row.slotID], m.badges) + badgeGap +
			half(p[1], tag(p[1], true), theirPts, theirHalf, true) + "\n")
	}
	return b.String()
}

// half is one side's part of a row, mirrored on their side so that the
// name is at the outer edge and the points are beside the badge.
func half(r *matchupRow, tag, pts string, width int, mirror bool) string {
	if r == nil {
		return strings.Repeat(" ", width)
	}
	align, inner := lipgloss.Left, lipgloss.Right
	if mirror {
		align, inner = lipgloss.Right, lipgloss.Left
	}
	nameStyle := lipgloss.NewStyle()
	switch {
	case r.section != starters:
		nameStyle = faint
	case r.status != "":
		nameStyle = red.Bold(true)
	}
	name := lipgloss.PlaceHorizontal(rowNameWidth, align, nameStyle.Render(shorten(r.name, rowNameWidth)))
	game := lipgloss.PlaceHorizontal(tagWidth, align, tag)
	status := lipgloss.PlaceHorizontal(rowStatus, align, statusStyle(r.status).Render(r.status))
	points := lipgloss.PlaceHorizontal(width-rowNameWidth-tagWidth-rowStatus-2, inner, pts)
	if mirror {
		return points + status + " " + game + " " + name
	}
	return name + " " + game + " " + status + points
}

// pointCells styles the points of a row's two players: the higher bold
// green and the lower faint. A player with no points shows a faint "-".
func pointCells(mine, theirs *matchupRow) (string, string) {
	text := func(r *matchupRow) string {
		switch {
		case r == nil:
			return ""
		case !r.scored:
			return faint.Render("-")
		}
		return oneDecimal(r.points)
	}
	if mine == nil || theirs == nil || !mine.scored || !theirs.scored || mine.points == theirs.points {
		return text(mine), text(theirs)
	}
	if mine.points > theirs.points {
		return winner.Render(text(mine)), faint.Render(text(theirs))
	}
	return faint.Render(text(mine)), winner.Render(text(theirs))
}

// gameTag is a player's game: the tip-off time before it, "Final" after
// it, and while it is live the period and clock beside a dot that is solid
// while he is on the floor and hollow while he sits. A player missing from
// the game's box score gets no dot.
func gameTag(g espn.Game, onCourt map[int]bool, player int, mirror bool) string {
	switch g.State {
	case espn.GamePre:
		return faint.Render(g.Start.Local().Format("3:04pm"))
	case espn.GameFinal:
		return faint.Render("Final")
	}
	when := periodName(g.Period) + " " + g.Clock
	switch {
	case g.Break && g.Period == 2:
		when = "Half"
	case g.Break:
		when = "End " + periodName(g.Period)
	}
	dot := " "
	if on, ok := onCourt[player]; ok {
		dot = faint.Render("○")
		if on {
			dot = green.Render("●")
		}
	}
	if mirror {
		return liveClock.Render(when) + " " + dot
	}
	return dot + " " + liveClock.Render(when)
}

// periodName is "Q1" to "Q4", then "OT", "2OT", and so on.
func periodName(period int) string {
	switch {
	case period <= 4:
		return fmt.Sprintf("Q%d", period)
	case period == 5:
		return "OT"
	}
	return fmt.Sprintf("%dOT", period-4)
}

// tug is a bar across the page split by each side's share of the week's
// points: mine in the accent, theirs in their color.
func tug(mine, theirs float64) string {
	share := 0.5
	if mine+theirs > 0 {
		share = max(0, min(1, mine/(mine+theirs)))
	}
	n := int(math.Round(share * float64(appWidth)))
	return accent.Render(strings.Repeat("━", n)) + theirAccent.Render(strings.Repeat("━", appWidth-n))
}

// cut shortens a team name to width cells.
func cut(name string, width int) string {
	return ansi.Truncate(name, width, "…")
}
