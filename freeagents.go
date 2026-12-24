package main

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"fbball_tui/espn"
)

// freeAgentLimit is how many free agents the page fetches: enough that a
// position filter still lists a full box.
const freeAgentLimit = 50

// faView is the Free Agents page's state. pos and sort index
// faPositions and faSorts. cursor is the selected row of the list and top
// is the first row the box shows; window keeps both in range.
type faView struct {
	cursor, top int
	pos, sort   int
}

// faPositions are the position filters. "All" first, then the positions
// in lineup slot order: slot 0 is PG through slot 4, C.
var faPositions = []string{"All", "PG", "SG", "SF", "PF", "C"}

// faSorts are the list's orders, each highest first, ties by season Avg.
var faSorts = []struct {
	name string
	key  func(r faRow) float64
}{
	{"Avg", func(r faRow) float64 { return r.avg.rank() }},
	{"Games", func(r faRow) float64 { return float64(r.games) }},
	{"L7", func(r faRow) float64 { return r.l7.rank() }},
	{"Own", func(r faRow) float64 { return r.pool.Player.Ownership.PercentOwned }},
	{"Trend", func(r faRow) float64 { return r.pool.Player.Ownership.PercentChange }},
}

// average is fantasy points per game in one window. ok is false when the
// player played no games in it.
type average struct {
	val float64
	ok  bool
}

func averageOf(p espn.Player, prefix string, season int) average {
	val, ok := p.Average(espn.SplitID(prefix, season))
	return average{val, ok}
}

func (a average) String() string {
	if !a.ok {
		return "-"
	}
	return oneDecimal(a.val)
}

// rank sorts a missing average below every real one.
func (a average) rank() float64 {
	if !a.ok {
		return math.Inf(-1)
	}
	return a.val
}

// faRow is one free agent in the list.
type faRow struct {
	pool         espn.PoolPlayer
	positions    []string
	avg, l7, l15 average
	// games counts the games he has left this matchup that a pickup made
	// now would count for; -1 until the schedule loads.
	games int
}

// freeAgentRows is the list as the page shows it: the free agents at the
// chosen position, in the chosen order.
func (m model) freeAgentRows() []faRow {
	season := m.league.val.SeasonID
	first, last, scheduled := m.pickupDays()
	var rows []faRow
	for _, pp := range m.freeAgents.val {
		r := faRow{
			pool:      pp,
			positions: positions(pp.Player.EligibleSlots),
			avg:       averageOf(pp.Player, espn.SplitSeasonTotal, season),
			l7:        averageOf(pp.Player, espn.SplitLast7, season),
			l15:       averageOf(pp.Player, espn.SplitLast15, season),
			games:     -1,
		}
		if scheduled {
			r.games = m.schedule.val.Games(pp.Player.ProTeamID, first, last)
		}
		if m.fa.pos == 0 || slices.Contains(r.positions, faPositions[m.fa.pos]) {
			rows = append(rows, r)
		}
	}
	key := faSorts[m.fa.sort].key
	slices.SortStableFunc(rows, func(a, b faRow) int {
		return cmp.Or(cmp.Compare(key(b), key(a)), cmp.Compare(b.avg.rank(), a.avg.rank()))
	})
	return rows
}

// pickupDays is the first and last day of the current matchup that a
// player added now would score on: from the league's transaction day to
// the end of the matchup's last schedule week. ok is false until the
// schedule loads.
func (m model) pickupDays() (first, last int, ok bool) {
	l := m.league.val
	weeks := l.Settings.ScheduleSettings.MatchupPeriods[l.Status.CurrentMatchupPeriod]
	if m.schedule.asOf.IsZero() || len(weeks) == 0 {
		return 0, 0, false
	}
	return max(l.ScoringPeriodID, l.Status.TransactionScoringPeriod), m.schedule.val.WeekEnd(weeks[len(weeks)-1]), true
}

// selectedFreeAgent is the row under the cursor, and false when no free
// agent matches the filter or the list has not loaded.
func (m model) selectedFreeAgent() (faRow, bool) {
	rows := m.freeAgentRows()
	if len(rows) == 0 {
		return faRow{}, false
	}
	cursor, _ := m.fa.window(len(rows))
	return rows[cursor], true
}

