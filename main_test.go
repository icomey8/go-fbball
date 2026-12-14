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

// view returns the screen as plain text, without colors.
func view(m tea.Model) string { return ansi.Strip(m.View().Content) }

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
	for _, title := range []string{"Standings", "Matchups", "My Roster", "Free Agents", "My Matchup"} {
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

func TestShiftTabFromStandingsWrapsToMyMatchup(t *testing.T) {
	m, _ := newTestModel().Update(result[espn.League]{done: true, val: espn.League{Teams: []espn.Team{team(myTeam, 1, "My Team", "{ME}")}}})
	m, _ = m.Update(result[[]espn.Matchup]{done: true, val: []espn.Matchup{{Home: side(myTeam, 1)}}})
	got := view(press(m, shiftTabKey))
	if !strings.Contains(got, "Bye this week") {
		t.Errorf("after shift+tab, view = %q, want the My Matchup tab", got)
	}
}

func TestDigitJumpsToTab(t *testing.T) {
	m, _ := newTestModel().Update(result[espn.League]{done: true, val: espn.League{}})
	got := view(press(m, digitKey('4')))
	if !strings.Contains(got, "Loading free agents...") {
		t.Errorf("after 4, view = %q, want the Free Agents tab loading", got)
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
		t.Error("league failed but Update returned a command, want no matchups fetch")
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
	return view(press(m, digitKey('3')))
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
	raw := press(m, digitKey('3')).View().Content
	// slotStyle is the escape sequence that starts the row's slot label.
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
	got := view(press(m, digitKey('3')))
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

func split(id string, avg float64) espn.StatSplit { return espn.StatSplit{ID: id, AppliedAverage: avg} }

func freeAgentsTab(t *testing.T, players ...espn.PoolPlayer) string {
	t.Helper()
	m, cmd := newTestModel().Update(result[espn.League]{done: true, val: espn.League{SeasonID: 2027}})
	if cmd == nil {
		t.Fatal("league arrived but no free agents fetch started")
	}
	m, _ = m.Update(result[[]espn.PoolPlayer]{done: true, val: players})
	return view(press(m, digitKey('4')))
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

func TestFreeAgentWithoutSeasonSplitShowsDash(t *testing.T) {
	got := freeAgentsTab(t, freeAgent("Rookie Guy", 3, 9, 1.0, split("002026", 20), split("102027", 15)))
	row := strings.Fields(lineWith(got, "Rookie Guy"))
	if len(row) == 0 || row[len(row)-1] != "-" {
		t.Errorf("row = %v, want the average column to be -", row)
	}
}

// lineupSide is one side of a matchup: players is today's lineup, and week
// maps a player's name to their points for the week. Player ids are the
// players' indexes in the lineup, offset by teamID so they differ across teams.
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

func myMatchupTab(t *testing.T, matchups ...espn.Matchup) string {
	t.Helper()
	m, cmd := newTestModel().Update(result[espn.League]{done: true, val: espn.League{Teams: []espn.Team{
		team(1, 1, "Their Team", "{THEM}"),
		team(myTeam, 2, "My Team", "{ME}"),
		team(7, 3, "Other Team", "{OTHER}"),
		team(8, 4, "Another Team", "{OTHER}"),
	}}})
	if cmd == nil {
		t.Fatal("league arrived but no matchups fetch started")
	}
	m, _ = m.Update(result[[]espn.Matchup]{done: true, val: matchups})
	return view(press(m, digitKey('5')))
}

func TestMyMatchupPutsMyTeamOnTheLeftWhenAway(t *testing.T) {
	other, away := side(8, 10), lineupSide(myTeam, 843, []espn.RosterEntry{
		entry(12, "My Bench Guy", 1, "ACTIVE"),
		entry(0, "My Point Guy", 1, "ACTIVE"),
		entry(4, "My Center With A Very Long Name", 1, "ACTIVE"),
	}, map[string]float64{"My Point Guy": 301.5, "My Center With A Very Long Name": 120})
	home := lineupSide(1, 812.5, []espn.RosterEntry{
		entry(1, "Their Shooting Guy", 1, "ACTIVE"),
		entry(0, "Their Point Guy", 1, "ACTIVE"),
	}, map[string]float64{"Their Point Guy": 200, "Their Shooting Guy": 99.5})
	got := myMatchupTab(t,
		espn.Matchup{Home: side(7, 5), Away: &other},
		espn.Matchup{Home: home, Away: &away},
	)

	if header := strings.Join(strings.Fields(lineWith(got, "843.0")), " "); header != "My Team 843.0 - 812.5 Their Team" {
		t.Fatalf("header = %q, want my team and score first:\n%s", header, got)
	}
	want := [][2][]string{
		{{"PG", "My", "Point", "Guy", "301.5"}, {"PG", "Their", "Point", "Guy", "200.0"}},
		{{"C", "My", "Center", "With", "A", "Very", "Long", "120.0"}, {"SG", "Their", "Shooting", "Guy", "99.5"}},
		{{"BE", "My", "Bench", "Guy", "-"}, nil},
	}
	for _, w := range want {
		row := lineWith(got, w[0][1]+" "+w[0][2])
		mine, theirs, ok := strings.Cut(row, "│")
		if !ok {
			t.Fatalf("row %q has no column divider:\n%s", row, got)
		}
		if g := strings.Fields(mine); strings.Join(g, " ") != strings.Join(w[0], " ") {
			t.Errorf("left cell = %v, want %v", g, w[0])
		}
		if g := strings.Fields(theirs); strings.Join(g, " ") != strings.Join(w[1], " ") {
			t.Errorf("right cell = %v, want %v", g, w[1])
		}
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

func TestMyMatchupShowsBye(t *testing.T) {
	got := myMatchupTab(t, espn.Matchup{Home: lineupSide(myTeam, 42, []espn.RosterEntry{entry(0, "My Point Guy", 1, "ACTIVE")}, map[string]float64{"My Point Guy": 42})})
	if header := strings.Join(strings.Fields(lineWith(got, "My Team")), " "); header != "My Team 42.0 Bye this week" {
		t.Errorf("header = %q, want my score and the bye:\n%s", header, got)
	}
	if row := strings.Join(strings.Fields(lineWith(got, "My Point Guy")), " "); row != "PG My Point Guy 42.0" {
		t.Errorf("row = %q, want my player alone with week points", row)
	}
}

func TestMyMatchupShowsLeagueError(t *testing.T) {
	m, _ := newTestModel().Update(result[espn.League]{done: true, err: espn.ErrUnauthorized})
	got := view(press(m, digitKey('5')))
	if !strings.Contains(got, espn.ErrUnauthorized.Error()) || strings.Contains(got, "Loading") {
		t.Errorf("view = %q, want the league error and no loading line", got)
	}
}
