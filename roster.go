package main

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strings"
	"unicode/utf8"

	"charm.land/lipgloss/v2"

	"fbball_tui/espn"
)

func viewRoster(m model) string {
	return render(m.league, "league", func(league espn.League) string {
		return render(m.rosters, "roster", func(rosters []espn.TeamRoster) string {
			id := myTeamID(league, m.client.Creds.SWID)
			for _, r := range rosters {
				if r.TeamID == id {
					return renderRoster(rosterRows(r.Roster.Entries, league.SeasonID, league.ScoringPeriodID), m.badges)
				}
			}
			return "None of the teams in this league is yours.\n"
		})
	})
}

type section int

const (
	starters section = iota
	bench
	ir
)

type rosterRow struct {
	slot         string
	section      section
	name         string
	status       string
	out          bool
	avg          float64
	hasAvg       bool
	today        float64
	playing      bool
	l7, l15, l30 float64
	hasL7        bool
}

func rosterRows(entries []espn.RosterEntry, season, scoringPeriod int) []rosterRow {
	var rows []rosterRow
	for _, e := range byLineupSlot(entries) {
		p := e.PlayerPoolEntry.Player
		r := rosterRow{
			slot:   espn.LineupSlots[e.LineupSlotID],
			name:   p.FullName,
			status: p.InjuryLabel(),
			out:    p.InjuryStatus == espn.InjuryOut,
		}
		switch e.LineupSlotID {
		case espn.SlotBench:
			r.section = bench
		case espn.SlotIR:
			r.section = ir
		}
		r.avg, r.hasAvg = p.Average(espn.SplitID(espn.SplitSeasonTotal, season))
		r.l7, r.hasL7 = p.Average(espn.SplitID(espn.SplitLast7, season))
		r.l15, _ = p.Average(espn.SplitID(espn.SplitLast15, season))
		r.l30, _ = p.Average(espn.SplitID(espn.SplitLast30, season))
		r.today, r.playing = p.GamePoints(scoringPeriod)
		rows = append(rows, r)
	}
	return rows
}

func byLineupSlot(entries []espn.RosterEntry) []espn.RosterEntry {
	entries = slices.Clone(entries)
	slices.SortStableFunc(entries, func(a, b espn.RosterEntry) int { return a.LineupSlotID - b.LineupSlotID })
	return entries
}

var slotStyles = func() map[string]lipgloss.Style {
	color := func(c string) lipgloss.Style { return lipgloss.NewStyle().Foreground(lipgloss.Color(c)) }
	guard, forward, center := color("4"), color("2"), color("5")
	return map[string]lipgloss.Style{
		"PG": guard, "SG": guard, "G": guard,
		"SF": forward, "PF": forward, "F": forward, "SG/SF": forward, "G/F": forward,
		"C": center, "PF/C": center, "F/C": center,
		"UT": color("6"),
		"BE": lipgloss.NewStyle().Faint(true),
		"IR": color("1"),
	}
}()

var (
	faint = lipgloss.NewStyle().Faint(true)
	red   = lipgloss.NewStyle().Foreground(lipgloss.Color("1"))
	green = lipgloss.NewStyle().Foreground(lipgloss.Color("2"))
	amber = lipgloss.NewStyle().Foreground(lipgloss.Color("3"))
)

func statusStyle(status string) lipgloss.Style {
	switch status {
	case "":
		return lipgloss.NewStyle()
	case "DTD":
		return amber
	}
	return red
}

// The box is three borders, two margins per panel, and the two panels.
const (
	margin     = "  "
	leftWidth  = (appWidth - 3 - 4*len(margin)) / 2
	rightWidth = appWidth - 3 - 4*len(margin) - leftWidth

	slotCellWidth   = 3
	slotGap         = "  "
	statusWidth     = 6
	numberWidth     = 8
	lineupNameWidth = leftWidth - slotCellWidth - len(slotGap) - statusWidth - 2*numberWidth
	panelNameWidth  = 20
)

func renderRoster(rows []rosterRow, badges bool) string {
	return box(lineupLines(rows, badges), tonightLines(rows), hotColdLines(rows))
}

func lineupLines(rows []rosterRow, badges bool) []string {
	lines := []string{fmt.Sprintf("%*s%*s%*s", slotCellWidth+len(slotGap)+lineupNameWidth+statusWidth, "", numberWidth, "Avg", numberWidth, "Today")}
	labels := map[section]string{bench: "Bench", ir: "Injured reserve"}
	current := starters
	for _, r := range rows {
		if r.section != current {
			current = r.section
			label := labels[current]
			lines = append(lines, "", label+" "+faint.Render(strings.Repeat("┄", leftWidth-len(label)-1)))
		}
		nameStyle := lipgloss.NewStyle()
		if r.section == starters && r.status != "" {
			nameStyle = red.Bold(true)
		}
		avg, today := "-", "-"
		if r.hasAvg {
			avg = oneDecimal(r.avg)
		}
		if r.playing {
			today = fmt.Sprintf("%g", r.today)
		}
		lines = append(lines, slotCell(r.slot, badges)+slotGap+
			nameStyle.Render(fmt.Sprintf("%-*s", lineupNameWidth, shorten(r.name, lineupNameWidth)))+
			statusStyle(r.status).Render(fmt.Sprintf("%-*.*s", statusWidth, statusWidth, r.status))+
			fmt.Sprintf("%*s%*s", numberWidth, avg, numberWidth, today))
	}
	return lines
}