// positions is which of PG, SG, SF, PF, and C these lineup slots include.
func positions(eligibleSlots []int) []string {
	var out []string
	for slot, pos := range faPositions[1:] {
		if slices.Contains(eligibleSlots, slot) {
			out = append(out, pos)
		}
	}
	return out
}

// posLabel joins positions with "/", or, when that is wider than width,
// shows the first and how many more, as "PG+2".
func posLabel(positions []string, width int) string {
	if label := strings.Join(positions, "/"); len(label) <= width {
		return label
	}
	return fmt.Sprintf("%s+%d", positions[0], len(positions)-1)
}

// follow puts the cursor on the player with this id, when the list still
// has him, so a refresh that reorders the list keeps the same player
// selected.
func (v faView) follow(id int, rows []faRow) faView {
	if i := slices.IndexFunc(rows, func(r faRow) bool { return r.pool.ID == id }); i >= 0 {
		v.cursor = i
	}
	return v
}

// The page is the filter row, a blank line, and the box: its two borders,
// a blank line above and below its contents, the list's header, and
// faListRows rows. That fills the 24 lines between the status line and
// the blank line above the footer.
const (
	faListRows    = 17
	faListWidth   = 72
	faCardWidth   = appWidth - 3 - 4*len(margin) - faListWidth
	faPosWidth    = 5
	faTeamWidth   = 4
	faStatusWidth = 4
	faGamesWidth  = 3
	faAvgWidth    = 5
	faOwnWidth    = 6
	faTrendWidth  = 5
	faNameWidth   = faListWidth - markWidth - faPosWidth - faTeamWidth - faStatusWidth - faGamesWidth - 3*faAvgWidth - faOwnWidth - faTrendWidth - 9
	faSwapName    = faCardWidth - slotCellWidth - 2*faAvgWidth - 3
)

// window is the cursor and the first row shown for a list of n rows, kept
// in range and with the cursor among the faListRows rows shown.
func (v faView) window(n int) (cursor, top int) {
	cursor = max(0, min(v.cursor, n-1))
	top = max(0, min(v.top, cursor, n-faListRows))
	top = max(top, cursor-faListRows+1)
	return cursor, top
}

func viewFreeAgents(m model) string {
	return render(m.league, "league", func(espn.League) string {
		return render(m.freeAgents, "free agents", func([]espn.PoolPlayer) string {
			rows := m.freeAgentRows()
			cursor, top := m.fa.window(len(rows))
			return filterRow(m.fa) + "\n\n" +
				panels(listTitle(len(rows), top), faListWidth, listLines(rows, cursor, top), "Player", faCardWidth, m.cardLines())
		})
	})
}

func filterRow(v faView) string {
	sorts := make([]string, len(faSorts))
	for i, s := range faSorts {
		sorts[i] = s.name
	}
	return faint.Render("Position ") + chips(faPositions, v.pos) + "    " + faint.Render("Sort ") + chips(sorts, v.sort)
}

// chips draws each option as a chip, the active one orange.
func chips(options []string, active int) string {
	var b strings.Builder
	for i, o := range options {
		style := dimChip
		if i == active {
			style = activeTabStyle
		}
		b.WriteString(style.Render(" " + o + " "))
	}
	return b.String()
}

// listTitle counts the free agents and, when they don't all fit, names
// the rows shown, with ▲ and ▼ for more above and below.
func listTitle(n, top int) string {
	t := fmt.Sprintf("Free agents · %d", n)
	if n <= faListRows {
		return t
	}
	t += faint.Render(fmt.Sprintf(" · %d–%d", top+1, min(n, top+faListRows)))
	if top > 0 {
		t += " ▲"
	}
	if top+faListRows < n {
		t += " ▼"
	}
	return t
}

// listLines is the header and the rows shown, padded to the full box so
// the page keeps its height when the filter leaves few players.
func listLines(rows []faRow, cursor, top int) []string {
	lines := []string{faint.Render(fmt.Sprintf("%*s%-*s %-*s %-*s %*s %*s %*s %*s %*s %*s %*s",
		markWidth, "", faNameWidth, "Player", faPosWidth, "Pos", faTeamWidth, "Team", faStatusWidth, "", faGamesWidth, "Gms",
		faAvgWidth, "Avg", faAvgWidth, "L7", faAvgWidth, "L15", faOwnWidth, "Own", faTrendWidth, "Trend"))}
	for i := top; i < min(len(rows), top+faListRows); i++ {
		lines = append(lines, listRow(rows[i], i == cursor))
	}
	for len(lines) < faListRows+1 {
		lines = append(lines, "")
	}
	return lines
}

