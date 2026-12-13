package main

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"fbball_tui/espn"
)

func newTestModel() model {
	return model{client: espn.NewClient(espn.Credentials{SWID: "{ME}"}, 2027)}
}

func team(id, seed int, name, owner string) espn.Team {
	t := espn.Team{ID: id, PlayoffSeed: seed, Name: name, Owners: []string{owner}}
	t.Record.Overall = espn.Record{Wins: 5 - seed, Losses: seed, StreakLength: 2, StreakType: "WIN"}
	return t
}

func view(m tea.Model) string { return m.View().Content }

func TestStandingsShowLoadingThenTeamsBySeed(t *testing.T) {
	m := newTestModel()
	if got := view(m); !strings.Contains(got, "Loading") {
		t.Fatalf("before data arrives, view = %q, want a loading line", got)
	}

	next, _ := m.Update(result[espn.League]{done: true, val: espn.League{Teams: []espn.Team{
		team(1, 3, "Third Place", "{THEM}"),
		team(4, 1, "First Place", "{ME}"),
		team(2, 2, "Second Place", "{OTHER}"),
	}}})
	got := view(next)

	first, second, third := strings.Index(got, "First Place"), strings.Index(got, "Second Place"), strings.Index(got, "Third Place")
	if first < 0 || !(first < second && second < third) {
		t.Fatalf("teams not listed in seed order:\n%s", got)
	}
	for _, line := range strings.Split(got, "\n") {
		mine := strings.HasPrefix(line, ">")
		if mine != strings.Contains(line, "First Place") {
			t.Errorf("only my team's row should start with '>', got line %q", line)
		}
	}
	if !strings.Contains(got, "4-1-0") || !strings.Contains(got, "W2") {
		t.Errorf("first place row is missing its record or streak:\n%s", got)
	}
}

func TestStandingsShowLoadError(t *testing.T) {
	next, _ := newTestModel().Update(result[espn.League]{done: true, err: espn.ErrUnauthorized})
	if got := view(next); !strings.Contains(got, espn.ErrUnauthorized.Error()) {
		t.Fatalf("view = %q, want the load error", got)
	}
}

func TestQuitKeys(t *testing.T) {
	for _, key := range []tea.KeyPressMsg{{Code: 'q', Text: "q"}, {Code: tea.KeyEscape}, {Code: 'c', Mod: tea.ModCtrl}} {
		_, cmd := newTestModel().Update(key)
		if cmd == nil {
			t.Fatalf("%q returned no command, want quit", key.String())
		}
		if _, ok := cmd().(tea.QuitMsg); !ok {
			t.Errorf("%q did not quit", key.String())
		}
	}
}

var (
	tabKey      = tea.KeyPressMsg{Code: tea.KeyTab}
	shiftTabKey = tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModShift}
)

func digitKey(r rune) tea.KeyPressMsg { return tea.KeyPressMsg{Code: r, Text: string(r)} }

// press sends each key to m in order and returns the resulting model.
func press(m tea.Model, keys ...tea.KeyPressMsg) tea.Model {
	for _, k := range keys {
		m, _ = m.Update(k)
	}
	return m
}

func TestTabBarShowsEveryTitle(t *testing.T) {
	got := view(newTestModel())
	for _, title := range []string{"Standings", "Matchups", "My Roster", "Free Agents", "Activity"} {
		if !strings.Contains(got, title) {
			t.Errorf("tab bar is missing %q:\n%s", title, got)
		}
	}
}

func TestTabMovesToMatchups(t *testing.T) {
	m, _ := newTestModel().Update(result[espn.League]{done: true, val: espn.League{Teams: []espn.Team{team(1, 1, "First Place", "{ME}")}}})
	got := view(press(m, tabKey))
	if !strings.Contains(got, "Loading matchups...") {
		t.Errorf("after tab, view = %q, want the Matchups tab loading", got)
	}
	if strings.Contains(got, "First Place") {
		t.Errorf("after tab, standings are still showing:\n%s", got)
	}
}

func TestShiftTabFromStandingsWrapsToActivity(t *testing.T) {
	got := view(press(newTestModel(), shiftTabKey))
	if !strings.Contains(got, "Activity: coming soon.") {
		t.Errorf("after shift+tab, view = %q, want the Activity placeholder", got)
	}
}

