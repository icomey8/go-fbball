package main

import (
	"fmt"
	"slices"
	"strings"

	"charm.land/lipgloss/v2"

	"fbball_tui/espn"
)

func viewRoster(m model) string {
	return render(m.league, "league", func(league espn.League) string {
		return render(m.rosters, "roster", func(rosters []espn.TeamRoster) string {
			id := myTeamID(league, m.client.Creds.SWID)
			for _, r := range rosters {
				if r.TeamID == id {
					return renderRoster(r.Roster.Entries)
				}
			}
			return "None of the teams in this league is yours.\n"
		})
	})
}

func byLineupSlot(entries []espn.RosterEntry) []espn.RosterEntry {
	entries = slices.Clone(entries)
	slices.SortStableFunc(entries, func(a, b espn.RosterEntry) int { return a.LineupSlotID - b.LineupSlotID })
	return entries
}

const (
	slotWidth = len("SG/SF")
	nameWidth = 26
)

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

func slotLabel(id int) string {
	name := espn.LineupSlots[id]
	return slotStyles[name].Render(fmt.Sprintf("%-*s", slotWidth, name))
}

func renderRoster(entries []espn.RosterEntry) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%-*s  %-*s %-4s %s\n", slotWidth, "Slot", nameWidth, "Player", "Team", "Injury")
	for _, e := range byLineupSlot(entries) {
		p := e.PlayerPoolEntry.Player
		injury, ok := espn.InjuryStatuses[p.InjuryStatus]
		if !ok {
			injury = p.InjuryStatus
		}
		fmt.Fprintf(&b, "%s  %-*s %-4s %s\n", slotLabel(e.LineupSlotID), nameWidth, p.FullName, espn.ProTeams[p.ProTeamID], injury)
	}
	return b.String()
}
