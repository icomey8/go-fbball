package main

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"fbball_tui/espn"
)

// TestLeagueBoxKeepsItsBorders checks that every row of the League box is
// the page's full width, so its right border stays straight, and that each
// row's numbers still show, with names of double-width characters and an
// error longer than its panel.
func TestLeagueBoxKeepsItsBorders(t *testing.T) {
	for _, tc := range []struct {
		name     string
		teamName func(i int) string
		matchups fetched[[]espn.Matchup]
	}{
		{"emoji names", func(i int) string { return fmt.Sprintf("🏀 Hoopers %d 🔥", i) }, fetched[[]espn.Matchup]{at: fetchedAt, val: []espn.Matchup{{Home: side(1, 1184), Away: &espn.MatchupSide{TeamID: 2, TotalPointsLive: 1290}}}}},
		{"CJK names", func(int) string { return strings.Repeat("篮球队", 5) }, fetched[[]espn.Matchup]{at: fetchedAt, val: []espn.Matchup{{Home: side(1, 1184), Away: &espn.MatchupSide{TeamID: 2, TotalPointsLive: 1290}}}}},
		{"long matchups error", func(i int) string { return fmt.Sprintf("Team %d", i) }, fetched[[]espn.Matchup]{at: fetchedAt, err: errors.New(strings.Repeat("upstream unavailable ", 6))}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			league := espn.League{Teams: []espn.Team{team(1, 1, tc.teamName(1), "{ME}"), team(2, 2, tc.teamName(2), "{OTHER}")}}
			m, _ := openTab(newTestModel(), "League").Update(fetched[espn.League]{at: fetchedAt, val: league})
			m, _ = m.Update(tc.matchups)
			rows := 0
			for _, line := range strings.Split(view(m), "\n") {
				if !strings.ContainsAny(line, "│╭╰") {
					continue
				}
				rows++
				if w := ansi.StringWidth(line); w != appWidth {
					t.Errorf("box row is %d cells, want %d: %q", w, appWidth, line)
				}
			}
			if rows == 0 {
				t.Fatalf("no box on the page:\n%s", view(m))
			}
			want := []string{"W2"}
			if tc.matchups.err == nil {
				want = append(want, "1184.0", "1290.0")
			}
			for _, w := range want {
				if !strings.Contains(view(m), w+" ") {
					t.Errorf("page is missing %q whole:\n%s", w, view(m))
				}
			}
		})
	}
}
