package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"fbball_tui/espn"
)

// fetchedAt is when every test fetch finished.
var fetchedAt = time.Date(2026, 12, 19, 20, 0, 0, 0, time.UTC)

func newTestModel() model {
	return model{client: espn.NewClient(espn.Credentials{SWID: "{ME}"}, 2027)}
}

func team(id, seed int, name, owner string) espn.Team {
	t := espn.Team{ID: id, PlayoffSeed: seed, Name: name, Owners: []string{owner}}
	t.Record.Overall = espn.Record{Wins: 5 - seed, Losses: seed, StreakLength: 2, StreakType: "WIN"}
	return t
}

// The screen opens with a blank line, then the tab bar, a blank line, and
// the status line.
const (
	headerRow      = 1
	statusRowIndex = 3
)

// view is the screen as plain text with the side margin taken off each line.
func view(m tea.Model) string {
	lines := strings.Split(ansi.Strip(m.View().Content), "\n")
	for i, l := range lines {
		lines[i] = strings.TrimPrefix(l, sideMargin)
	}
	return strings.Join(lines, "\n")
}

func TestEveryLineHasTheSideMarginAndFitsTheScreen(t *testing.T) {
	m, _ := newTestModel().Update(fetched[espn.League]{at: fetchedAt, val: espn.League{Settings: espn.Settings{Name: "Coom League"}}})
	lines := strings.Split(ansi.Strip(m.View().Content), "\n")
	if lines[0] != "" || lines[2] != "" {
		t.Errorf("rows 1 and 3 are %q and %q, want blank above and below the tab bar", lines[0], lines[2])
	}
	for _, line := range lines {
		if line != "" && !strings.HasPrefix(line, sideMargin) {
			t.Errorf("line %q starts at the terminal edge, want the %q margin", line, sideMargin)
		}
		if w := ansi.StringWidth(line); w > screenWidth-len(sideMargin) {
			t.Errorf("line %q is %d cells, want room for the right margin within %d", line, w, screenWidth)
		}
	}
}