func slotCell(slot string, badges bool) string {
	if b, ok := badge(slot); badges && ok {
		return b
	}
	return slotLabel(slot, slotCellWidth)
}

func slotLabel(slot string, width int) string {
	return slotStyles[slot].Render(fmt.Sprintf("%-*s", width, slot))
}

func tonightLines(rows []rosterRow) []string {
	var lines []string
	var total float64
	for _, r := range rows {
		if r.section != starters || !r.playing || r.out {
			continue
		}
		total += r.today
		bar, share := meter(r.today, r.avg)
		lines = append(lines, fmt.Sprintf("%-*s %3g  %s %4s", panelNameWidth, shorten(r.name, panelNameWidth), r.today, bar, share))
	}
	if len(lines) == 0 {
		return []string{"No starters playing yet"}
	}
	return append(lines, "", fmt.Sprintf("%-*s %3g", panelNameWidth, "Starters tonight", total)+faint.Render("   meter: pts vs avg"))
}

const (
	meterWidth  = 20
	meterFullAt = 1.5
)

func meter(points, avg float64) (bar, share string) {
	if avg <= 0 {
		return faint.Render(strings.Repeat("━", meterWidth)), "-"
	}
	ratio := points / avg
	filled := int(math.Round(ratio / meterFullAt * meterWidth))
	filled = max(0, min(meterWidth, filled))
	color := amber
	if ratio >= 1 {
		color = green
	}
	bar = color.Render(strings.Repeat("━", filled)) + faint.Render(strings.Repeat("━", meterWidth-filled))
	return bar, fmt.Sprintf("%.0f%%", ratio*100)
}

func hotColdLines(rows []rosterRow) []string {
	var players []rosterRow
	for _, r := range rows {
		if r.section != ir && r.hasAvg && r.hasL7 {
			players = append(players, r)
		}
	}
	slices.SortStableFunc(players, func(a, b rosterRow) int { return cmp.Compare(b.l7-b.avg, a.l7-a.avg) })
	if len(players) > 6 {
		players = slices.Concat(players[:3], players[len(players)-3:])
	}
	lines := []string{""}
	for _, r := range players {
		diff := r.l7 - r.avg
		arrow := green.Render("▲")
		if diff < 0 {
			arrow = red.Render("▼")
		}
		lines = append(lines, fmt.Sprintf("%s %-*s %+8.1f   %s   L7 %s",
			arrow, panelNameWidth, shorten(r.name, panelNameWidth), diff, sparkline(r.avg, r.l30, r.l15, r.l7), oneDecimal(r.l7)))
	}
	return lines
}

// oneDecimal shows an average to one decimal, rounding halves up as
// espn.com does: 43.25 is "43.3", where %.1f gives "43.2".
func oneDecimal(avg float64) string {
	return fmt.Sprintf("%.1f", math.Round(avg*10)/10)
}

const sparkFloor, sparkCeiling = 15.0, 65.0

func sparkline(averages ...float64) string {
	ticks := []rune("▁▂▃▄▅▆▇█")
	var b strings.Builder
	for _, a := range averages {
		i := int((a - sparkFloor) / (sparkCeiling - sparkFloor) * float64(len(ticks)))
		b.WriteRune(ticks[max(0, min(len(ticks)-1, i))])
	}
	return b.String()
}

func shorten(name string, width int) string {
	if utf8.RuneCountInString(name) <= width {
		return name
	}
	if first, rest, ok := strings.Cut(name, " "); ok {
		name = string([]rune(first)[0]) + ". " + rest
	}
	return fmt.Sprintf("%.*s", width, name)
}

func box(lineup, tonight, hotCold []string) string {
	border := faint.Render("│")
	rightSide := func(line string) string {
		return border + margin + lipgloss.PlaceHorizontal(rightWidth, lipgloss.Left, line) + margin + border
	}

	left := append([]string{""}, lineup...)
	right := []string{rightSide("")}
	for _, line := range tonight {
		right = append(right, rightSide(line))
	}
	right = append(right, faint.Render("├")+title("Hot / cold · L7 vs season", span(rightWidth))+faint.Render("┤"))
	for _, line := range hotCold {
		right = append(right, rightSide(line))
	}
	for len(left) < len(right) {
		left = append(left, "")
	}
	for len(right) < len(left) {
		right = append(right, rightSide(""))
	}
	left, right = append(left, ""), append(right, rightSide(""))

	var b strings.Builder
	b.WriteString(faint.Render("╭") + title("Lineup", span(leftWidth)) + faint.Render("┬") + title("Tonight", span(rightWidth)) + faint.Render("╮") + "\n")
	for i := range left {
		b.WriteString(border + margin + lipgloss.PlaceHorizontal(leftWidth, lipgloss.Left, left[i]) + margin + right[i] + "\n")
	}
	b.WriteString(faint.Render("╰"+strings.Repeat("─", span(leftWidth))+"┴"+strings.Repeat("─", span(rightWidth))+"╯") + "\n")
	return b.String()
}

func span(width int) int { return width + 2*len(margin) }

func title(name string, width int) string {
	return faint.Render("─ ") + name + " " + faint.Render(strings.Repeat("─", width-3-lipgloss.Width(name)))
}