func listRow(r faRow, selected bool) string {
	p := r.pool.Player
	mark, name := "  ", lipgloss.NewStyle()
	if selected {
		mark, name = heldStyle.Render(mineMark), cursorStyle
	}
	status := p.InjuryLabel()
	return mark + padRight(name, shorten(p.FullName, faNameWidth), faNameWidth) + " " +
		fmt.Sprintf("%-*s %-*s ", faPosWidth, posLabel(r.positions, faPosWidth), faTeamWidth, espn.ProTeams[p.ProTeamID]) +
		statusStyle(status).Render(fmt.Sprintf("%-*.*s", faStatusWidth, faStatusWidth, status)) +
		fmt.Sprintf(" %*s %*s %*s %*s %*.1f%% ", faGamesWidth, gamesCell(r.games), faAvgWidth, r.avg, faAvgWidth, r.l7, faAvgWidth, r.l15, faOwnWidth-1, p.Ownership.PercentOwned) +
		trendCell(p.Ownership.PercentChange)
}

func gamesCell(games int) string {
	if games < 0 {
		return "-"
	}
	return fmt.Sprint(games)
}

// trendCell is the change in percent owned: a green ▲ for a rise of a
// point or more, a red ▼ for a fall of a point or more, faint otherwise.
func trendCell(change float64) string {
	switch {
	case change >= 1:
		return green.Render(fmt.Sprintf("▲%*.1f", faTrendWidth-1, change))
	case change <= -1:
		return red.Render(fmt.Sprintf("▼%*.1f", faTrendWidth-1, -change))
	}
	// Adding 0 turns a rounded -0 into 0, so a tiny fall reads 0.0.
	return faint.Render(fmt.Sprintf("%*.1f", faTrendWidth, math.Round(change*10)/10+0))
}

// cardLines is the Player panel for the selected free agent: who he is,
// his season, most useful first, and the players on my roster he could
// replace.
func (m model) cardLines() []string {
	r, ok := m.selectedFreeAgent()
	if !ok {
		return []string{faint.Render("No players match")}
	}
	p := r.pool.Player
	status := p.InjuryLabel()
	lines := []string{
		lipgloss.NewStyle().Bold(true).Render(shorten(p.FullName, faCardWidth-2-len(status))) + "  " + statusStyle(status).Render(status),
		faint.Render(cardSubtitle(r)),
		"",
	}
	lines = append(lines, m.statLines(r)...)
	if mine, ok := m.myLineup(); ok {
		lines = append(lines, title("Would replace · season Avg", faCardWidth), "")
		lines = append(lines, replaceLines(r, mine)...)
	}
	return lines
}

// cardSubtitle is "Pos · Team · NN.N% owned", the positions shortened
// when the whole line would not fit the card.
func cardSubtitle(r faRow) string {
	p := r.pool.Player
	rest := fmt.Sprintf(" · %s · %.1f%% owned", espn.ProTeams[p.ProTeamID], p.Ownership.PercentOwned)
	return posLabel(r.positions, faCardWidth-2-len(rest)) + rest
}

// seasonSplit is the player's stats this season. ok is false when he has
// not played.
func seasonSplit(p espn.Player, season int) (split espn.StatSplit, ok bool) {
	id := espn.SplitID(espn.SplitSeasonTotal, season)
	for _, s := range p.Stats {
		if s.ID == id {
			return s, len(s.Stats) > 0
		}
	}
	return espn.StatSplit{}, false
}