func TestStandingsShowLoadingThenTeamsBySeed(t *testing.T) {
	m := openTab(newTestModel(), "Standings")
	if got := view(m); !strings.Contains(got, "Loading standings...") {
		t.Fatalf("before data arrives, view = %q, want a loading line", got)
	}

	next, _ := m.Update(fetched[espn.League]{at: fetchedAt, val: espn.League{Teams: []espn.Team{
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
	next, _ := openTab(newTestModel(), "Standings").Update(fetched[espn.League]{at: fetchedAt, err: espn.ErrUnauthorized})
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

// highlighted is the text of the header drawn on the orange #F5873B
// background, which marks the active tab.
func highlighted(m tea.Model) string {
	header := strings.Split(m.View().Content, "\n")[headerRow]
	match := regexp.MustCompile(`\x1b\[[0-9;]*48;2;245;135;59m([^\x1b]*)`).FindStringSubmatch(header)
	if match == nil {
		return ""
	}
	return words(match[1])
}

func headerAndFooter(m tea.Model) (header, footer string) {
	lines := strings.Split(strings.TrimSuffix(view(m), "\n"), "\n")
	return lines[headerRow], lines[len(lines)-1]
}

func TestTabBarOrderOpensOnMyMatchup(t *testing.T) {
	var m tea.Model = newTestModel()
	header, footer := headerAndFooter(m)
	if got, want := strings.Join(strings.Fields(header), " "), "1 My Matchup 2 My Roster 3 Free Agents 4 Matchups 5 Standings"; got != want {
		t.Errorf("tab bar = %q, want %q", got, want)
	}
	if got, want := strings.Join(strings.Fields(footer), " "), "tab next 1-5 jump r refresh q quit"; got != want {
		t.Errorf("footer = %q, want %q", got, want)
	}
	if got := highlighted(m); got != "1 My Matchup" {
		t.Errorf("highlighted tab = %q, want My Matchup", got)
	}
	if got := highlighted(press(m, tabKey)); got != "2 My Roster" {
		t.Errorf("after tab, highlighted tab = %q, want My Roster", got)
	}

	m, _ = m.Update(fetched[espn.League]{at: fetchedAt, val: espn.League{Teams: []espn.Team{team(myTeam, 1, "My Team", "{ME}")}}})
	m, _ = m.Update(fetched[[]espn.Matchup]{at: fetchedAt, val: []espn.Matchup{{Home: side(myTeam, 1)}}})
	if got := view(m); !strings.Contains(got, "Bye this week") {
		t.Errorf("with no key pressed, view = %q, want the My Matchup tab", got)
	}
}

func TestHeaderShowsLeagueAndWeekOnceLoadedIfTheyFit(t *testing.T) {
	league := func(name string) espn.League {
		l := espn.League{ScoringPeriodID: 58, Settings: espn.Settings{Name: name}}
		l.Status.CurrentMatchupPeriod = 9
		return l
	}
	for _, tc := range []struct {
		name string
		msg  tea.Msg
		want bool
	}{
		{"loading", nil, false},
		{"load failed", fetched[espn.League]{at: fetchedAt, err: espn.ErrUnauthorized}, false},
		{"loaded", fetched[espn.League]{at: fetchedAt, val: league("Coom League")}, true},
		{"loaded, no room", fetched[espn.League]{at: fetchedAt, val: league("The Extremely Long League Name")}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m, _ := newTestModel().Update(tc.msg)
			header, _ := headerAndFooter(m)
			switch {
			case tc.want && !strings.HasSuffix(header, " Coom League  Week 9 · Day 58 "):
				t.Errorf("header = %q, want the league and week at the end", header)
			case !tc.want && !strings.HasSuffix(strings.TrimRight(header, " "), " Standings"):
				t.Errorf("header = %q, want nothing after the tabs", header)
			}
			if w := ansi.StringWidth(header); w > appWidth || (tc.want && w != appWidth) {
				t.Errorf("header is %d cells, want the league and week flush with the %d-cell page edge", w, appWidth)
			}
		})
	}
}

func TestTabMovesToMyRoster(t *testing.T) {
	m, _ := newTestModel().Update(fetched[espn.League]{at: fetchedAt, val: espn.League{Teams: []espn.Team{team(myTeam, 1, "My Team", "{ME}")}}})
	m, _ = m.Update(fetched[[]espn.Matchup]{at: fetchedAt, val: []espn.Matchup{{Home: side(myTeam, 1)}}})
	got := view(press(m, tabKey))
	if !strings.Contains(got, "Loading roster...") {
		t.Errorf("after tab, view = %q, want the My Roster tab loading", got)
	}
	if strings.Contains(got, "Bye this week") {
		t.Errorf("after tab, my matchup is still showing:\n%s", got)
	}
}

func TestShiftTabFromMyMatchupWrapsToStandings(t *testing.T) {
	m, _ := newTestModel().Update(fetched[espn.League]{at: fetchedAt, val: espn.League{Teams: []espn.Team{team(1, 1, "First Place", "{ME}")}}})
	got := view(press(m, shiftTabKey))
	if !strings.Contains(got, "Streak") || !strings.Contains(got, "First Place") {
		t.Errorf("after shift+tab, view = %q, want the Standings tab", got)
	}
}

func TestDigitJumpsToTab(t *testing.T) {
	m, _ := newTestModel().Update(fetched[espn.League]{at: fetchedAt, val: espn.League{}})
	got := view(openTab(m, "Free Agents"))
	if !strings.Contains(got, "Loading free agents...") {
		t.Errorf("view = %q, want the Free Agents tab loading", got)
	}
}

func TestStandingsArrivingOnAnotherTabShowAfterSwitchingBack(t *testing.T) {
	m := press(openTab(newTestModel(), "Standings"), tabKey)
	m, _ = m.Update(fetched[espn.League]{at: fetchedAt, val: espn.League{Teams: []espn.Team{team(1, 1, "First Place", "{ME}")}}})
	if got := view(m); strings.Contains(got, "First Place") {
		t.Fatalf("after tab from Standings, view = %q, want it wrapped to another tab", got)
	}
	got := view(press(m, shiftTabKey))
	if !strings.Contains(got, "First Place") {
		t.Errorf("back on Standings, view = %q, want the team that arrived meanwhile", got)
	}
}

func TestLeagueStartsMatchupsFetch(t *testing.T) {
	_, cmd := newTestModel().Update(fetched[espn.League]{at: fetchedAt, val: espn.League{}})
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

	m, _ := newTestModel().Update(fetched[espn.League]{at: fetchedAt, val: league})
	m, _ = m.Update(fetched[[]espn.Matchup]{at: fetchedAt, val: matchups})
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
		if score := fmt.Sprintf("%.1f - %.1f", 100+float64(i)+0.5, float64(i)+0.25); !strings.Contains(words(row), score) {
			t.Errorf("row %d = %q, want score %q", i, row, score)
		}
		if mine := strings.HasPrefix(row, ">"); mine != strings.Contains(row, "Foxtrot") {
			t.Errorf("row %d = %q, only the row with my team, Foxtrot, should start with '>'", i, row)
		}
	}
}

func TestMatchupsShowByeAlone(t *testing.T) {
	league := espn.League{Teams: []espn.Team{team(1, 1, "Rested Team", "{OTHER}")}}
	m, _ := newTestModel().Update(fetched[espn.League]{at: fetchedAt, val: league})
	m, _ = m.Update(fetched[[]espn.Matchup]{at: fetchedAt, val: []espn.Matchup{{Home: side(1, 42)}}})
	got := view(openTab(m, "Matchups"))

	if !strings.Contains(got, "Rested Team") || !strings.Contains(got, "42.0") {
		t.Fatalf("view = %q, want the bye team and its score", got)
	}
	if strings.Contains(got, " - ") {
		t.Errorf("bye row has an opponent separator:\n%s", got)
	}
}

func TestMatchupsShowLeagueLoadError(t *testing.T) {
	m, _ := newTestModel().Update(fetched[espn.League]{at: fetchedAt, err: espn.ErrUnauthorized})
	got := view(openTab(m, "Matchups"))
	if !strings.Contains(got, espn.ErrUnauthorized.Error()) || strings.Contains(got, "Loading") {
		t.Fatalf("view = %q, want the league error and no loading line", got)
	}
}

func entry(slot int, name, injury string) espn.RosterEntry {
	e := espn.RosterEntry{LineupSlotID: slot}
	e.PlayerPoolEntry.Player = espn.Player{FullName: name, InjuryStatus: injury}
	return e
}

const myTeam = 4

const rosterDay = 60

func rosterLeague() espn.League {
	return espn.League{SeasonID: 2027, ScoringPeriodID: rosterDay, Teams: []espn.Team{
		team(1, 1, "Their Team", "{THEM}"),
		team(myTeam, 2, "My Team", "{ME}"),
	}}
}

func rosterPage(t *testing.T, league espn.League, rosters ...espn.TeamRoster) tea.Model {
	t.Helper()
	m, cmd := newTestModel().Update(fetched[espn.League]{at: fetchedAt, val: league})
	if cmd == nil {
		t.Fatal("league arrived but no roster fetch started")
	}
	m, _ = m.Update(fetched[[]espn.TeamRoster]{at: fetchedAt, val: rosters})
	return openTab(m, "My Roster")
}

func rosterTab(t *testing.T, rosters ...espn.TeamRoster) string {
	t.Helper()
	return view(rosterPage(t, rosterLeague(), rosters...))
}

func words(s string) string { return strings.Join(strings.Fields(s), " ") }

func myRoster(entries ...espn.RosterEntry) espn.TeamRoster {
	r := espn.TeamRoster{TeamID: myTeam}
	r.Roster.Entries = entries
	return r
}

func rostered(slot int, name, injury string, splits ...espn.StatSplit) espn.RosterEntry {
	e := entry(slot, name, injury)
	e.PlayerPoolEntry.Player.Stats = splits
	return e
}

func game(day int, pts float64) espn.StatSplit {
	return espn.StatSplit{ID: espn.SplitGame + strconv.Itoa(day), ScoringPeriodID: day, AppliedTotal: pts}
}

func boxColumn(page string, col int) []string {
	var cells []string
	for _, line := range strings.Split(page, "\n") {
		fields := strings.FieldsFunc(line, func(r rune) bool { return r == '│' || r == '├' || r == '┤' })
		if len(fields) == 2 && strings.HasPrefix(line, "│") {
			cells = append(cells, strings.TrimSpace(fields[col]))
		}
	}
	return cells
}

func hotColdNames(page string) []string {
	var names []string
	inPanel := false
	for _, cell := range boxColumn(page, 1) {
		if strings.HasPrefix(cell, "─ Hot / cold") {
			inPanel = true
			continue
		}
		if inPanel && cell != "" {
			fields := strings.Fields(cell)
			names = append(names, strings.Join(fields[1:3], " "))
		}
	}
	return names
}

func TestRosterRowFields(t *testing.T) {
	rows := rosterRows([]espn.RosterEntry{
		rostered(13, "Hurt Guy", "OUT"),
		rostered(12, "Bench Guy", "ACTIVE", split("002027", 20), game(rosterDay-1, 50)),
		rostered(11, "Util Guy", "DAY_TO_DAY",
			split("002026", 12), split("002027", 31.5), split("102027", 40),
			split("012027", 40.5), split("022027", 35), split("032027", 33),
			game(rosterDay-1, 50), game(rosterDay, 22)),
	}, 2027, rosterDay)
	want := []rosterRow{
		{slot: "UT", section: starters, name: "Util Guy", status: "DTD",
			avg: 31.5, hasAvg: true, today: 22, playing: true,
			l7: 40.5, l15: 35, l30: 33, hasL7: true},
		{slot: "BE", section: bench, name: "Bench Guy", avg: 20, hasAvg: true},
		{slot: "IR", section: ir, name: "Hurt Guy", status: "OUT", out: true},
	}
	if !slices.Equal(rows, want) {
		t.Errorf("rows =\n%+v\nwant\n%+v", rows, want)
	}
}

func readRosterFixture(t *testing.T) (entries []espn.RosterEntry, season, day int) {
	t.Helper()
	body, err := os.ReadFile(filepath.Join("testdata", "fixtures", "rosters.json"))
	if errors.Is(err, fs.ErrNotExist) {
		t.Skip("no rosters fixture: run `go run ./cmd/fetchfixtures` first")
	}
	if err != nil {
		t.Fatal(err)
	}
	var fixture struct {
		SeasonID        int               `json:"seasonId"`
		ScoringPeriodID int               `json:"scoringPeriodId"`
		Teams           []espn.TeamRoster `json:"teams"`
	}
	if err := json.Unmarshal(body, &fixture); err != nil {
		t.Fatal(err)
	}
	for _, team := range fixture.Teams {
		if team.TeamID == myTeam {
			return team.Roster.Entries, fixture.SeasonID, fixture.ScoringPeriodID
		}
	}
	t.Fatalf("no team %d in the rosters fixture", myTeam)
	return nil, 0, 0
}

func TestRosterRowsFromLiveFixture(t *testing.T) {
	entries, season, day := readRosterFixture(t)
	rows := rosterRows(entries, season, day)
	if len(rows) != len(entries) {
		t.Fatalf("%d rows from %d entries", len(rows), len(entries))
	}
	var withLastN, playing int
	for i, r := range rows {
		if i > 0 && r.section < rows[i-1].section {
			t.Errorf("%s comes after %s, want starters, then bench, then IR", r.name, rows[i-1].name)
		}
		if r.hasL7 && r.l7 > 0 && r.l15 > 0 && r.l30 > 0 {
			withLastN++
		}
		if r.playing {
			playing++
		}
	}
	if withLastN == 0 {
		t.Error("no player has last 7, 15, and 30 day averages; is the fixture stale?")
	}
	if playing == 0 {
		t.Errorf("nobody has a game split for day %d", day)
	}
}

func TestRosterFitsTheWindow(t *testing.T) {
	entries, season, day := readRosterFixture(t)
	league := rosterLeague()
	league.SeasonID, league.ScoringPeriodID = season, day
	checkFits(t, rosterPage(t, league, myRoster(entries...)).View().Content, 30)
}

func TestRosterFitsTheWindowWithEveryStarterPlaying(t *testing.T) {
	var entries []espn.RosterEntry
	for i, slot := range []int{0, 1, 2, 3, 4, 5, 6, 11, 11, 11} {
		entries = append(entries, rostered(slot, fmt.Sprintf("Starter %d", i), "ACTIVE",
			split("002027", 30), split("012027", 30+float64(i)), game(rosterDay, 25)))
	}
	for _, name := range []string{"Bench A", "Bench B", "Bench C"} {
		entries = append(entries, rostered(12, name, "ACTIVE", split("002027", 20), split("012027", 25)))
	}
	entries = append(entries, rostered(13, "Hurt A", "OUT"), rostered(13, "Hurt B", "OUT"))
	checkFits(t, rosterPage(t, rosterLeague(), myRoster(entries...)).View().Content, 30)
}

// checkFits counts rows as the terminal does, so a newline after the
// footer counts as one more row.
func checkFits(t *testing.T, page string, maxLines int) {
	t.Helper()
	lines := strings.Split(page, "\n")
	if len(lines) > maxLines {
		t.Errorf("page is %d lines, want at most %d:\n%s", len(lines), maxLines, ansi.Strip(page))
	}
	for _, line := range lines {
		if w := ansi.StringWidth(line); w > screenWidth-len(sideMargin) {
			t.Errorf("line is %d cells, want at most %d: %q", w, screenWidth-len(sideMargin), ansi.Strip(line))
		}
	}
}

func TestRosterOpensOnTheLineupBox(t *testing.T) {
	got := rosterTab(t, myRoster(rostered(1, "Sore Starter", "DAY_TO_DAY")))
	lines := strings.Split(got, "\n")
	if len(lines) <= statusRowIndex+1 || !strings.HasPrefix(lines[statusRowIndex+1], "╭─ Lineup") {
		t.Errorf("want the box right under the status line, with no alert line:\n%s", got)
	}
}

func TestRosterLineupShowsSectionsAvgAndToday(t *testing.T) {
	got := rosterTab(t, myRoster(
		rostered(13, "Hurt Guy", "OUT", split("002027", 43.2), game(rosterDay, 0)),
		rostered(12, "Bench Guy", "ACTIVE", split("002027", 28.3), game(rosterDay-1, 30)),
		rostered(4, "Rookie Guy", "ACTIVE", game(rosterDay, 12)),
		rostered(0, "Point Guy", "ACTIVE", split("002026", 20), split("002027", 35.6), game(rosterDay, 17.5)),
	))
	var lineup []string
	for _, cell := range boxColumn(got, 0) {
		lineup = append(lineup, words(strings.ReplaceAll(cell, "┄", "")))
	}
	for len(lineup) > 0 && lineup[0] == "" {
		lineup = lineup[1:]
	}
	for len(lineup) > 0 && lineup[len(lineup)-1] == "" {
		lineup = lineup[:len(lineup)-1]
	}
	want := []string{
		"Avg Today",
		"PG Point Guy 35.6 17.5",
		"C Rookie Guy - 12",
		"",
		"Bench",
		"BE Bench Guy 28.3 -",
		"",
		"Injured reserve",
		"IR Hurt Guy OUT 43.2 0",
	}
	if !slices.Equal(lineup, want) {
		t.Errorf("lineup =\n%s\nwant\n%s", strings.Join(lineup, "\n"), strings.Join(want, "\n"))
	}
}

func TestRosterTonightListsPlayingStartersAndSums(t *testing.T) {
	got := rosterTab(t, myRoster(
		rostered(0, "Steady Guy", "ACTIVE", split("002027", 25), game(rosterDay, 20)),
		rostered(1, "Big Night", "ACTIVE", split("002027", 20), game(rosterDay, 30)),
		rostered(2, "Played Yesterday", "ACTIVE", split("002027", 30), game(rosterDay-1, 40)),
		rostered(3, "Out Starter", "OUT", split("002027", 30), game(rosterDay, 0)),
		rostered(12, "Bench Scorer", "ACTIVE", split("002027", 30), game(rosterDay, 40)),
	))
	var tonight []string
	for _, cell := range boxColumn(got, 1) {
		if strings.HasPrefix(cell, "─ Hot / cold") {
			break
		}
		if cell != "" {
			tonight = append(tonight, words(strings.ReplaceAll(cell, "━", "")))
		}
	}
	want := []string{"Steady Guy 20 80%", "Big Night 30 150%", "Starters tonight 50 meter: pts vs avg"}
	if !slices.Equal(tonight, want) {
		t.Errorf("tonight =\n%s\nwant\n%s", strings.Join(tonight, "\n"), strings.Join(want, "\n"))
	}

	got = rosterTab(t, myRoster(rostered(0, "Played Yesterday", "ACTIVE", game(rosterDay-1, 40))))
	if !slices.Contains(boxColumn(got, 1), "No starters playing yet") {
		t.Errorf("with no game today, want the no starters line:\n%s", got)
	}
}

func TestRosterHotColdOrdersByLast7MinusSeason(t *testing.T) {
	player := func(slot int, name string, season, last7 float64) espn.RosterEntry {
		return rostered(slot, name, "ACTIVE", split("002027", season), split("012027", last7))
	}
	got := rosterTab(t, myRoster(
		player(0, "Up Two", 30, 32),
		player(1, "Up Ten", 30, 40),
		player(2, "Down Ten", 30, 20),
		player(3, "Up Five", 30, 35),
		player(4, "Flat", 30, 30),
		player(5, "Down Two", 30, 28),
		player(6, "Down One", 30, 29),
		player(12, "Down Five", 30, 25),
		player(13, "IR Way Up", 30, 60),
		rostered(11, "No Recent", "ACTIVE", split("002027", 30), espn.StatSplit{ID: "012027"}),
	))
	want := []string{"Up Ten", "Up Five", "Up Two", "Down Two", "Down Five", "Down Ten"}
	if names := hotColdNames(got); !slices.Equal(names, want) {
		t.Errorf("hot / cold = %v, want %v", names, want)
	}
	right := strings.Join(boxColumn(got, 1), "\n")
	for name, want := range map[string]string{"Up Ten": "▲ Up Ten +10.0", "Down Ten": "▼ Down Ten -10.0"} {
		if row := words(lineWith(right, name)); !strings.HasPrefix(row, want) {
			t.Errorf("row %q should start with %q", row, want)
		}
	}
	if row := lineWith(right, "Down Ten"); !strings.HasSuffix(row, "L7 20.0") {
		t.Errorf("row %q should end with L7 20.0", row)
	}
}

func TestRosterColorsSlotsByPositionGroup(t *testing.T) {
	raw := rosterPage(t, rosterLeague(), myRoster(
		rostered(0, "Point Guy", "ACTIVE"),
		rostered(5, "Combo Guard", "ACTIVE"),
		rostered(4, "Center Guy", "ACTIVE"),
	)).View().Content
	slotStyle := func(name, slot string) string {
		row := lineWith(raw, name)
		i := strings.Index(row, fmt.Sprintf("%-3s", slot))
		j := strings.LastIndex(row[:max(i, 0)], "\x1b[")
		if i < 0 || j < 0 {
			t.Fatalf("row %q has no colored %s slot", row, slot)
		}
		return row[j:i]
	}
	if pg, g := slotStyle("Point Guy", "PG"), slotStyle("Combo Guard", "G"); pg != g {
		t.Errorf("PG and G are both guards but are styled %q and %q", pg, g)
	}
	if pg, c := slotStyle("Point Guy", "PG"), slotStyle("Center Guy", "C"); pg == c {
		t.Errorf("PG and C share the style %q, want different colors", pg)
	}
}

func TestRosterShowsOnlyMyTeam(t *testing.T) {
	theirs := espn.TeamRoster{TeamID: 1}
	theirs.Roster.Entries = []espn.RosterEntry{entry(0, "Their Guy", "ACTIVE")}
	got := rosterTab(t, theirs, myRoster(entry(0, "My Guy", "ACTIVE")))
	if !strings.Contains(got, "My Guy") || strings.Contains(got, "Their Guy") {
		t.Errorf("want only my team's players:\n%s", got)
	}
}

func TestRosterShowsLeagueError(t *testing.T) {
	m, _ := newTestModel().Update(fetched[espn.League]{at: fetchedAt, err: espn.ErrUnauthorized})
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

const statGamesPlayed = 42

func split(id string, avg float64) espn.StatSplit {
	return espn.StatSplit{ID: id, AppliedAverage: avg, Stats: espn.StatLine{statGamesPlayed: 1}}
}

func freeAgentsTab(t *testing.T, players ...espn.PoolPlayer) string {
	t.Helper()
	m, cmd := newTestModel().Update(fetched[espn.League]{at: fetchedAt, val: espn.League{SeasonID: 2027}})
	if cmd == nil {
		t.Fatal("league arrived but no free agents fetch started")
	}
	m, _ = m.Update(fetched[[]espn.PoolPlayer]{at: fetchedAt, val: players})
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
	m, _ := newTestModel().Update(fetched[espn.League]{at: fetchedAt, val: espn.League{SeasonID: 2027, Teams: teams}})
	m, _ = m.Update(fetched[[]espn.PoolPlayer]{at: fetchedAt, val: []espn.PoolPlayer{freeAgent("Pickup Option", 1, 13, 50)}})
	return openTab(m, "Free Agents")
}

func activityLines(got string) []string {
	_, section, ok := strings.Cut(got, "Recent activity\n")
	if !ok {
		return nil
	}
	var lines []string
	for _, line := range strings.Split(section, "\n") {
		if strings.Contains(line, "quit") {
			break
		}
		if line = words(line); line != "" {
			lines = append(lines, line)
		}
	}
	return lines
}

func TestFreeAgentsShowRecentActivityNewestFirst(t *testing.T) {
	m := activityModel(t)
	m, _ = m.Update(fetched[map[int]string]{at: fetchedAt, val: map[int]string{
		10: "Added Guy", 11: "Dropped Guy", 12: "Room Maker", 20: "Traded Away", 21: "Traded Back",
	}})
	m, _ = m.Update(fetched[[]espn.Activity]{at: fetchedAt, val: []espn.Activity{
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

func TestRecentActivityStopsAtActivityRows(t *testing.T) {
	m := activityModel(t)
	m, _ = m.Update(fetched[map[int]string]{at: fetchedAt, val: map[int]string{}})
	var activity []espn.Activity
	for i := range 6 {
		activity = append(activity, espn.Activity{Date: jan2 - int64(i)*day, Messages: []espn.ActivityMessage{
			leg(178, i, 0, myTeam, 0), leg(179, i, 0, myTeam, 0),
		}})
	}
	m, _ = m.Update(fetched[[]espn.Activity]{at: fetchedAt, val: activity})
	if lines := activityLines(view(m)); len(lines) != activityRows {
		t.Errorf("got %d activity lines, want %d:\n%s", len(lines), activityRows, strings.Join(lines, "\n"))
	}
}

func TestActivityOrPlayersErrorStillShowsFreeAgents(t *testing.T) {
	tests := []struct {
		name string
		msgs []tea.Msg
		want string
	}{
		{"activity failed", []tea.Msg{
			fetched[map[int]string]{at: fetchedAt, val: map[int]string{}},
			fetched[[]espn.Activity]{at: fetchedAt, err: espn.ErrUnauthorized},
		}, "Could not load recent activity"},
		{"players failed", []tea.Msg{
			fetched[map[int]string]{at: fetchedAt, err: espn.ErrUnauthorized},
			fetched[[]espn.Activity]{at: fetchedAt, val: []espn.Activity{{Date: jan2, Messages: []espn.ActivityMessage{leg(178, 1, 0, myTeam, 0)}}}},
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
	m, cmd := newTestModel().Update(fetched[espn.League]{at: fetchedAt, val: espn.League{ScoringPeriodID: today, Teams: []espn.Team{
		team(1, 1, "Their Team", "{THEM}"),
		team(myTeam, 2, "My Team", "{ME}"),
		team(7, 3, "Other Team", "{OTHER}"),
		team(8, 4, "Another Team", "{OTHER}"),
	}}})
	if cmd == nil {
		t.Fatal("league arrived but no matchups fetch started")
	}
	m, _ = m.Update(fetched[[]espn.Matchup]{at: fetchedAt, val: matchups})
	return openTab(m, "My Matchup")
}

func myMatchupTab(t *testing.T, matchups ...espn.Matchup) string {
	t.Helper()
	return view(myMatchupModel(t, matchups...))
}

func awayMatchups() []espn.Matchup {
	other := side(8, 10)
	away := scoredToday(lineupSide(myTeam, 843, []espn.RosterEntry{
		entry(12, "My Bench Guy", "ACTIVE"),
		entry(0, "My Point Guy", "ACTIVE"),
		entry(4, longCenter, "ACTIVE"),
	}, map[string]float64{"My Point Guy": 301.5, longCenter: 120}),
		42.5, map[string]float64{"My Point Guy": 12.5, longCenter: 30, "My Bench Guy": 4})
	home := scoredToday(lineupSide(1, 812.5, []espn.RosterEntry{
		entry(1, "Their Shooting Guy", "ACTIVE"),
		entry(0, "Their Point Guy", "ACTIVE"),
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
	if line := lineWith(got, "Player points"); !strings.HasPrefix(line, mode+" · ") {
		t.Errorf("mode line = %q, want it to start with %q:\n%s", line, mode, got)
	}
	for i, line := range scoreHeader(t, got) {
		if h := words(line); h != header[i] {
			t.Errorf("header line %d = %q, want %q:\n%s", i, h, header[i], got)
		}
	}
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

// longCenter is too long for the name column, so the lineup cuts it.
const longCenter = "My Center With A Very Long Name That Runs Past Every Column"

var (
	todayRows = [][2]string{
		{"PG My Point Guy 12.5", "PG Their Point Guy 20.0"},
		{words(fmt.Sprintf("C %.*s 30.0", nameWidth, longCenter)), "SG Their Shooting Guy 7.5"},
		{"BE My Bench Guy 4.0", ""},
	}
	weekRows = [][2]string{
		{"PG My Point Guy 301.5", "PG Their Point Guy 200.0"},
		{words(fmt.Sprintf("C %.*s 120.0", nameWidth, longCenter)), "SG Their Shooting Guy 99.5"},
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
		if n := len([]rune(line)); n > appWidth {
			t.Errorf("line is %d columns, want at most %d: %q", n, appWidth, line)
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
		lineupSide(myTeam, 42, []espn.RosterEntry{entry(0, "My Point Guy", "ACTIVE")}, map[string]float64{"My Point Guy": 42}),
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
		if row := words(lineWith(got, "My Point Guy")); row != c.row {
			t.Errorf("row = %q, want %q", row, c.row)
		}
		m = press(m, wKey)
	}
}

func TestMyMatchupShowsLeagueError(t *testing.T) {
	m, _ := newTestModel().Update(fetched[espn.League]{at: fetchedAt, err: espn.ErrUnauthorized})
	got := view(openTab(m, "My Matchup"))
	if !strings.Contains(got, espn.ErrUnauthorized.Error()) || strings.Contains(got, "Loading") {
		t.Errorf("view = %q, want the league error and no loading line", got)
	}
}

func TestAveragesRoundHalvesUpLikeESPN(t *testing.T) {
	got := rosterTab(t, myRoster(rostered(13, "Half Guy", "OUT", split(espn.SplitID(espn.SplitSeasonTotal, 2027), 43.25))))
	if row := lineWith(got, "Half Guy"); !strings.Contains(row, "43.3") {
		t.Errorf("row %q should show 43.25 as 43.3", row)
	}
}
