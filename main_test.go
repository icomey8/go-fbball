package main

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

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

func view(m tea.Model) string { return ansi.Strip(m.View().Content) }

func TestStandingsShowLoadingThenTeamsBySeed(t *testing.T) {
	m := openTab(newTestModel(), "Standings")
	if got := view(m); !strings.Contains(got, "Loading standings...") {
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
	next, _ := openTab(newTestModel(), "Standings").Update(result[espn.League]{done: true, err: espn.ErrUnauthorized})
	if got := view(next); !strings.Contains(got, "Could not load standings") {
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

// press sends each key to m in order and returns the resulting model.
func press(m tea.Model, keys ...tea.KeyPressMsg) tea.Model {
	for _, k := range keys {
		m, _ = m.Update(k)
	}
	return m
}

func openTab(m tea.Model, title string) tea.Model {
	for i, t := range tabs {
		if t.title == title {
			digit := rune('1' + i)
			return press(m, tea.KeyPressMsg{Code: digit, Text: string(digit)})
		}
	}
	panic("no tab titled " + title)
}

func TestTabBarOrderOpensOnMyMatchup(t *testing.T) {
	var m tea.Model = newTestModel()
	bar := strings.Fields(strings.SplitN(view(m), "\n", 2)[0])
	if got, want := strings.Join(bar, " "), "My Matchup My Roster Free Agents Matchups Standings"; got != want {
		t.Errorf("tab bar = %q, want %q", got, want)
	}

	m, _ = m.Update(result[espn.League]{done: true, val: espn.League{Teams: []espn.Team{team(myTeam, 1, "My Team", "{ME}")}}})
	m, _ = m.Update(result[[]espn.Matchup]{done: true, val: []espn.Matchup{{Home: side(myTeam, 1)}}})
	if got := view(m); !strings.Contains(got, "Bye this week") {
		t.Errorf("with no key pressed, view = %q, want the My Matchup tab", got)
	}
}

func TestTabMovesToMyRoster(t *testing.T) {
	m, _ := newTestModel().Update(result[espn.League]{done: true, val: espn.League{Teams: []espn.Team{team(myTeam, 1, "My Team", "{ME}")}}})
	m, _ = m.Update(result[[]espn.Matchup]{done: true, val: []espn.Matchup{{Home: side(myTeam, 1)}}})
	got := view(press(m, tabKey))
	if !strings.Contains(got, "Loading roster...") {
		t.Errorf("after tab, view = %q, want the My Roster tab loading", got)
	}
	if strings.Contains(got, "Bye this week") {
		t.Errorf("after tab, my matchup is still showing:\n%s", got)
	}
}

func TestShiftTabFromMyMatchupWrapsToStandings(t *testing.T) {
	m, _ := newTestModel().Update(result[espn.League]{done: true, val: espn.League{Teams: []espn.Team{team(1, 1, "First Place", "{ME}")}}})
	got := view(press(m, shiftTabKey))
	if !strings.Contains(got, "Streak") || !strings.Contains(got, "First Place") {
		t.Errorf("after shift+tab, view = %q, want the Standings tab", got)
	}
}

func TestDigitJumpsToTab(t *testing.T) {
	m, _ := newTestModel().Update(result[espn.League]{done: true, val: espn.League{}})
	got := view(openTab(m, "Free Agents"))
	if !strings.Contains(got, "Loading free agents...") {
		t.Errorf("view = %q, want the Free Agents tab loading", got)
	}
}

func TestStandingsArrivingOnAnotherTabShowAfterSwitchingBack(t *testing.T) {
	m := press(openTab(newTestModel(), "Standings"), tabKey)
	m, _ = m.Update(result[espn.League]{done: true, val: espn.League{Teams: []espn.Team{team(1, 1, "First Place", "{ME}")}}})
	if got := view(m); strings.Contains(got, "First Place") {
		t.Fatalf("after tab from Standings, view = %q, want it wrapped to another tab", got)
	}
	got := view(press(m, shiftTabKey))
	if !strings.Contains(got, "First Place") {
		t.Errorf("back on Standings, view = %q, want the team that arrived meanwhile", got)
	}
}

func TestLeagueStartsMatchupsFetch(t *testing.T) {
	_, cmd := newTestModel().Update(result[espn.League]{done: true, val: espn.League{}})
	if cmd == nil {
		t.Fatal("league arrived but Update returned no command, want the matchups fetch")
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
	got := view(openTab(m, "Matchups"))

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
	got := view(openTab(m, "Matchups"))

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
		t.Error("league failed but Update returned a command, want no matchups fetch")
	}
	got := view(openTab(m, "Matchups"))
	if !strings.Contains(got, espn.ErrUnauthorized.Error()) || strings.Contains(got, "Loading") {
		t.Fatalf("view = %q, want the league error and no loading line", got)
	}
}

func entry(slot int, name string, proTeam int, injury string) espn.RosterEntry {
	e := espn.RosterEntry{LineupSlotID: slot}
	e.PlayerPoolEntry.Player = espn.Player{FullName: name, ProTeamID: proTeam, InjuryStatus: injury}
	return e
}

const myTeam = 4

func rosterTab(t *testing.T, rosters ...espn.TeamRoster) string {
	t.Helper()
	m, cmd := newTestModel().Update(result[espn.League]{done: true, val: espn.League{Teams: []espn.Team{
		team(1, 1, "Their Team", "{THEM}"),
		team(myTeam, 2, "My Team", "{ME}"),
	}}})
	if cmd == nil {
		t.Fatal("league arrived but no roster fetch started")
	}
	m, _ = m.Update(result[[]espn.TeamRoster]{done: true, val: rosters})
	return view(openTab(m, "My Roster"))
}

func myRoster(entries ...espn.RosterEntry) espn.TeamRoster {
	r := espn.TeamRoster{TeamID: myTeam}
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

func TestRosterColorsSlotsByPositionGroup(t *testing.T) {
	m, _ := newTestModel().Update(result[espn.League]{done: true, val: espn.League{Teams: []espn.Team{team(myTeam, 1, "My Team", "{ME}")}}})
	m, _ = m.Update(result[[]espn.TeamRoster]{done: true, val: []espn.TeamRoster{myRoster(
		entry(0, "Point Guy", 1, "ACTIVE"),
		entry(5, "Combo Guard", 1, "ACTIVE"),
		entry(4, "Center Guy", 1, "ACTIVE"),
	)}})
	raw := openTab(m, "My Roster").View().Content
	slotStyle := func(name string) string {
		row := lineWith(raw, name)
		if !strings.HasPrefix(row, "\x1b[") {
			t.Fatalf("row %q does not start with a color", row)
		}
		return row[:strings.IndexByte(row, 'm')+1]
	}
	if pg, g := slotStyle("Point Guy"), slotStyle("Combo Guard"); pg != g {
		t.Errorf("PG and G are both guards but are styled %q and %q", pg, g)
	}
	if pg, c := slotStyle("Point Guy"), slotStyle("Center Guy"); pg == c {
		t.Errorf("PG and C share the style %q, want different colors", pg)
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
	got := view(openTab(m, "My Roster"))
	if !strings.Contains(got, espn.ErrUnauthorized.Error()) || strings.Contains(got, "Loading") {
		t.Errorf("view = %q, want the league error and no loading line", got)
	}
}

func lineWith(s, sub string) string {
	for _, line := range strings.Split(s, "\n") {
		if strings.Contains(line, sub) {
			return line
		}
	}
	return ""
}

func freeAgent(name string, pos, proTeam int, owned float64, splits ...espn.StatSplit) espn.PoolPlayer {
	return espn.PoolPlayer{Player: espn.Player{
		FullName: name, DefaultPositionID: pos, ProTeamID: proTeam,
		Ownership: espn.Ownership{PercentOwned: owned}, Stats: splits,
	}}
}

// split is a split with at least one game played (stat 42 is GP).
func split(id string, avg float64) espn.StatSplit {
	return espn.StatSplit{ID: id, AppliedAverage: avg, Stats: espn.StatLine{42: 1}}
}

func freeAgentsTab(t *testing.T, players ...espn.PoolPlayer) string {
	t.Helper()
	m, cmd := newTestModel().Update(result[espn.League]{done: true, val: espn.League{SeasonID: 2027}})
	if cmd == nil {
		t.Fatal("league arrived but no free agents fetch started")
	}
	m, _ = m.Update(result[[]espn.PoolPlayer]{done: true, val: players})
	return view(openTab(m, "Free Agents"))
}

func TestFreeAgentsListInGivenOrderWithSeasonAverage(t *testing.T) {
	got := freeAgentsTab(t,
		freeAgent("Most Owned", 1, 13, 71.56, split("002026", 32.5), split("002027", 29.7), split("102027", 36.0)),
		freeAgent("Less Owned", 5, 2, 8.4, split("002027", 12.3)),
	)
	most, less := strings.Index(got, "Most Owned"), strings.Index(got, "Less Owned")
	if most < 0 || less < 0 || most > less {
		t.Fatalf("want Most Owned above Less Owned:\n%s", got)
	}
	row := strings.Fields(lineWith(got, "Most Owned"))
	if want := []string{"Most", "Owned", "PG", "LAL", "71.6%", "29.7"}; strings.Join(row, " ") != strings.Join(want, " ") {
		t.Errorf("row = %v, want %v (this season's average, not last season's or the projection)", row, want)
	}
	if row := strings.Fields(lineWith(got, "Less Owned")); strings.Join(row, " ") != "Less Owned C BOS 8.4% 12.3" {
		t.Errorf("row = %v, want position C, team BOS, owned and average", row)
	}
}

func TestFreeAgentWithoutSeasonGamesShowsDash(t *testing.T) {
	got := freeAgentsTab(t,
		freeAgent("Rookie Guy", 3, 9, 1.0, split("002026", 20), split("102027", 15)),
		freeAgent("Sidelined Guy", 3, 9, 1.0, espn.StatSplit{ID: "002027"}),
	)
	for _, name := range []string{"Rookie Guy", "Sidelined Guy"} {
		row := strings.Fields(lineWith(got, name))
		if len(row) == 0 || row[len(row)-1] != "-" {
			t.Errorf("row = %v, want the average column to be -", row)
		}
	}
}

const today = 30

// jan2 is noon UTC on Jan 2, so it reads "Jan 02" in nearly every time zone.
const jan2 = 1767355200000

const day = 24 * 60 * 60 * 1000

func leg(typeID, playerID, from, to, forTeam int) espn.ActivityMessage {
	return espn.ActivityMessage{MessageTypeID: typeID, TargetID: playerID, From: from, To: to, For: forTeam}
}

// activityModel is the Free Agents tab after the league and one free agent
// arrive, with activity and players still loading.
func activityModel(t *testing.T) tea.Model {
	t.Helper()
	teams := []espn.Team{team(3, 1, "Third", "{THEM}"), team(myTeam, 2, "Mine", "{ME}"), team(7, 3, "Seventh", "{OTHER}")}
	teams[0].Abbrev, teams[1].Abbrev, teams[2].Abbrev = "THR", "ME", "SEV"
	m, _ := newTestModel().Update(result[espn.League]{done: true, val: espn.League{SeasonID: 2027, Teams: teams}})
	m, _ = m.Update(result[[]espn.PoolPlayer]{done: true, val: []espn.PoolPlayer{freeAgent("Pickup Option", 1, 13, 50)}})
	return openTab(m, "Free Agents")
}

func activityLines(got string) []string {
	_, section, ok := strings.Cut(got, "Recent activity\n")
	if !ok {
		return nil
	}
	var lines []string
	for _, line := range strings.Split(section, "\n") {
		if strings.Contains(line, "tab/shift+tab") {
			break
		}
		if line = strings.Join(strings.Fields(line), " "); line != "" {
			lines = append(lines, line)
		}
	}
	return lines
}

func TestFreeAgentsShowRecentActivityNewestFirst(t *testing.T) {
	m := activityModel(t)
	m, _ = m.Update(result[map[int]string]{done: true, val: map[int]string{
		10: "Added Guy", 11: "Dropped Guy", 12: "Room Maker", 20: "Traded Away", 21: "Traded Back",
	}})
	m, _ = m.Update(result[[]espn.Activity]{done: true, val: []espn.Activity{
		{Date: jan2 + day, Messages: []espn.ActivityMessage{leg(178, 10, 0, myTeam, 0), leg(179, 11, 0, myTeam, 0)}},
		{Date: jan2, Messages: []espn.ActivityMessage{leg(244, 20, myTeam, 7, 0), leg(244, 21, 7, myTeam, 0)}},
		{Date: jan2, Messages: []espn.ActivityMessage{leg(239, 12, 12, -1, 3), leg(180, 99, 0, 42, 0)}},
	}})
	got := view(m)

	if !strings.Contains(got, "Pickup Option") {
		t.Errorf("free agents are missing above the activity:\n%s", got)
	}
	want := []string{
		"Jan 03 ME ADDED Added Guy",
		"Jan 03 ME DROPPED Dropped Guy",
		"Jan 02 ME TRADED Traded Away",
		"Jan 02 SEV TRADED Traded Back",
		"Jan 02 THR DROPPED Room Maker",
		"Jan 02 T42 ADDED -",
	}
	if lines := activityLines(got); strings.Join(lines, "\n") != strings.Join(want, "\n") {
		t.Errorf("activity lines:\n%s\nwant:\n%s", strings.Join(lines, "\n"), strings.Join(want, "\n"))
	}
}

func TestRecentActivityStopsAtTenLines(t *testing.T) {
	m := activityModel(t)
	m, _ = m.Update(result[map[int]string]{done: true, val: map[int]string{}})
	var activity []espn.Activity
	for i := range 6 {
		activity = append(activity, espn.Activity{Date: jan2 - int64(i)*day, Messages: []espn.ActivityMessage{
			leg(178, i, 0, myTeam, 0), leg(179, i, 0, myTeam, 0),
		}})
	}
	m, _ = m.Update(result[[]espn.Activity]{done: true, val: activity})
	if lines := activityLines(view(m)); len(lines) != 10 {
		t.Errorf("got %d activity lines, want 10:\n%s", len(lines), strings.Join(lines, "\n"))
	}
}

func TestActivityOrPlayersErrorStillShowsFreeAgents(t *testing.T) {
	tests := []struct {
		name string
		msgs []tea.Msg
		want string
	}{
		{"activity failed", []tea.Msg{
			result[map[int]string]{done: true, val: map[int]string{}},
			result[[]espn.Activity]{done: true, err: espn.ErrUnauthorized},
		}, "Could not load recent activity"},
		{"players failed", []tea.Msg{
			result[map[int]string]{done: true, err: espn.ErrUnauthorized},
			result[[]espn.Activity]{done: true, val: []espn.Activity{{Date: jan2, Messages: []espn.ActivityMessage{leg(178, 1, 0, myTeam, 0)}}}},
		}, "Could not load player names"},
		{"still loading", nil, "Loading recent activity..."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := activityModel(t)
			for _, msg := range tt.msgs {
				m, _ = m.Update(msg)
			}
			got := view(m)
			if !strings.Contains(got, "Pickup Option") {
				t.Errorf("free agents are hidden:\n%s", got)
			}
			if !strings.Contains(got, tt.want) {
				t.Errorf("view is missing %q:\n%s", tt.want, got)
			}
		})
	}
}

func lineupSide(teamID int, live float64, players []espn.RosterEntry, week map[string]float64) espn.MatchupSide {
	s := side(teamID, live)
	for i, e := range players {
		e.PlayerID = teamID*100 + i
		s.RosterForCurrentScoringPeriod.Entries = append(s.RosterForCurrentScoringPeriod.Entries, e)
		if pts, ok := week[e.PlayerPoolEntry.Player.FullName]; ok {
			w := espn.RosterEntry{PlayerID: e.PlayerID}
			w.PlayerPoolEntry.AppliedStatTotal = pts
			s.RosterForMatchupPeriod.Entries = append(s.RosterForMatchupPeriod.Entries, w)
		}
	}
	return s
}

func scoredToday(s espn.MatchupSide, total float64, points map[string]float64) espn.MatchupSide {
	s.PointsByScoringPeriod = map[int]float64{today - 1: 999, today: total}
	for i, e := range s.RosterForCurrentScoringPeriod.Entries {
		s.RosterForCurrentScoringPeriod.Entries[i].PlayerPoolEntry.AppliedStatTotal = points[e.PlayerPoolEntry.Player.FullName]
	}
	return s
}

func myMatchupModel(t *testing.T, matchups ...espn.Matchup) tea.Model {
	t.Helper()
	m, cmd := newTestModel().Update(result[espn.League]{done: true, val: espn.League{ScoringPeriodID: today, Teams: []espn.Team{
		team(1, 1, "Their Team", "{THEM}"),
		team(myTeam, 2, "My Team", "{ME}"),
		team(7, 3, "Other Team", "{OTHER}"),
		team(8, 4, "Another Team", "{OTHER}"),
	}}})
	if cmd == nil {
		t.Fatal("league arrived but no matchups fetch started")
	}
	m, _ = m.Update(result[[]espn.Matchup]{done: true, val: matchups})
	return openTab(m, "My Matchup")
}

func myMatchupTab(t *testing.T, matchups ...espn.Matchup) string {
	t.Helper()
	return view(myMatchupModel(t, matchups...))
}

func awayMatchups() []espn.Matchup {
	other := side(8, 10)
	away := scoredToday(lineupSide(myTeam, 843, []espn.RosterEntry{
		entry(12, "My Bench Guy", 1, "ACTIVE"),
		entry(0, "My Point Guy", 1, "ACTIVE"),
		entry(4, "My Center With A Very Long Name", 1, "ACTIVE"),
	}, map[string]float64{"My Point Guy": 301.5, "My Center With A Very Long Name": 120}),
		42.5, map[string]float64{"My Point Guy": 12.5, "My Center With A Very Long Name": 30, "My Bench Guy": 4})
	home := scoredToday(lineupSide(1, 812.5, []espn.RosterEntry{
		entry(1, "Their Shooting Guy", 1, "ACTIVE"),
		entry(0, "Their Point Guy", 1, "ACTIVE"),
	}, map[string]float64{"Their Point Guy": 200, "Their Shooting Guy": 99.5}),
		27.5, map[string]float64{"Their Point Guy": 20, "Their Shooting Guy": 7.5})
	return []espn.Matchup{{Home: side(7, 5), Away: &other}, {Home: home, Away: &away}}
}

func scoreHeader(t *testing.T, got string) []string {
	t.Helper()
	lines := strings.Split(got, "\n")
	for i, line := range lines {
		if strings.Contains(line, "My Team") && i+3 <= len(lines) {
			return lines[i : i+3]
		}
	}
	t.Fatalf("no score header with My Team:\n%s", got)
	return nil
}

func checkScores(t *testing.T, got, mode string, header []string, rows [][2]string) {
	t.Helper()
	if line := lineWith(got, " · "); !strings.HasPrefix(line, mode+" · ") {
		t.Errorf("mode line = %q, want it to start with %q:\n%s", line, mode, got)
	}
	for i, line := range scoreHeader(t, got) {
		if h := strings.Join(strings.Fields(line), " "); h != header[i] {
			t.Errorf("header line %d = %q, want %q:\n%s", i, h, header[i], got)
		}
	}
	words := func(s string) string { return strings.Join(strings.Fields(s), " ") }
	shown := map[[2]string]bool{}
	for _, line := range strings.Split(got, "\n") {
		if mine, theirs, ok := strings.Cut(line, "│"); ok {
			shown[[2]string{words(mine), words(theirs)}] = true
		}
	}
	for _, row := range rows {
		if !shown[row] {
			t.Errorf("no row %q │ %q:\n%s", row[0], row[1], got)
		}
	}
}

var (
	todayRows = [][2]string{
		{"PG My Point Guy 12.5", "PG Their Point Guy 20.0"},
		{"C My Center With A Very Long 30.0", "SG Their Shooting Guy 7.5"},
		{"BE My Bench Guy 4.0", ""},
	}
	weekRows = [][2]string{
		{"PG My Point Guy 301.5", "PG Their Point Guy 200.0"},
		{"C My Center With A Very Long 120.0", "SG Their Shooting Guy 99.5"},
		{"BE My Bench Guy -", ""},
	}
	awayHeader    = []string{"My Team vs Their Team", "Week 843.0 - 812.5", "Today 42.5 - 27.5"}
	wKey          = tea.KeyPressMsg{Code: 'w', Text: "w"}
	releaseEvents = tea.KeyboardEnhancementsMsg{Flags: ansi.KittyDisambiguateEscapeCodes | ansi.KittyReportEventTypes}
)

func TestMyMatchupShowsTodayWithMyTeamOnTheLeftWhenAway(t *testing.T) {
	got := myMatchupTab(t, awayMatchups()...)

	checkScores(t, got, "Player points: today", awayHeader, todayRows)
	week, day := scoreHeader(t, got)[1], scoreHeader(t, got)[2]
	if strings.Index(week, " - ") != strings.Index(day, " - ") || len(week) != len(day) {
		t.Errorf("scores do not line up:\n%s\n%s", week, day)
	}
	if cols := strings.Fields(lineWith(got, "Slot")); cols[len(cols)-1] != "Today" {
		t.Errorf("column header = %v, want it to end with Today", cols)
	}
	if pg, c, be := strings.Index(got, "My Point Guy"), strings.Index(got, "My Center"), strings.Index(got, "My Bench Guy"); !(pg < c && c < be) {
		t.Errorf("want my players in slot order PG, C, BE:\n%s", got)
	}
	if strings.Contains(got, "Other Team") {
		t.Errorf("a matchup I am not in is showing:\n%s", got)
	}
	for _, line := range strings.Split(got, "\n") {
		if n := len([]rune(line)); n > 100 {
			t.Errorf("line is %d columns, want at most 100: %q", n, line)
		}
	}
}

func TestMyMatchupShowsWeekWhileWIsHeld(t *testing.T) {
	m, _ := myMatchupModel(t, awayMatchups()...).Update(releaseEvents)
	got := view(m)
	if !strings.Contains(got, "hold w") {
		t.Errorf("want a hint to hold w:\n%s", got)
	}
	before := strings.Join(scoreHeader(t, got), "\n")
	for i := 1; i <= 2; i++ {
		m = press(m, wKey)
		got := view(m)
		checkScores(t, got, "Player points: week", awayHeader, weekRows)
		if cols := strings.Fields(lineWith(got, "Slot")); cols[len(cols)-1] != "Week" {
			t.Errorf("after press %d, column header = %v, want it to end with Week", i, cols)
		}
		if h := strings.Join(scoreHeader(t, got), "\n"); h != before {
			t.Errorf("after press %d, header changed from\n%s\nto\n%s", i, before, h)
		}
	}

	m, _ = m.Update(tea.KeyReleaseMsg{Code: 'w'})
	checkScores(t, view(m), "Player points: today", awayHeader, todayRows)
}

func TestMyMatchupWTogglesWeekWithoutReleaseEvents(t *testing.T) {
	m := myMatchupModel(t, awayMatchups()...)
	if got := view(m); !strings.Contains(got, "w: toggle week") {
		t.Errorf("want a hint that w toggles the week:\n%s", got)
	}
	m = press(m, wKey)
	checkScores(t, view(m), "Player points: week", awayHeader, weekRows)
	m = press(m, wKey)
	checkScores(t, view(m), "Player points: today", awayHeader, todayRows)
}

func TestMyMatchupShowsBye(t *testing.T) {
	m := myMatchupModel(t, espn.Matchup{Home: scoredToday(
		lineupSide(myTeam, 42, []espn.RosterEntry{entry(0, "My Point Guy", 1, "ACTIVE")}, map[string]float64{"My Point Guy": 42}),
		6, map[string]float64{"My Point Guy": 6},
	)})
	for _, c := range []struct {
		mode, row string
	}{
		{"Player points: today", "PG My Point Guy 6.0"},
		{"Player points: week", "PG My Point Guy 42.0"},
	} {
		got := view(m)
		checkScores(t, got, c.mode, []string{"My Team Bye this week", "Week 42.0", "Today 6.0"}, nil)
		if row := strings.Join(strings.Fields(lineWith(got, "My Point Guy")), " "); row != c.row {
			t.Errorf("row = %q, want %q", row, c.row)
		}
		m = press(m, wKey)
	}
}

func TestMyMatchupShowsLeagueError(t *testing.T) {
	m, _ := newTestModel().Update(result[espn.League]{done: true, err: espn.ErrUnauthorized})
	got := view(openTab(m, "My Matchup"))
	if !strings.Contains(got, espn.ErrUnauthorized.Error()) || strings.Contains(got, "Loading") {
		t.Errorf("view = %q, want the league error and no loading line", got)
	}
}