// statLines is the player's season, most useful first: his fantasy points
// and how much he plays, then his box score in three rows that go from bold
// to faint. It is always ten lines so the panel below stays put.
func (m model) statLines(r faRow) []string {
	season := m.league.val.SeasonID
	s, ok := seasonSplit(r.pool.Player, season)
	if !ok {
		lines := make([]string, 10)
		lines[0] = faint.Render("No games this season")
		return lines
	}
	a := s.AverageStats
	bold := lipgloss.NewStyle().Bold(true)

	f1 := func(v float64) string { return fmt.Sprintf("%.1f", v) }
	pct := func(v float64) string { return strings.TrimPrefix(fmt.Sprintf("%.3f", v), "0") }
	return []string{
		heldStyle.Bold(true).Render(r.avg.String()+" FPTS") + "   " +
			faint.Render(f1(a[40])+" min"),
		"",
		title("Per game", faCardWidth),
		"",
		bold.Render(statRow(f1(a[0]), "PTS", f1(a[6]), "REB", f1(a[3]), "AST")),
		"",
		statRow(f1(a[2]), "STL", f1(a[1]), "BLK", f1(a[17]), "3PM"),
		"",
		faint.Render(statRow(pct(a[19]), "FG%", pct(a[20]), "FT%", f1(a[11]), "TO")),
		"",
	}
}

// statRow is three values, each with its label, as "12.9 PTS    5.3  REB".
// Values and labels each start in the same column on every row. A value is
// cut to four characters, so a perfect 1.000 reads 1.00.
func statRow(v1, name1, v2, name2, v3, name3 string) string {
	return fmt.Sprintf("%-4.4s %-3s    %-4.4s %-3s    %-4.4s %-3s", v1, name1, v2, name2, v3, name3)
}

// replaceLines is up to three players on my roster, IR aside, who share a
// position with the free agent, lowest season average first, each with
// how much better (green) or worse (red) the free agent averages.
func replaceLines(fa faRow, mine []rosterRow) []string {
	var candidates []rosterRow
	for _, r := range mine {
		if r.empty || r.section == ir {
			continue
		}
		if slices.ContainsFunc(positions(r.eligible), func(pos string) bool { return slices.Contains(fa.positions, pos) }) {
			candidates = append(candidates, r)
		}
	}
	if len(candidates) == 0 {
		return []string{faint.Render("Nobody at his positions")}
	}
	slices.SortStableFunc(candidates, func(a, b rosterRow) int {
		return cmp.Compare(average{a.avg, a.hasAvg}.rank(), average{b.avg, b.hasAvg}.rank())
	})
	var lines []string
	for _, r := range candidates[:min(3, len(candidates))] {
		avg := average{r.avg, r.hasAvg}
		line := slotLabel(espn.LineupSlots[r.slotID], slotCellWidth) + " " +
			padRight(lipgloss.NewStyle(), shorten(r.name, faSwapName), faSwapName) + " " +
			fmt.Sprintf("%*s", faAvgWidth, avg)
		if avg.ok && fa.avg.ok {
			line += " " + deltaCell(fa.avg.val-avg.val)
		}
		lines = append(lines, line)
	}
	return lines
}

func deltaCell(d float64) string {
	// Adding 0 turns a rounded -0 into 0, so a tiny loss reads +0.0.
	d = math.Round(d*10)/10 + 0
	if d < 0 {
		return red.Render(fmt.Sprintf("%+.1f", d))
	}
	return green.Render(fmt.Sprintf("%+.1f", d))
}

// freeAgentKeys handles the Free Agents page's keys. handled is false for
// any other key, which then does what it does on every page.
func freeAgentKeys(m model, key string) (next model, cmd tea.Cmd, handled bool) {
	if m.league.asOf.IsZero() || m.freeAgents.asOf.IsZero() {
		return m, nil, false
	}
	n := len(m.freeAgentRows())
	switch key {
	case "up", "k":
		m.fa = m.fa.move(-1, n)
	case "down", "j":
		m.fa = m.fa.move(1, n)
	case "p":
		m.fa.pos = (m.fa.pos + 1) % len(faPositions)
		m.fa.cursor, m.fa.top = 0, 0
	case "s":
		m.fa.sort = (m.fa.sort + 1) % len(faSorts)
		m.fa.cursor, m.fa.top = 0, 0
	default:
		return m, nil, false
	}
	return m, nil, true
}

// move moves the cursor delta rows in a list of n, scrolling to keep it shown.
func (v faView) move(delta, n int) faView {
	v.cursor, v.top = v.window(n)
	v.cursor += delta
	v.cursor, v.top = v.window(n)
	return v
}

// freeAgentHints are the Free Agents page's footer keys, before the keys
// every page has.
func freeAgentHints(model) []keyHint {
	return []keyHint{{"↑↓", "select"}, {"p", "pos"}, {"s", "sort"}}
}
