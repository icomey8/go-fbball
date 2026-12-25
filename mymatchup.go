package main

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"sync"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"fbball_tui/espn"
)

// dayScores is what My Matchup shows for a day other than today: that
// day's lineups and NBA games.
type dayScores struct {
	day      int
	matchups []espn.Matchup
	games    []espn.Game
}

// viewMyMatchup is the score header, which is always live, above the
// lineups of the day shown.
func viewMyMatchup(m model) string {
	return render(m.league, "league", func(league espn.League) string {
		return render(m.matchups, "matchups", func(matchups []espn.Matchup) string {
			myID := myTeamID(league, m.client.Creds.SWID)
			mine, theirs, ok := myMatchup(matchups, myID)
			if !ok {
				return "Your team has no matchup this week.\n"
			}
			header := m.scoreHeader(league, mine, theirs)
			day := m.shownDay()
			if day == league.ScoringPeriodID {
				return header + m.lineups(mine, theirs, day, m.games.val, m.onCourt.val)
			}
			return header + render(m.days[day], m.dayLabel(day), func(d dayScores) string {
				mine, theirs, _ := myMatchup(d.matchups, myID)
				return m.lineups(mine, theirs, day, d.games, nil)
			})
		})
	})
}

// matchupDays is the first and last day of the current matchup, which
// spans one or more schedule weeks. ok is false until the league and
// schedule load.
func (m model) matchupDays() (first, last int, ok bool) {
	l := m.league.val
	weeks := l.Settings.ScheduleSettings.MatchupPeriods[l.Status.CurrentMatchupPeriod]
	if m.schedule.asOf.IsZero() || len(weeks) == 0 {
		return 0, 0, false
	}
	s := m.schedule.val
	// Week 1 is short: the season starts partway through it, on day 1.
	first = max(1, s.WeekEnd(weeks[0]-1)+1)
	return first, s.WeekEnd(weeks[len(weeks)-1]), true
}

// shownDay is the day My Matchup shows: m.day, or today when m.day is 0 or
// belongs to a matchup that is over.
func (m model) shownDay() int {
	first, last, ok := m.matchupDays()
	if !ok || m.day < first || m.day > last {
		return m.league.val.ScoringPeriodID
	}
	return m.day
}

// showDay switches My Matchup to day. Today is already loaded; any other
// day is fetched, and the fetch is counted in the round.
func (m *model) showDay(day int) tea.Cmd {
	league := m.league.val
	if day == league.ScoringPeriodID {
		m.day = 0
		return nil
	}
	m.day = day
	m.pending++
	client, date := m.client, m.schedule.val.Date(day)
	return fetch(func(ctx context.Context) (dayScores, error) {
		// day is set even when a request fails, so the error shows on its
		// own day.
		d := dayScores{day: day}
		var matchupsErr, gamesErr error
		var wg sync.WaitGroup
		wg.Go(func() { d.matchups, matchupsErr = client.BoxScores(ctx, league.Status.CurrentMatchupPeriod, day) })
		wg.Go(func() { d.games, gamesErr = client.NBAGamesOn(ctx, date) })
		wg.Wait()
		return d, errors.Join(matchupsErr, gamesErr)
	})
}

// dayLabel names a day: "today", or its date, like "Wed Dec 23".
func (m model) dayLabel(day int) string {
	if day == m.league.val.ScoringPeriodID {
		return "today"
	}
	return m.schedule.val.Date(day).Format("Mon Jan 2")
}

// matchupKeys handles My Matchup's keys: left and right step the day shown,
// stopping at the matchup's first and last day.
func matchupKeys(m model, key string) (next model, cmd tea.Cmd, handled bool) {
	day := m.shownDay()
	switch key {
	case "left", "h":
		day--
	case "right", "l":
		day++
	default:
		return m, nil, false
	}
	if first, last, ok := m.matchupDays(); ok && day >= first && day <= last {
		cmd = m.showDay(day)
	}
	return m, cmd, true
}

// matchupHints are My Matchup's footer keys: the arrows step the day, and
// holding w shows the week's points, or, in a terminal without key release
// events, pressing w switches between the week and the day.
func matchupHints(m model) []keyHint {
	w := keyHint{"w", "week"}
	switch {
	case m.keyReleases:
		w = keyHint{"hold w", "week"}
	case m.showWeek:
		w = keyHint{"w", m.dayLabel(m.shownDay())}
	}
	return []keyHint{{"← →", "day"}, w}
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
// that day or this week. A player has no points for a day until his game
// tips off. ESPN's RosterForMatchupPeriod holds only the players who scored in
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

// scoreHeader is the team names and week scores, each side's points on the
// day shown, and the tug bar.
func (m model) scoreHeader(league espn.League, mine espn.MatchupSide, theirs *espn.MatchupSide) string {
	day := m.shownDay()
	label := m.dayLabel(day)
	var b strings.Builder
	myScore, myDay := oneDecimal(mine.TotalPointsLive), oneDecimal(mine.PointsByScoringPeriod[day])+" "+label
	b.WriteString(accent.Render(fmt.Sprintf("%-*s%s", myHalf-len(myScore), cut(teamName(league.Teams, mine.TeamID), myHalf-len(myScore)-1), myScore)))
	if theirs == nil {
		b.WriteString(strings.Repeat(" ", centerWidth) + faint.Render(fmt.Sprintf("%*s", theirHalf, "Bye this week")) + "\n")
		b.WriteString(faint.Render(fmt.Sprintf("%*s", myHalf, myDay)) + "\n")
	} else {
		theirScore, theirDay := oneDecimal(theirs.TotalPointsLive), label+" "+oneDecimal(theirs.PointsByScoringPeriod[day])
		b.WriteString(strings.Repeat(" ", centerWidth) +
			theirAccent.Render(fmt.Sprintf("%s%*s", theirScore, theirHalf-len(theirScore), cut(teamName(league.Teams, theirs.TeamID), theirHalf-len(theirScore)-1))) + "\n")
		b.WriteString(faint.Render(fmt.Sprintf("%*s", myHalf, myDay)) + strings.Repeat(" ", centerWidth) + faint.Render(theirDay) + "\n")
		b.WriteString(tug(mine.TotalPointsLive, theirs.TotalPointsLive) + "\n")
	}
	return b.String()
}

// lineups is both sides' lineups on day, paired slot by slot. games are
// that day's NBA games.
func (m model) lineups(mine espn.MatchupSide, theirs *espn.MatchupSide, day int, games []espn.Game, onCourt map[int]bool) string {
	myRows := matchupRows(mine, day, m.showWeek)
	var theirRows []matchupRow
	if theirs != nil {
		theirRows = matchupRows(*theirs, day, m.showWeek)
	}
	gameOf := map[int]espn.Game{} // by pro team
	for _, g := range games {
		for _, t := range g.Teams {
			gameOf[t] = g
		}
	}
	tag := func(r *matchupRow, mirror bool) string {
		if r == nil {
			return ""
		}
		g, ok := gameOf[r.proTeam]
		if !ok || r.section == ir {
			return ""
		}
		return gameTag(g, onCourt, r.player, mirror)
	}
	labels := map[section]string{bench: "Bench", ir: "Injured reserve"}
	current := starters
	var b strings.Builder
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
