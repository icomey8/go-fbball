package main

import (
	"fmt"
	"slices"
	"strings"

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

func renderRoster(entries []espn.RosterEntry) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%-6s %-26s %-4s %s\n", "Slot", "Player", "Team", "Injury")
	for _, e := range byLineupSlot(entries) {
		p := e.PlayerPoolEntry.Player
		injury, ok := espn.InjuryStatuses[p.InjuryStatus]
		if !ok {
			injury = p.InjuryStatus
		}
		fmt.Fprintf(&b, "%-6s %-26s %-4s %s\n", espn.LineupSlots[e.LineupSlotID], p.FullName, espn.ProTeams[p.ProTeamID], injury)
	}
	return b.String()
}
