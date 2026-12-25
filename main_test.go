package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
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

// panel is the lines of one panel of the League box, 0 for matchups and 1
// for standings, with the borders and margins trimmed.
func panel(got string, n int) []string {
	var lines []string
	for _, line := range strings.Split(got, "\n") {
		if cells := strings.Split(line, "│"); len(cells) == 4 {
			lines = append(lines, strings.TrimSpace(cells[n+1]))
		}
	}
	return lines
}

func TestLeagueShowsLoadingThenStandingsBySeed(t *testing.T) {
	m := openTab(newTestModel(), "League")
	if got := view(m); !strings.Contains(got, "Loading league...") {
		t.Fatalf("before data arrives, view = %q, want a loading line", got)
	}

	next, _ := m.Update(fetched[espn.League]{at: fetchedAt, val: espn.League{Teams: []espn.Team{
		team(1, 3, "Third Place", "{THEM}"),
		team(4, 1, "First Place", "{ME}"),
		team(2, 2, "Second Place", "{OTHER}"),
	}}})
	got := view(next)
	if left := strings.Join(panel(got, 0), "\n"); !strings.Contains(left, "Loading matchups...") {
		t.Errorf("matchups panel = %q, want it loading", left)
	}

	standings := strings.Join(panel(got, 1), "\n")
	first, second, third := strings.Index(standings, "First Place"), strings.Index(standings, "Second Place"), strings.Index(standings, "Third Place")
	if first < 0 || !(first < second && second < third) {
		t.Fatalf("teams not listed in seed order:\n%s", got)
	}
	for _, line := range panel(got, 1) {
		if mine := strings.HasPrefix(line, "▸"); mine != strings.Contains(line, "First Place") {
			t.Errorf("only my team's row should start with '▸', got line %q", line)
		}
	}
	if !strings.Contains(standings, "4-1-0") || !strings.Contains(standings, "W2") {
		t.Errorf("first place row is missing its record or streak:\n%s", got)
	}
}

func TestLeagueDrawsThePlayoffLineUnderTheLastPlayoffSeed(t *testing.T) {
	league := espn.League{Teams: []espn.Team{team(1, 1, "First Place", "{ME}"), team(2, 2, "Second Place", "{OTHER}"), team(3, 3, "Third Place", "{THEM}")}}
	league.Settings.ScheduleSettings.PlayoffTeamCount = 2
	m, _ := openTab(newTestModel(), "League").Update(fetched[espn.League]{at: fetchedAt, val: league})
	standings := strings.Join(panel(view(m), 1), "\n")
	cutoff := strings.Index(standings, "playoff line")
	if cutoff < 0 || !(strings.Index(standings, "Second Place") < cutoff && cutoff < strings.Index(standings, "Third Place")) {
		t.Errorf("standings = %q, want the playoff line between seeds 2 and 3", standings)
	}
}

