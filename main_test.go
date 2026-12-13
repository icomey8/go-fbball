package main

import (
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
	if !strings.Contains(got, "Matchups: coming soon.") {
		t.Errorf("after tab, view = %q, want the Matchups placeholder", got)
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
	got := view(press(newTestModel(), digitKey('3')))
	if !strings.Contains(got, "My Roster: coming soon.") {
		t.Errorf("after 3, view = %q, want the My Roster placeholder", got)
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