func TestDigitJumpsToTab(t *testing.T) {
	got := view(press(newTestModel(), digitKey('4')))
	if !strings.Contains(got, "Free Agents: coming soon.") {
		t.Errorf("after 4, view = %q, want the Free Agents placeholder", got)
	}
}

func TestStandingsArrivingOnAnotherTabShowAfterSwitchingBack(t *testing.T) {
	m := press(newTestModel(), tabKey)
	m, _ = m.Update(result[espn.League]{done: true, val: espn.League{Teams: []espn.Team{team(1, 1, "First Place", "{ME}")}}})
	got := view(press(m, shiftTabKey))
	if !strings.Contains(got, "First Place") {
		t.Errorf("back on Standings, view = %q, want the team that arrived meanwhile", got)
	}
}

func TestLeagueStartsScoreboardFetch(t *testing.T) {
	_, cmd := newTestModel().Update(result[espn.League]{done: true, val: espn.League{}})
	if cmd == nil {
		t.Fatal("league arrived but Update returned no command, want the scoreboard fetch")
	}
}

func side(teamID int, live float64) espn.MatchupSide {
	return espn.MatchupSide{TeamID: teamID, TotalPointsLive: live}
}

func TestMatchupsShowEveryMatchupAndMarkMine(t *testing.T) {
	names := []string{"Alpha", "Bravo", "Charlie", "Delta", "Echo", "Foxtrot", "Golf", "Hotel", "India", "Juliet"}
	league := espn.League{}
	for i, n := range names {
		owner := "{OTHER}"
		if n == "Foxtrot" {
			owner = "{ME}"
		}
		league.Teams = append(league.Teams, team(i+1, i+1, n, owner))
	}
	var matchups []espn.Matchup
	for i := 0; i < 5; i++ {
		away := side(2*i+2, float64(i)+0.25)
		matchups = append(matchups, espn.Matchup{Home: side(2*i+1, 100+float64(i)+0.5), Away: &away})
	}

	m, _ := newTestModel().Update(result[espn.League]{done: true, val: league})
	m, _ = m.Update(result[[]espn.Matchup]{done: true, val: matchups})
	got := view(press(m, digitKey('2')))

	var rows []string
	for _, line := range strings.Split(got, "\n") {
		if strings.Contains(line, " - ") {
			rows = append(rows, line)
		}
	}
	if len(rows) != 5 {
		t.Fatalf("want 5 matchup rows, got %d:\n%s", len(rows), got)
	}
	for i, row := range rows {
		home, away := names[2*i], names[2*i+1]
		if !strings.Contains(row, home) || !strings.Contains(row, away) {
			t.Errorf("row %d = %q, want %s and %s", i, row, home, away)
		}
		if score := fmt.Sprintf("%.1f - %.1f", 100+float64(i)+0.5, float64(i)+0.25); !strings.Contains(strings.Join(strings.Fields(row), " "), score) {
			t.Errorf("row %d = %q, want score %q", i, row, score)
		}
		if mine := strings.HasPrefix(row, ">"); mine != strings.Contains(row, "Foxtrot") {
			t.Errorf("row %d = %q, only the row with my team, Foxtrot, should start with '>'", i, row)
		}
	}
}

func TestMatchupsShowByeAlone(t *testing.T) {
	league := espn.League{Teams: []espn.Team{team(1, 1, "Rested Team", "{OTHER}")}}
	m, _ := newTestModel().Update(result[espn.League]{done: true, val: league})
	m, _ = m.Update(result[[]espn.Matchup]{done: true, val: []espn.Matchup{{Home: side(1, 42)}}})
	got := view(press(m, digitKey('2')))

	if !strings.Contains(got, "Rested Team") || !strings.Contains(got, "42.0") {
		t.Fatalf("view = %q, want the bye team and its score", got)
	}
	if strings.Contains(got, " - ") {
		t.Errorf("bye row has an opponent separator:\n%s", got)
	}
}

func TestMatchupsShowLeagueLoadError(t *testing.T) {
	m, cmd := newTestModel().Update(result[espn.League]{done: true, err: espn.ErrUnauthorized})
	if cmd != nil {
		t.Error("league failed but Update returned a command, want no scoreboard fetch")
	}
	got := view(press(m, digitKey('2')))
	if !strings.Contains(got, espn.ErrUnauthorized.Error()) || strings.Contains(got, "Loading") {
		t.Fatalf("view = %q, want the league error and no loading line", got)
	}
}

