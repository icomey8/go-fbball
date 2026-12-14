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

// byLineupSlot returns a copy of entries in lineup slot order, so starters
// come before the bench and IR.
func byLineupSlot(entries []espn.RosterEntry) []espn.RosterEntry {
	entries = slices.Clone(entries)
	slices.SortStableFunc(entries, func(a, b espn.RosterEntry) int { return a.LineupSlotID - b.LineupSlotID })
	return entries
}

// slotStyles colors each lineup slot by position group. The colors are basic
// ANSI ones, so the terminal's theme picks the exact shades.
var slotStyles = func() map[int]lipgloss.Style {
	color := func(c string) lipgloss.Style { return lipgloss.NewStyle().Foreground(lipgloss.Color(c)) }
	guard, forward, center := color("4"), color("2"), color("5")
	return map[int]lipgloss.Style{
		0: guard, 1: guard, 5: guard, // PG, SG, G
		2: forward, 3: forward, 6: forward, 7: forward, 8: forward, // SF, PF, F, SG/SF, G/F
		4: center, 9: center, 10: center, // C, PF/C, F/C
		11: color("6"),                      // UT
		12: lipgloss.NewStyle().Faint(true), // BE
		13: color("1"),                      // IR
	}
}()

// slotLabel returns the lineup slot's name padded to the width of the widest
// slot, SG/SF, then colored, so the columns after it stay aligned.
func slotLabel(id int) string {
	return slotStyles[id].Render(fmt.Sprintf("%-5s", espn.LineupSlots[id]))
}

func renderRoster(entries []espn.RosterEntry) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%-6s %-26s %-4s %s\n", "Slot", "Player", "Team", "Injury")
	for _, e := range byLineupSlot(entries) {
		p := e.PlayerPoolEntry.Player
		injury, ok := espn.InjuryStatuses[p.InjuryStatus]
		if !ok {
			injury = p.InjuryStatus
		}
		fmt.Fprintf(&b, "%s  %-26s %-4s %s\n", slotLabel(e.LineupSlotID), p.FullName, espn.ProTeams[p.ProTeamID], injury)
	}
	return b.String()
}