func TestLeagueShowsLoadError(t *testing.T) {
	next, _ := openTab(newTestModel(), "League").Update(fetched[espn.League]{at: fetchedAt, err: espn.ErrUnauthorized})
	if got := view(next); !strings.Contains(got, "Could not load league") {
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

// TestTabBarStartsAtThePageEdgeOnEveryTab checks that the tab bar's first
// cell has a background on every tab, so its visible left edge lines up
// with the footer chips and the page's boxes instead of sitting two blank
// cells in.
func TestTabBarStartsAtThePageEdgeOnEveryTab(t *testing.T) {
	for _, tab := range tabs {
		header := strings.Split(openTab(newTestModel(), tab.title).View().Content, "\n")[headerRow]
		first := strings.TrimPrefix(header, sideMargin)
		if !regexp.MustCompile(`^\x1b\[[0-9;]*48;2;[0-9;]+m `).MatchString(first) {
			t.Errorf("on %s, the tab bar starts %q, want its first cell on a background", tab.title, first[:min(len(first), 40)])
		}
	}
}

func headerAndFooter(m tea.Model) (header, footer string) {
	lines := strings.Split(strings.TrimSuffix(view(m), "\n"), "\n")
	return lines[headerRow], lines[len(lines)-1]
}

func TestTabBarOrderOpensOnMyMatchup(t *testing.T) {
	var m tea.Model = newTestModel()
	header, footer := headerAndFooter(m)
	if got, want := strings.Join(strings.Fields(header), " "), "1 My Matchup 2 My Roster 3 Free Agents 4 League"; got != want {
		t.Errorf("tab bar = %q, want %q", got, want)
	}
	if got, want := strings.Join(strings.Fields(footer), " "), "← → day w week tab next 1-4 jump r refresh q quit"; got != want {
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
		{"loaded, no room", fetched[espn.League]{at: fetchedAt, val: league("The Extremely Long League Name That Keeps Going On")}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m, _ := newTestModel().Update(tc.msg)
			header, _ := headerAndFooter(m)
			switch {
			case tc.want && !strings.HasSuffix(header, " Coom League  Week 9 · Day 58 "):
				t.Errorf("header = %q, want the league and week at the end", header)
			case !tc.want && !strings.HasSuffix(strings.TrimRight(header, " "), " League"):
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

func TestShiftTabFromMyMatchupWrapsToLeague(t *testing.T) {
	m, _ := newTestModel().Update(fetched[espn.League]{at: fetchedAt, val: espn.League{Teams: []espn.Team{team(1, 1, "First Place", "{ME}")}}})
	got := view(press(m, shiftTabKey))
	if !strings.Contains(got, "Strk") || !strings.Contains(got, "First Place") {
		t.Errorf("after shift+tab, view = %q, want the League tab", got)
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
	m := press(openTab(newTestModel(), "League"), tabKey)
	m, _ = m.Update(fetched[espn.League]{at: fetchedAt, val: espn.League{Teams: []espn.Team{team(1, 1, "First Place", "{ME}")}}})
	if got := view(m); strings.Contains(got, "First Place") {
		t.Fatalf("after tab from League, view = %q, want it wrapped to another tab", got)
	}
	got := view(press(m, shiftTabKey))
	if !strings.Contains(got, "First Place") {
		t.Errorf("back on League, view = %q, want the team that arrived meanwhile", got)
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
	left := panel(view(openTab(m, "League")), 0)

	var rows []string
	for _, line := range left {
		if line != "" {
			rows = append(rows, line)
		}
	}
	if len(rows) != 10 {
		t.Fatalf("want 2 rows for each of 5 matchups, got %d:\n%s", len(rows), strings.Join(left, "\n"))
	}
	for i := range 5 {
		home, away := rows[2*i], rows[2*i+1]
		if !strings.Contains(home, names[2*i]) || !strings.HasSuffix(home, fmt.Sprintf("%.1f", 100+float64(i)+0.5)) {
			t.Errorf("matchup %d home row = %q, want %s and its score", i, home, names[2*i])
		}
		if !strings.Contains(away, names[2*i+1]) || !strings.HasSuffix(away, fmt.Sprintf("%.1f", float64(i)+0.25)) {
			t.Errorf("matchup %d away row = %q, want %s and its score", i, away, names[2*i+1])
		}
	}
	for _, row := range rows {
		if mine := strings.HasPrefix(row, "▸"); mine != strings.Contains(row, "Foxtrot") {
			t.Errorf("row %q: only my team, Foxtrot, should start with '▸'", row)
		}
	}
}

func TestMatchupsShowByeAlone(t *testing.T) {
	league := espn.League{Teams: []espn.Team{team(1, 1, "Rested Team", "{OTHER}")}}
	m, _ := newTestModel().Update(fetched[espn.League]{at: fetchedAt, val: league})
	m, _ = m.Update(fetched[[]espn.Matchup]{at: fetchedAt, val: []espn.Matchup{{Home: side(1, 42)}}})
	left := panel(view(openTab(m, "League")), 0)
	if len(left) < 3 || !strings.Contains(left[1], "Rested Team") || !strings.HasSuffix(left[1], "42.0") || left[2] != "bye" {
		t.Fatalf("matchups panel = %q, want the bye team, its score, and bye under it", left)
	}
}

func TestMatchupsShowLeagueLoadError(t *testing.T) {
	m, _ := newTestModel().Update(fetched[espn.League]{at: fetchedAt, err: espn.ErrUnauthorized})
	got := view(openTab(m, "League"))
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

// rosterLeague has the user's league's slots: one each of PG to F, three
// UT, three bench (which ESPN does not limit), and two IR.
func rosterLeague() espn.League {
	l := espn.League{SeasonID: 2027, ScoringPeriodID: rosterDay, Teams: []espn.Team{
		team(1, 1, "Their Team", "{THEM}"),
		team(myTeam, 2, "My Team", "{ME}"),
	}}
	l.Settings.RosterSettings.LineupSlotCounts = map[int]int{0: 1, 1: 1, 2: 1, 3: 1, 4: 1, 5: 1, 6: 1, 7: 0, 11: 3, 12: 3, 13: 2}
	return l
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

func TestRosterRowsAreTheLeaguesSlots(t *testing.T) {
	league := rosterLeague()
	league.Settings.RosterSettings.LineupSlotCounts = map[int]int{0: 1, 1: 1, 11: 2, 12: 3, 13: 2}
	util := rostered(11, "Util Guy", "DAY_TO_DAY",
		split("002026", 12), split("002027", 31.5), split("102027", 40),
		split("012027", 40.5), split("022027", 35), split("032027", 33),
		game(rosterDay-1, 50), game(rosterDay, 22))
	util.PlayerID = 7
	util.PlayerPoolEntry.LineupLocked = true
	util.PlayerPoolEntry.Player.EligibleSlots = []int{0, 11, 12, 13}
	rows := rosterRows([]espn.RosterEntry{
		rostered(13, "Hurt Guy", "OUT"),
		rostered(12, "Bench Guy", "ACTIVE", split("002027", 20), game(rosterDay-1, 50)),
		util,
		rostered(0, "Point Guy", "ACTIVE"),
	}, league)
	want := []rosterRow{
		{slotID: 0, section: starters, name: "Point Guy"},
		{slotID: 1, section: starters, empty: true},
		{slotID: 11, section: starters, playerID: 7, eligible: []int{0, 11, 12, 13}, locked: true,
			name: "Util Guy", status: "DTD", avg: 31.5, hasAvg: true, today: 22, playing: true,
			l7: 40.5, l15: 35, l30: 33, hasL7: true},
		{slotID: 11, section: starters, empty: true},
		{slotID: 12, section: bench, empty: true},
		{slotID: 12, section: bench, name: "Bench Guy", avg: 20, hasAvg: true},
		{slotID: 13, section: ir, name: "Hurt Guy", status: "OUT", out: true},
		{slotID: 13, section: ir, empty: true},
	}
	if !reflect.DeepEqual(rows, want) {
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
	league := rosterLeague()
	league.SeasonID, league.ScoringPeriodID = season, day
	rows := rosterRows(entries, league)
	var players, withLastN, playing int
	for i, r := range rows {
		if !r.empty {
			players++
		}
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
	if players != len(entries) {
		t.Errorf("%d player rows from %d entries", players, len(entries))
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
	checkFits(t, rosterPage(t, rosterLeague(), myRoster(fullRoster(0)...)).View().Content, 30)
}

func TestRosterFitsTheWindowWithTwoStartersBenched(t *testing.T) {
	checkFits(t, rosterPage(t, rosterLeague(), myRoster(fullRoster(2)...)).View().Content, 30)
}

func fullRoster(benched int) []espn.RosterEntry {
	var entries []espn.RosterEntry
	for i, slot := range []int{0, 1, 2, 3, 4, 5, 6, 11, 11, 11} {
		if i >= 10-benched {
			slot = espn.SlotBench
		}
		entries = append(entries, rostered(slot, fmt.Sprintf("Starter %d", i), "ACTIVE",
			split("002027", 30), split("012027", 30+float64(i)), game(rosterDay, 25)))
	}
	for _, name := range []string{"Bench A", "Bench B", "Bench C"} {
		entries = append(entries, rostered(12, name, "ACTIVE", split("002027", 20), split("012027", 25)))
	}
	return append(entries, rostered(13, "Hurt A", "OUT"), rostered(13, "Hurt B", "OUT"))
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
		"SG Empty",
		"SF Empty",
		"PF Empty",
		"C Rookie Guy - 12",
		"G Empty",
		"F Empty",
		"UT Empty",
		"UT Empty",
		"UT Empty",
		"Bench",
		"BE Bench Guy 28.3 -",
		"Injured reserve",
		"IR Hurt Guy OUT 43.2 0",
		"IR Empty",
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

// The lineup slots of the five positions, for a free agent's eligibility.
const (
	atPG = iota
	atSG
	atSF
	atPF
	atC
)

func freeAgent(name string, slots []int, proTeam int, owned float64, splits ...espn.StatSplit) espn.PoolPlayer {
	return espn.PoolPlayer{Player: espn.Player{
		FullName: name, EligibleSlots: slots, ProTeamID: proTeam,
		Ownership: espn.Ownership{PercentOwned: owned}, Stats: splits,
	}}
}

const statGamesPlayed = 42

func split(id string, avg float64) espn.StatSplit {
	return espn.StatSplit{ID: id, AppliedAverage: avg, Stats: espn.StatLine{statGamesPlayed: 1}}
}

// rated is a free agent at C with these season and last 7 averages,
// percent owned, and ownership change.
func rated(name string, avg, l7, owned, change float64) espn.PoolPlayer {
	p := freeAgent(name, []int{atC}, 13, owned, split("002027", avg), split("012027", l7))
	p.Player.Ownership.PercentChange = change
	return p
}

// freeAgentsPage is the Free Agents tab once the league, my roster, and
// these free agents have loaded.
func freeAgentsPage(t *testing.T, mine []espn.RosterEntry, players ...espn.PoolPlayer) tea.Model {
	t.Helper()
	m, cmd := newTestModel().Update(fetched[espn.League]{at: fetchedAt, val: rosterLeague()})
	if cmd == nil {
		t.Fatal("league arrived but no free agents fetch started")
	}
	m, _ = m.Update(fetched[[]espn.TeamRoster]{at: fetchedAt, val: []espn.TeamRoster{myRoster(mine...)}})
	m, _ = m.Update(fetched[[]espn.PoolPlayer]{at: fetchedAt, val: players})
	return openTab(m, "Free Agents")
}

// listRows is each row of the free agents list as words, top to bottom,
// and the row the cursor is on.
func listRows(m tea.Model) (rows []string, selected string) {
	for _, line := range strings.Split(view(m), "\n") {
		cells := strings.Split(line, "│")
		if len(cells) != 4 {
			continue
		}
		cell := []rune(cells[1])[len(margin):]
		mark, row := strings.TrimSpace(string(cell[:markWidth])), words(string(cell[markWidth:]))
		if row == "" || strings.HasPrefix(row, "Player") {
			continue
		}
		rows = append(rows, row)
		if mark == "▸" {
			selected = row
		}
	}
	return rows, selected
}

// listNames is the first word of each row: the whole name of a player
// named with one word.
func listNames(m tea.Model) []string {
	rows, _ := listRows(m)
	names := make([]string, len(rows))
	for i, r := range rows {
		names[i], _, _ = strings.Cut(r, " ")
	}
	return names
}

// card is the Player panel's non-blank lines as words.
func card(m tea.Model) []string {
	var lines []string
	for _, line := range panel(view(m), 1) {
		if line = words(line); line != "" {
			lines = append(lines, line)
		}
	}
	return lines
}

func keys(s string) []tea.KeyPressMsg {
	var out []tea.KeyPressMsg
	for _, r := range s {
		out = append(out, tea.KeyPressMsg{Code: r, Text: string(r)})
	}
	return out
}

func TestFreeAgentRowShowsPositionsTeamInjuryAveragesAndTrend(t *testing.T) {
	riser := freeAgent("Wing Riser", []int{atSG, atSF, 5, 7, 11}, 13, 71.56,
		split("002026", 40), split("002027", 29.7), espn.StatSplit{ID: "012027"}, split("022027", 31.04))
	riser.Player.InjuryStatus = espn.InjuryOut
	riser.Player.Ownership.PercentChange = 1.5
	faller := freeAgent("Big Faller", []int{atPF, atC}, 2, 8.4, split("002026", 20), split("102027", 15))
	faller.Player.Ownership.PercentChange = -2
	flat := freeAgent("Flat Guard", []int{atPG}, 9, 1, split("002027", 12.3), split("012027", 10), split("022027", 11))
	flat.Player.Ownership.PercentChange = 0.4

	rows, _ := listRows(scheduled(freeAgentsPage(t, nil, riser, faller, flat)))
	want := []string{
		"Wing Riser SG/SF LAL OUT 3 29.7 - 31.0 71.6% ▲ 1.5",
		"Flat Guard PG GSW 2 12.3 10.0 11.0 1.0% 0.4",
		"Big Faller PF/C BOS 0 - - - 8.4% ▼ 2.0",
	}
	if !slices.Equal(rows, want) {
		t.Errorf("rows:\n%s\nwant (a missing average as -, never last season's or the projection):\n%s", strings.Join(rows, "\n"), strings.Join(want, "\n"))
	}
}

func TestFreeAgentsPositionFilterKeepsEligiblePlayers(t *testing.T) {
	m := freeAgentsPage(t, nil,
		freeAgent("Point", []int{atPG}, 1, 1, split("002027", 40)),
		freeAgent("Combo", []int{atPG, atSG}, 1, 1, split("002027", 30)),
		freeAgent("Wing", []int{atSG, atSF}, 1, 1, split("002027", 20)),
		freeAgent("Big", []int{atC}, 1, 1, split("002027", 10)),
	)
	for _, tt := range []struct {
		presses int
		want    []string
	}{
		{0, []string{"Point", "Combo", "Wing", "Big"}},
		{1, []string{"Point", "Combo"}},
		{1, []string{"Combo", "Wing"}},
		{1, []string{"Wing"}},
		{1, nil},
		{1, []string{"Big"}},
		{1, []string{"Point", "Combo", "Wing", "Big"}},
	} {
		m = press(m, keys(strings.Repeat("p", tt.presses))...)
		if got := listNames(m); !slices.Equal(got, tt.want) {
			t.Errorf("list = %v, want %v", got, tt.want)
		}
	}
	m = press(m, downKey, downKey)
	m = press(m, keys("p")...)
	if _, selected := listRows(m); !strings.HasPrefix(selected, "Point ") {
		t.Errorf("after a position change %q is selected, want the first row", selected)
	}
	m = press(m, keys("ppp")...)
	if got := card(m); len(got) == 0 || got[0] != "No players match" {
		t.Errorf("with no PF free agents the card is %v, want No players match", got)
	}
}

// scheduled is m once the schedule lands. The league's day is the Tuesday
// of week 3 (day 1 is a Tuesday, so week 3 runs from day 14 to day 20),
// and a pickup made now first scores on day 15. Day 21 is week 4.
func scheduled(m tea.Model) tea.Model {
	l := rosterLeague()
	l.ScoringPeriodID, l.Status.CurrentMatchupPeriod, l.Status.TransactionScoringPeriod = 14, 3, 15
	l.Settings.ScheduleSettings.MatchupPeriods = map[int][]int{3: {3}}
	m, _ = m.Update(fetched[espn.League]{at: fetchedAt.Add(time.Second), val: l})
	m, _ = m.Update(fetched[espn.ProSchedule]{at: fetchedAt, val: espn.ProSchedule{
		Day1: time.Date(2026, 10, 20, 0, 0, 0, 0, espn.Eastern),
		Days: map[int][]int{
			13: {12, 15, 17, 20, 21}, // LAL
			9:  {14, 16, 19},         // GSW
			2:  {13, 21},             // BOS
			1:  {15, 16, 17, 18},     // ATL
		},
	}})
	return m
}

func TestFreeAgentsSortCyclesAvgGamesL7OwnTrend(t *testing.T) {
	m := scheduled(freeAgentsPage(t, nil,
		rated("Steady", 30, 20, 10, 0),
		rated("Hot", 20, 40, 5, -3),
		rated("Popular", 10, 10, 90, 1),
		rated("Rising", 25, 15, 1, 8),
		freeAgent("Unseen", []int{atC}, 1, 50),
	))
	for _, want := range [][]string{
		{"Steady", "Rising", "Hot", "Popular", "Unseen"},
		{"Unseen", "Steady", "Rising", "Hot", "Popular"},
		{"Hot", "Steady", "Rising", "Popular", "Unseen"},
		{"Popular", "Unseen", "Steady", "Hot", "Rising"},
		{"Rising", "Popular", "Steady", "Unseen", "Hot"},
	} {
		if got := listNames(m); !slices.Equal(got, want) {
			t.Errorf("list = %v, want %v", got, want)
		}
		m = press(m, keys("s")...)
	}
}

// numbered is n free agents at C named P01, P02, and so on, in that order
// by season average.
func numbered(n int) []espn.PoolPlayer {
	var players []espn.PoolPlayer
	for i := 1; i <= n; i++ {
		p := rated(fmt.Sprintf("P%02d", i), float64(100-i), 0, 1, 0)
		p.ID = i
		players = append(players, p)
	}
	return players
}

func listTitleLine(m tea.Model) string {
	return words(lineWith(view(m), "Free agents"))
}

func TestFreeAgentsListScrollsToKeepTheCursorShown(t *testing.T) {
	m := freeAgentsPage(t, nil, numbered(25)...)
	if got := listTitleLine(m); !strings.Contains(got, "Free agents · 25 · 1–17 ▼") {
		t.Errorf("title = %q, want the count, the rows shown, and ▼ for more below", got)
	}
	m = press(m, slices.Repeat([]tea.KeyPressMsg{downKey}, 16)...)
	if names := listNames(m); names[0] != "P01" {
		t.Errorf("the cursor on the last row shown scrolled the list to %s", names[0])
	}
	m = press(m, downKey)
	names := listNames(m)
	_, selected := listRows(m)
	if len(names) != faListRows || names[0] != "P02" || !strings.HasPrefix(selected, "P18 ") {
		t.Errorf("one past the last row shown: rows %v with %q selected, want P02 to P18 with P18 selected", names, selected)
	}
	if got := listTitleLine(m); !strings.Contains(got, "2–18 ▲ ▼") {
		t.Errorf("title = %q, want rows 2–18 with more above and below", got)
	}
	m = press(m, slices.Repeat([]tea.KeyPressMsg{downKey}, 20)...)
	if _, selected := listRows(m); !strings.HasPrefix(selected, "P25 ") {
		t.Errorf("selected %q at the bottom, want P25", selected)
	}
	if got := listTitleLine(m); !strings.Contains(got, "9–25 ▲") || strings.Contains(got, "▼") {
		t.Errorf("title = %q at the bottom, want 9–25 with more above only", got)
	}
	if got := card(m); got[0] != "P25" {
		t.Errorf("card shows %q, want the selected P25", got[0])
	}
	m = press(m, keys("s")...)
	if _, selected := listRows(m); !strings.HasPrefix(selected, "P01 ") {
		t.Errorf("after a sort change %q is selected, want the first row", selected)
	}
}

func TestFreeAgentsRefreshKeepsTheCursorInTheList(t *testing.T) {
	m := freeAgentsPage(t, nil, numbered(25)...)
	m = press(m, slices.Repeat([]tea.KeyPressMsg{downKey}, 20)...)
	m, _ = m.Update(fetched[[]espn.PoolPlayer]{at: fetchedAt.Add(time.Minute), val: numbered(5)})
	names := listNames(m)
	if _, selected := listRows(m); len(names) != 5 || !strings.HasPrefix(selected, "P05 ") {
		t.Errorf("after the list shrank to 5: rows %v with %q selected, want all 5 with P05 selected", names, selected)
	}
	if got := card(m); got[0] != "P05" {
		t.Errorf("card shows %q, want P05", got[0])
	}
	checkFits(t, m.View().Content, 30)
}

func TestFreeAgentsRefreshKeepsTheSamePlayerSelected(t *testing.T) {
	m := freeAgentsPage(t, nil, numbered(25)...)
	m = press(m, slices.Repeat([]tea.KeyPressMsg{downKey}, 11)...)
	players := numbered(25)
	m, _ = m.Update(fetched[[]espn.PoolPlayer]{at: fetchedAt.Add(time.Minute), val: slices.Delete(players, 4, 5)})
	if _, selected := listRows(m); !strings.HasPrefix(selected, "P12 ") {
		t.Errorf("after P05 left the list %q is selected, want P12 still", selected)
	}
	if got := card(m); got[0] != "P12" {
		t.Errorf("card shows %q, want P12", got[0])
	}
}

func TestManyPositionsShortenToTheFirstAndACount(t *testing.T) {
	swing := freeAgent("Swing Man", []int{atPG, atSG, atSF}, 13, 100, split("002027", 30))
	swing.Player.Ownership.PercentChange = -0.04
	m := freeAgentsPage(t, nil, swing)
	rows, _ := listRows(m)
	if want := "Swing Man PG+2 LAL - 30.0 - - 100.0% 0.0"; len(rows) != 1 || rows[0] != want {
		t.Errorf("row = %q, want %q", rows, want)
	}
	if got := card(m); got[1] != "PG/SG/SF · LAL · 100.0% owned" {
		t.Errorf("card subtitle = %q, want every position when it fits", got[1])
	}
}

func TestFreeAgentsPageFitsTheWindow(t *testing.T) {
	long := freeAgent("Free Agent With A Name Far Too Long For Any Column", []int{atPG, atSG, atSF, atPF, atC}, 1, 100, split("002027", 100))
	long.Player.InjuryStatus = "SUSPENSION"
	long.Player.Ownership.PercentChange = -12.5
	m := freeAgentsPage(t, []espn.RosterEntry{onSlots(11, "Roster Player With A Very Long Name", []int{atPG}, 1)}, append(numbered(49), long)...)
	got := m.View().Content
	checkFits(t, got, 30)
	if lines := strings.Split(got, "\n"); len(lines) != 30 {
		t.Errorf("page is %d lines, want the full 30 so the footer sits at the bottom", len(lines))
	}
}

// statLine is a split with these games played and per-game averages.
func statLine(id string, gp, fpts float64, avg espn.StatLine) espn.StatSplit {
	return espn.StatSplit{ID: id, AppliedAverage: fpts, Stats: espn.StatLine{statGamesPlayed: gp}, AverageStats: avg}
}

func TestFreeAgentCardLeadsWithFantasyPointsThenHisBoxScore(t *testing.T) {
	center := freeAgent("Aday Mara", []int{atC}, 25, 30.8,
		statLine("002027", 21, 28.75, espn.StatLine{40: 23.62, 0: 11.1, 6: 8, 3: 2, 2: 0.24, 1: 1.8, 11: 1.6, 19: 0.6314, 20: 1, 17: 0}),
	)
	center.Player.InjuryStatus = "DAY_TO_DAY"
	got := card(freeAgentsPage(t, nil, center))
	for i, line := range got {
		got[i] = strings.Trim(line, "─ ")
	}
	want := []string{
		"Aday Mara DTD",
		"C · OKC · 30.8% owned",
		"28.8 FPTS 23.6 min",
		"Per game",
		"11.1 PTS 8.0 REB 2.0 AST",
		"0.2 STL 1.8 BLK 0.0 3PM",
		".631 FG% 1.00 FT% 1.6 TO",
	}
	if !slices.Equal(got[:min(len(got), len(want))], want) {
		t.Errorf("card:\n%s\nwant it to start:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestFreeAgentCardSaysWhenHeHasNotPlayedThisSeason(t *testing.T) {
	unplayed := freeAgent("Hurt Center", []int{atC}, 25, 30, espn.StatSplit{ID: "002027"})
	if got := card(freeAgentsPage(t, nil, unplayed)); !slices.Contains(got, "No games this season") {
		t.Errorf("card:\n%s\nwant No games this season", strings.Join(got, "\n"))
	}
}

// onSlots is a player on my roster in this lineup slot, eligible at these
// slots, with this season average.
func onSlots(slot int, name string, eligible []int, avg float64) espn.RosterEntry {
	e := rostered(slot, name, "ACTIVE", split("002027", avg))
	e.PlayerPoolEntry.Player.EligibleSlots = eligible
	return e
}

func TestWouldReplaceListsSamePositionPlayersLowestAverageFirst(t *testing.T) {
	unplayed := rostered(espn.SlotBench, "Never Played", "OUT")
	unplayed.PlayerPoolEntry.Player.EligibleSlots = []int{atPF, atC}
	mine := []espn.RosterEntry{
		onSlots(4, "Best Center", []int{atC}, 40),
		onSlots(11, "Mid Center", []int{atPF, atC}, 28.3),
		onSlots(espn.SlotBench, "Weak Center", []int{atC}, 25.6),
		onSlots(11, "Fine Center", []int{atC}, 30),
		onSlots(espn.SlotIR, "Hurt Center", []int{atC}, 5),
		onSlots(0, "Weak Guard", []int{atPG}, 10),
		unplayed,
	}
	m := freeAgentsPage(t, mine, freeAgent("Pickup Center", []int{atC}, 25, 30, split("002027", 28.8)))
	got := card(m)
	i := slices.IndexFunc(got, func(line string) bool { return strings.Contains(line, "Would replace · season Avg") })
	if i < 0 {
		t.Fatalf("card has no Would replace:\n%s", strings.Join(got, "\n"))
	}
	want := []string{"BE Never Played -", "BE Weak Center 25.6 +3.2", "UT Mid Center 28.3 +0.5"}
	if got := got[i+1:]; !slices.Equal(got, want) {
		t.Errorf("Would replace:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestFreeAgentsFooterListsThePageKeys(t *testing.T) {
	_, footer := headerAndFooter(freeAgentsPage(t, nil, numbered(1)...))
	if !strings.HasPrefix(words(footer), "↑↓ select p pos s sort tab next") {
		t.Errorf("footer = %q, want the page keys before the keys every page has", footer)
	}
}

const today = 30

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

// scoredToday gives each player his last game, from yesterday, and the
// named players a game today with these points.
func scoredToday(s espn.MatchupSide, total float64, points map[string]float64) espn.MatchupSide {
	s.PointsByScoringPeriod = map[int]float64{today - 1: 999, today: total}
	for i := range s.RosterForCurrentScoringPeriod.Entries {
		p := &s.RosterForCurrentScoringPeriod.Entries[i].PlayerPoolEntry.Player
		p.Stats = append(p.Stats, game(today-1, 77))
		if pts, ok := points[p.FullName]; ok {
			p.Stats = append(p.Stats, game(today, pts))
		}
	}
	return s
}

func onTeam(proTeam int, e espn.RosterEntry) espn.RosterEntry {
	e.PlayerPoolEntry.Player.ProTeamID = proTeam
	return e
}

// matchupLeague is in week 5 of the schedule. Day 1 is a Tuesday, so the
// week is days 28 to 34, Monday Nov 16 to Sunday Nov 22, and today is Wed
// Nov 18.
func matchupLeague() espn.League {
	l := espn.League{ScoringPeriodID: today, Teams: []espn.Team{
		team(1, 1, "Their Team", "{THEM}"),
		team(myTeam, 2, "My Team", "{ME}"),
		team(7, 3, "Other Team", "{OTHER}"),
		team(8, 4, "Another Team", "{OTHER}"),
	}}
	l.Status.CurrentMatchupPeriod = 5
	l.Settings.ScheduleSettings.MatchupPeriods = map[int][]int{1: {1}, 5: {5}, 6: {6}}
	return l
}

func myMatchupModel(t *testing.T, matchups ...espn.Matchup) tea.Model {
	t.Helper()
	m, cmd := newTestModel().Update(fetched[espn.League]{at: fetchedAt, val: matchupLeague()})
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

// awayMatchups has my team away to Their Team. My bench guy has no game
// today.
func awayMatchups() []espn.Matchup {
	other := side(8, 10)
	away := scoredToday(lineupSide(myTeam, 843, []espn.RosterEntry{
		entry(12, "My Bench Guy", "ACTIVE"),
		entry(0, "My Point Guy", "ACTIVE"),
		entry(4, longCenter, "ACTIVE"),
	}, map[string]float64{"My Point Guy": 301.5, longCenter: 120}),
		42.5, map[string]float64{"My Point Guy": 12.5, longCenter: 30})
	home := scoredToday(lineupSide(1, 812.5, []espn.RosterEntry{
		entry(1, "Their Shooting Guy", "ACTIVE"),
		entry(0, "Their Point Guy", "ACTIVE"),
	}, map[string]float64{"Their Point Guy": 200, "Their Shooting Guy": 99.5}),
		27.5, map[string]float64{"Their Point Guy": 20, "Their Shooting Guy": 7.5})
	return []espn.Matchup{{Home: side(7, 5), Away: &other}, {Home: home, Away: &away}}
}

// scoreHeader is the two lines of team names, week scores, and today's
// totals.
func scoreHeader(t *testing.T, got string) []string {
	t.Helper()
	lines := strings.Split(got, "\n")
	for i, line := range lines {
		if strings.Contains(line, "My Team") && i+2 <= len(lines) {
			return lines[i : i+2]
		}
	}
	t.Fatalf("no score header with My Team:\n%s", got)
	return nil
}

func checkScores(t *testing.T, got string, header, rows []string) {
	t.Helper()
	if strings.Contains(got, "Player points") {
		t.Errorf("the page still has a Player points line:\n%s", got)
	}
	for i, line := range scoreHeader(t, got) {
		if h := words(line); h != header[i] {
			t.Errorf("header line %d = %q, want %q:\n%s", i, h, header[i], got)
		}
	}
	checkRows(t, got, rows...)
}

// checkRows checks that each row is a line of the page, word for word.
func checkRows(t *testing.T, got string, rows ...string) {
	t.Helper()
	shown := map[string]bool{}
	for _, line := range strings.Split(got, "\n") {
		shown[words(line)] = true
	}
	for _, row := range rows {
		if !shown[row] {
			t.Errorf("no row %q:\n%s", row, got)
		}
	}
}

func checkWidth(t *testing.T, got string) {
	t.Helper()
	for _, line := range strings.Split(got, "\n") {
		if w := ansi.StringWidth(line); w > appWidth {
			t.Errorf("line is %d cells, want at most %d: %q", w, appWidth, line)
		}
	}
}

// longCenter is too long for the name column, so the row shortens it.
const longCenter = "My Center With A Very Long Name That Runs Past Every Column"

var (
	todayRows = []string{
		"My Point Guy 12.5 PG 20.0 Their Point Guy",
		"SG 7.5 Their Shooting Guy",
		"M. Center With A Very 30.0 C",
		"┄┄┄ Bench ┄┄┄",
		"My Bench Guy - BE",
	}
	weekRows = []string{
		"My Point Guy 301.5 PG 200.0 Their Point Guy",
		"SG 99.5 Their Shooting Guy",
		"M. Center With A Very 120.0 C",
		"┄┄┄ Bench ┄┄┄",
		"My Bench Guy - BE",
	}
	awayHeader    = []string{"My Team 843.0 812.5 Their Team", "42.5 today today 27.5"}
	wKey          = tea.KeyPressMsg{Code: 'w', Text: "w"}
	releaseEvents = tea.KeyboardEnhancementsMsg{Flags: ansi.KittyDisambiguateEscapeCodes | ansi.KittyReportEventTypes}
)

func TestMyMatchupPairsMyPlayersWithTheirsAroundTheSlot(t *testing.T) {
	got := myMatchupTab(t, awayMatchups()...)

	checkScores(t, got, awayHeader, todayRows)
	pg := lineWith(got, "My Point Guy")
	if !strings.HasPrefix(pg, "My Point Guy") || !strings.HasSuffix(pg, "Their Point Guy") || ansi.StringWidth(pg) != appWidth {
		t.Errorf("PG row = %q, want my player at the left edge and theirs flush right at %d cells", pg, appWidth)
	}
	// The slot sits in the middle of the page, at the same column on every row.
	middle := (appWidth - 3) / 2
	for name, slot := range map[string]string{"My Point Guy": "PG", "Their Shooting Guy": "SG", "M. Center": "C", "My Bench Guy": "BE"} {
		if cell := strings.TrimSpace(lineWith(got, name)[middle : middle+3]); cell != slot {
			t.Errorf("row of %s has %q in the middle, want %s:\n%s", name, cell, slot, got)
		}
	}
	if bar := lineWith(got, "━"); bar != strings.Repeat("━", appWidth) {
		t.Errorf("bar under the scores = %q, want it across the page", bar)
	}
	if strings.Contains(got, "Other Team") {
		t.Errorf("a matchup I am not in is showing:\n%s", got)
	}
	checkWidth(t, got)
}

func TestMyMatchupBoldsTheHigherPointsGreen(t *testing.T) {
	raw := myMatchupModel(t, awayMatchups()...).View().Content
	if row := lineWith(raw, "My Point Guy"); !strings.Contains(row, winner.Render("20.0")) || !strings.Contains(row, faint.Render("12.5")) {
		t.Errorf("PG row = %q, want their 20.0 bold green and my 12.5 faint", row)
	}
	if row := lineWith(raw, "My Bench Guy"); !strings.Contains(row, faint.Render("-")) {
		t.Errorf("bench row = %q, want a faint -", row)
	}
}

func TestMyMatchupShowsWeekWhileWIsHeld(t *testing.T) {
	m, _ := myMatchupModel(t, awayMatchups()...).Update(releaseEvents)
	got := view(m)
	if _, footer := headerAndFooter(m); !strings.Contains(words(footer), "hold w week") {
		t.Errorf("footer = %q, want a hint to hold w", footer)
	}
	before := strings.Join(scoreHeader(t, got), "\n")
	for i := 1; i <= 2; i++ {
		m = press(m, wKey)
		got := view(m)
		checkScores(t, got, awayHeader, weekRows)
		if h := strings.Join(scoreHeader(t, got), "\n"); h != before {
			t.Errorf("after press %d, header changed from\n%s\nto\n%s", i, before, h)
		}
	}

	m, _ = m.Update(tea.KeyReleaseMsg{Code: 'w'})
	checkScores(t, view(m), awayHeader, todayRows)
}

func TestMyMatchupWTogglesWeekWithoutReleaseEvents(t *testing.T) {
	m := myMatchupModel(t, awayMatchups()...)
	if _, footer := headerAndFooter(m); !strings.HasPrefix(words(footer), "← → day w week") {
		t.Errorf("footer = %q, want w week", footer)
	}
	m = press(m, wKey)
	checkScores(t, view(m), awayHeader, weekRows)
	if _, footer := headerAndFooter(m); !strings.HasPrefix(words(footer), "← → day w today") {
		t.Errorf("footer while showing the week = %q, want w today", footer)
	}
	m = press(m, wKey)
	checkScores(t, view(m), awayHeader, todayRows)
}

func TestMyMatchupShowsBye(t *testing.T) {
	m := myMatchupModel(t, espn.Matchup{Home: scoredToday(
		lineupSide(myTeam, 42, []espn.RosterEntry{entry(0, "My Point Guy", "ACTIVE")}, map[string]float64{"My Point Guy": 42}),
		6, map[string]float64{"My Point Guy": 6},
	)})
	for _, row := range []string{"My Point Guy 6.0 PG", "My Point Guy 42.0 PG"} {
		got := view(m)
		checkScores(t, got, []string{"My Team 42.0 Bye this week", "6.0 today"}, []string{row})
		checkWidth(t, got)
		m = press(m, wKey)
	}
}

// gameMatchup puts my point guy, my center, and my injured player on team
// 17, which plays their point guy's team 27. Their shooting guy's team
// has no game today.
func gameMatchup() espn.Matchup {
	mine := scoredToday(lineupSide(myTeam, 100, []espn.RosterEntry{
		onTeam(17, entry(0, "My Point Guy", "ACTIVE")),
		onTeam(17, entry(4, "My Center", "ACTIVE")),
		onTeam(17, entry(13, "My Hurt Guy", "OUT")),
	}, nil), 42.5, map[string]float64{"My Point Guy": 12.5, "My Center": 30})
	theirs := scoredToday(lineupSide(1, 90, []espn.RosterEntry{
		onTeam(27, entry(0, "Their Point Guy", "ACTIVE")),
		onTeam(2, entry(1, "Their Shooting Guy", "ACTIVE")),
	}, nil), 20, map[string]float64{"Their Point Guy": 20})
	return espn.Matchup{Home: theirs, Away: &mine}
}

// withGame lands the scoreboard and who is on the floor: my point guy is
// on it, their point guy sits, and my center is not in the box score.
func withGame(m tea.Model, g espn.Game) tea.Model {
	g.ID, g.Teams = "8", []int{17, 27}
	m, _ = m.Update(fetched[[]espn.Game]{at: fetchedAt, val: []espn.Game{g}})
	m, _ = m.Update(fetched[map[int]bool]{at: fetchedAt, val: map[int]bool{myTeam * 100: true, 100: false}})
	return m
}

func TestMyMatchupTagsEachPlayerWithHisGame(t *testing.T) {
	live := func(period int, clock string, brk bool) espn.Game {
		return espn.Game{State: espn.GameLive, Period: period, Clock: clock, Break: brk}
	}
	tests := []struct {
		name string
		game espn.Game
		when string
		live bool
	}{
		{"third quarter", live(3, "4:12", false), "Q3 4:12", true},
		{"halftime", live(2, "0.0", true), "Half", true},
		{"end of the first", live(1, "0.0", true), "End Q1", true},
		{"overtime", live(5, "2:03", false), "OT 2:03", true},
		{"second overtime", live(6, "0:30", false), "2OT 0:30", true},
		{"final", espn.Game{State: espn.GameFinal, Period: 4}, "Final", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := view(withGame(myMatchupModel(t, gameMatchup()), tt.game))
			pg := fmt.Sprintf("My Point Guy %s 12.5 PG 20.0 %s Their Point Guy", tt.when, tt.when)
			if tt.live {
				pg = fmt.Sprintf("My Point Guy ● %s 12.5 PG 20.0 %s ○ Their Point Guy", tt.when, tt.when)
			}
			checkRows(t, got,
				pg,
				"My Center "+tt.when+" 30.0 C",
				"SG - Their Shooting Guy",
				"My Hurt Guy OUT - IR",
			)
			checkWidth(t, got)
		})
	}
}

func TestMyMatchupTodayShowsDashUntilTipOff(t *testing.T) {
	start := time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC)
	mu := gameMatchup()
	for _, s := range []*espn.MatchupSide{&mu.Home, mu.Away} {
		for i := range s.RosterForCurrentScoringPeriod.Entries {
			s.RosterForCurrentScoringPeriod.Entries[i].PlayerPoolEntry.Player.Stats = []espn.StatSplit{game(today-1, 77)}
		}
	}
	got := view(withGame(myMatchupModel(t, mu), espn.Game{State: espn.GamePre, Start: start}))
	tip := start.Local().Format("3:04pm")
	checkRows(t, got, "My Point Guy "+tip+" - PG - "+tip+" Their Point Guy", "My Center "+tip+" - C")
}

// dayServer stands in for ESPN on every day of the matchup. Yesterday (day
// 29) my yesterday guy started and his game is over, and tomorrow (day 31)
// my tomorrow guy starts and his game has not tipped off. Any other day has
// the lineups of awayMatchups. While down is set, box scores fail.
type dayServer struct {
	down  bool
	dates []string // each scoreboard request's dates value
}

var tomorrowTip = time.Date(2026, 11, 20, 0, 30, 0, 0, time.UTC)

func (s *dayServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	if r.URL.Path == "/scoreboard" {
		s.dates = append(s.dates, q.Get("dates"))
		state, start := "post", tomorrowTip.AddDate(0, 0, -2)
		if q.Get("dates") == "20261119" {
			state, start = "pre", tomorrowTip
		}
		fmt.Fprintf(w, `{"events": [{"id": "8", "date": "%s", "status": {"type": {"state": "%s"}},
			"competitions": [{"competitors": [{"team": {"id": "17"}}, {"team": {"id": "27"}}]}]}]}`, start.Format("2006-01-02T15:04Z07:00"), state)
		return
	}
	if s.down {
		http.Error(w, "ESPN is down", http.StatusInternalServerError)
		return
	}
	matchups := awayMatchups()
	switch q.Get("scoringPeriodId") {
	case "29":
		matchups = dayMatchup("My Yesterday Guy", game(29, 21.5))
	case "31":
		matchups = dayMatchup("My Tomorrow Guy", game(29, 21.5))
	}
	json.NewEncoder(w).Encode(map[string]any{"schedule": matchups})
}

// dayMatchup has only this player, on team 17, in my lineup.
func dayMatchup(name string, stats ...espn.StatSplit) []espn.Matchup {
	mine := lineupSide(myTeam, 843, []espn.RosterEntry{onTeam(17, rostered(0, name, "ACTIVE", stats...))}, map[string]float64{name: 88})
	return []espn.Matchup{{Home: side(1, 812.5), Away: &mine}}
}

// dayPage is My Matchup on today after a finished round, with every request
// going to the returned server.
func dayPage(t *testing.T) (tea.Model, *dayServer) {
	t.Helper()
	s := &dayServer{}
	srv := httptest.NewServer(s)
	t.Cleanup(srv.Close)
	m := loadedModel(t)
	m.client.BaseURL, m.client.ScoreboardURL = srv.URL, srv.URL+"/scoreboard"
	m.league.val, m.matchups.val = matchupLeague(), awayMatchups()
	m.schedule.val.Day1 = time.Date(2026, 10, 20, 0, 0, 0, 0, espn.Eastern)
	return m, s
}

// step presses a key and lands the fetch it starts.
func step(m tea.Model, key tea.KeyPressMsg) tea.Model {
	m, cmd := m.Update(key)
	return landAll(m, cmd)
}

func landAll(m tea.Model, cmd tea.Cmd) tea.Model {
	for _, msg := range runAll(cmd) {
		m, _ = m.Update(msg)
	}
	return m
}

func checkIdle(t *testing.T, m tea.Model) {
	t.Helper()
	if got := m.(model).pending; got != 0 {
		t.Errorf("pending = %d once every fetch landed, want 0", got)
	}
}

var (
	leftKey  = tea.KeyPressMsg{Code: tea.KeyLeft}
	rightKey = tea.KeyPressMsg{Code: tea.KeyRight}

	yesterdayHeader = []string{"My Team 843.0 812.5 Their Team", "999.0 Tue Nov 17 Tue Nov 17 999.0"}
	tomorrowHeader  = []string{"My Team 843.0 812.5 Their Team", "0.0 Thu Nov 19 Thu Nov 19 0.0"}
	yesterdayRows   = []string{"My Yesterday Guy Final 21.5 PG"}
)

func TestMyMatchupStepsBackAndForwardThroughTheDays(t *testing.T) {
	m, _ := dayPage(t)
	m, cmd := m.Update(leftKey)
	checkScores(t, view(m), yesterdayHeader, []string{"Loading Tue Nov 17..."})
	m = landAll(m, cmd)
	checkScores(t, view(m), yesterdayHeader, yesterdayRows)
	checkWidth(t, view(m))
	checkIdle(t, m)

	m = press(m, wKey)
	checkScores(t, view(m), yesterdayHeader, []string{"My Yesterday Guy Final 88.0 PG"})
	if _, footer := headerAndFooter(m); !strings.HasPrefix(words(footer), "← → day w Tue Nov 17") {
		t.Errorf("footer while showing the week = %q, want w to name the day it returns to", footer)
	}
	m = press(m, wKey)

	m, cmd = m.Update(rightKey)
	if cmd != nil {
		t.Error("stepping onto today started a fetch, want the live data already held")
	}
	checkScores(t, view(m), awayHeader, todayRows)
	m, _ = m.Update(fetched[[]espn.Matchup]{at: time.Now(), val: []espn.Matchup{{Home: side(myTeam, 850)}}})
	if got := view(m); !strings.Contains(got, "850.0") {
		t.Errorf("today does not show the latest live score:\n%s", got)
	}

	m, srv := dayPage(t)
	m = step(m, tea.KeyPressMsg{Code: 'l', Text: "l"})
	checkScores(t, view(m), tomorrowHeader, []string{"My Tomorrow Guy " + tomorrowTip.Local().Format("3:04pm") + " - PG"})
	m = step(step(m, tea.KeyPressMsg{Code: 'h', Text: "h"}), tea.KeyPressMsg{Code: 'h', Text: "h"})
	checkScores(t, view(m), yesterdayHeader, yesterdayRows)
	if want := []string{"20261119", "20261117"}; !slices.Equal(srv.dates, want) {
		t.Errorf("asked the scoreboard for dates %v, want %v", srv.dates, want)
	}
}

func TestMyMatchupStopsAtTheMatchupsFirstAndLastDay(t *testing.T) {
	inWeek1 := func(m tea.Model) tea.Model {
		one := m.(model)
		one.league.val.ScoringPeriodID, one.league.val.Status.CurrentMatchupPeriod = 3, 1
		return one
	}
	page, _ := dayPage(t)
	tests := []struct {
		name  string
		m     tea.Model
		key   tea.KeyPressMsg
		steps int
		label string
	}{
		{"first day", page, leftKey, 2, "Mon Nov 16"},
		{"last day", page, rightKey, 4, "Sun Nov 22"},
		{"first day of the season", inWeek1(page), leftKey, 2, "Tue Oct 20"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := tt.m
			for range tt.steps {
				m = step(m, tt.key)
			}
			m, cmd := m.Update(tt.key)
			if cmd != nil {
				t.Error("a step past the end started a fetch")
			}
			if got := scoreHeader(t, view(m))[1]; !strings.Contains(got, tt.label) {
				t.Errorf("day line = %q, want it to stop at %s", words(got), tt.label)
			}
			checkIdle(t, m)
		})
	}
}

func TestMyMatchupStaysOnTodayUntilTheScheduleLoads(t *testing.T) {
	m := myMatchupModel(t, awayMatchups()...)
	m, cmd := m.Update(leftKey)
	if cmd != nil {
		t.Error("left started a fetch before the schedule loaded")
	}
	checkScores(t, view(m), awayHeader, todayRows)
}

func TestLateDayDoesNotReplaceTheDayShown(t *testing.T) {
	m, _ := dayPage(t)
	m, yesterday := m.Update(leftKey)
	m = press(m, rightKey)
	m, tomorrow := m.Update(rightKey)
	m = landAll(m, tomorrow)
	before := viewMyMatchup(m.(model))
	if !strings.Contains(before, "My Tomorrow Guy") {
		t.Fatalf("tomorrow's lineup is not showing:\n%s", before)
	}
	m = landAll(m, yesterday)
	if got := viewMyMatchup(m.(model)); got != before {
		t.Errorf("yesterday landed late and changed tomorrow's page from\n%s\nto\n%s", before, got)
	}
	checkIdle(t, m)

	// Its data was kept, so going back shows it while it is fetched again.
	m = press(m, leftKey, leftKey)
	checkScores(t, view(m), yesterdayHeader, yesterdayRows)
}

func TestFailedDayShowsItsErrorUntilARefreshLoadsIt(t *testing.T) {
	m, srv := dayPage(t)
	srv.down = true
	m = step(m, leftKey)
	got := view(m)
	checkScores(t, got, yesterdayHeader, []string{"Could not load Tue Nov 17:"})
	if !strings.Contains(got, "ESPN is down") {
		t.Errorf("the page does not say why the day failed:\n%s", got)
	}
	checkIdle(t, m)
	checkScores(t, view(press(m, rightKey)), awayHeader, todayRows)

	srv.down = false
	idle := m.(model)
	idle.lastFull = time.Now().Add(-manualGap)
	m = press(idle, tea.KeyPressMsg{Code: 'r', Text: "r"})
	m, _ = m.Update(fetched[[]espn.Game]{at: time.Now()})
	m, cmd := m.Update(fetched[espn.League]{at: time.Now(), val: matchupLeague()})
	m = landAll(m, cmd)
	checkScores(t, view(m), yesterdayHeader, yesterdayRows)
	checkIdle(t, m)
}

func TestShownDayFollowsTheLeagueWhenItMovesOn(t *testing.T) {
	leagueOn := func(day, period int) fetched[espn.League] {
		l := matchupLeague()
		l.ScoringPeriodID, l.Status.CurrentMatchupPeriod = day, period
		return fetched[espn.League]{at: time.Now(), val: l}
	}
	dayLine := func(m tea.Model) string { return words(scoreHeader(t, view(m))[1]) }

	m, _ := dayPage(t)
	m = step(m, leftKey)
	if m, _ = m.Update(leagueOn(35, 6)); dayLine(m) != "0.0 today today 0.0" {
		t.Errorf("day line in the next matchup = %q, want today", dayLine(m))
	}

	// Tomorrow becomes today, and the page then follows today.
	m, _ = dayPage(t)
	m = step(m, rightKey)
	for _, day := range []int{31, 32} {
		if m, _ = m.Update(leagueOn(day, 5)); dayLine(m) != "0.0 today today 0.0" {
			t.Errorf("day line on day %d = %q, want today", day, dayLine(m))
		}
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

func TestRosterFitsTheWindowHoldingAStarterWithTwoBenched(t *testing.T) {
	entries := fullRoster(2)
	entries[0].PlayerPoolEntry.Player.EligibleSlots = []int{0, 11, 12, 13}
	m := press(rosterPage(t, rosterLeague(), myRoster(entries...)), enterKey)
	if !strings.Contains(words(view(m)), "BE Empty") {
		t.Fatal("holding a starter shows no open bench seat")
	}
	checkFits(t, m.View().Content, 30)
}