func entry(slot int, name string, proTeam int, injury string) espn.RosterEntry {
	e := espn.RosterEntry{LineupSlotID: slot}
	e.PlayerPoolEntry.Player = espn.Player{FullName: name, ProTeamID: proTeam, InjuryStatus: injury}
	return e
}

// rosterTab returns the My Roster tab after a league where team 4 is mine
// and the given rosters have arrived.
func rosterTab(t *testing.T, rosters ...espn.TeamRoster) string {
	t.Helper()
	m, cmd := newTestModel().Update(result[espn.League]{done: true, val: espn.League{Teams: []espn.Team{
		team(1, 1, "Their Team", "{THEM}"),
		team(4, 2, "My Team", "{ME}"),
	}}})
	if cmd == nil {
		t.Fatal("league arrived but no roster fetch started")
	}
	m, _ = m.Update(result[[]espn.TeamRoster]{done: true, val: rosters})
	return view(press(m, digitKey('3')))
}

func myRoster(entries ...espn.RosterEntry) espn.TeamRoster {
	r := espn.TeamRoster{TeamID: 4}
	r.Roster.Entries = entries
	return r
}

func TestRosterListsStartersThenBenchThenIR(t *testing.T) {
	got := rosterTab(t, myRoster(
		entry(13, "Hurt Guy", 2, "OUT"),
		entry(12, "Bench Guy", 13, "ACTIVE"),
		entry(4, "Center Guy", 9, "ACTIVE"),
		entry(0, "Point Guy", 18, "ACTIVE"),
	))
	order := []string{"Point Guy", "Center Guy", "Bench Guy", "Hurt Guy"}
	for i := 1; i < len(order); i++ {
		prev, cur := strings.Index(got, order[i-1]), strings.Index(got, order[i])
		if prev < 0 || cur < 0 || prev > cur {
			t.Fatalf("want %v in that order:\n%s", order, got)
		}
	}
	for name, want := range map[string]string{"Point Guy": "PG", "Center Guy": "C", "Bench Guy": "BE", "Hurt Guy": "IR"} {
		if row := lineWith(got, name); !strings.HasPrefix(row, want+" ") {
			t.Errorf("row %q should start with slot %q", row, want)
		}
	}
	if row := lineWith(got, "Bench Guy"); !strings.Contains(row, "LAL") {
		t.Errorf("row %q is missing the pro team LAL", row)
	}
}

func TestRosterShowsInjuryLabel(t *testing.T) {
	got := rosterTab(t, myRoster(entry(0, "Healthy Guy", 1, "ACTIVE"), entry(1, "Sore Guy", 1, "DAY_TO_DAY")))
	if row := lineWith(got, "Sore Guy"); !strings.HasSuffix(strings.TrimSpace(row), "DTD") {
		t.Errorf("injured row %q should end with DTD", row)
	}
	if row := lineWith(got, "Healthy Guy"); !strings.HasSuffix(strings.TrimSpace(row), "ATL") {
		t.Errorf("healthy row %q should have no injury label", row)
	}
}

func TestRosterShowsOnlyMyTeam(t *testing.T) {
	theirs := espn.TeamRoster{TeamID: 1}
	theirs.Roster.Entries = []espn.RosterEntry{entry(0, "Their Guy", 1, "ACTIVE")}
	got := rosterTab(t, theirs, myRoster(entry(0, "My Guy", 1, "ACTIVE")))
	if !strings.Contains(got, "My Guy") || strings.Contains(got, "Their Guy") {
		t.Errorf("want only my team's players:\n%s", got)
	}
}

func TestRosterShowsLeagueError(t *testing.T) {
	m, _ := newTestModel().Update(result[espn.League]{done: true, err: espn.ErrUnauthorized})
	got := view(press(m, digitKey('3')))
	if !strings.Contains(got, espn.ErrUnauthorized.Error()) || strings.Contains(got, "Loading") {
		t.Errorf("view = %q, want the league error and no loading line", got)
	}
}

// lineWith returns the first line of s that contains sub, or "".
func lineWith(s, sub string) string {
	for _, line := range strings.Split(s, "\n") {
		if strings.Contains(line, sub) {
			return line
		}
	}
	return ""
}
