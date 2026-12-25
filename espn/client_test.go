package espn

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

const myTeamID = 4

func fixtureClient(t *testing.T, name string) *Client {
	t.Helper()
	body, err := os.ReadFile(filepath.Join("..", "testdata", "fixtures", name+".json"))
	if errors.Is(err, fs.ErrNotExist) {
		t.Skipf("no %s fixture: run `go run ./cmd/fetchfixtures` from the repo root first", name)
	}
	if err != nil {
		t.Fatal(err)
	}
	return serverClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write(body)
	})
}

func serverClient(t *testing.T, handler http.HandlerFunc) *Client {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	c := NewClient(Credentials{EspnS2: "fake-s2", SWID: "{FAKE-SWID}", LeagueID: 123}, 2027)
	c.BaseURL, c.WriteURL = srv.URL, srv.URL
	return c
}

func TestLeague(t *testing.T) {
	league, err := fixtureClient(t, "league").League(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(league.Teams) != 10 {
		t.Errorf("got %d teams, want 10", len(league.Teams))
	}
	if got := league.Settings.ScoringSettings.ScoringType; got != "H2H_POINTS" {
		t.Errorf("scoring type = %q, want H2H_POINTS", got)
	}
	if got := league.Settings.ScheduleSettings.MatchupPeriodCount; got != 18 {
		t.Errorf("matchup periods = %d, want 18", got)
	}
	if league.Status.CurrentMatchupPeriod < 1 || league.ScoringPeriodID < 1 {
		t.Errorf("status missing: matchup period %d, scoring period %d",
			league.Status.CurrentMatchupPeriod, league.ScoringPeriodID)
	}
	var mine Team
	seeds := map[int]bool{}
	for _, team := range league.Teams {
		if team.ID == myTeamID {
			mine = team
		}
		seeds[team.PlayoffSeed] = true
	}
	for seed := 1; seed <= 10; seed++ {
		if !seeds[seed] {
			t.Errorf("no team has seed %d", seed)
		}
	}
	if mine.Name == "" {
		t.Errorf("team %d has no name", myTeamID)
	}
	if r := mine.Record.Overall; r.Wins+r.Losses+r.Ties == 0 {
		t.Errorf("team %d has an empty record", myTeamID)
	}
}

func TestRosters(t *testing.T) {
	teams, err := fixtureClient(t, "rosters").Rosters(context.Background(), 48)
	if err != nil {
		t.Fatal(err)
	}
	if len(teams) != 10 {
		t.Fatalf("got %d rosters, want 10", len(teams))
	}
	for _, team := range teams {
		if len(team.Roster.Entries) == 0 {
			t.Errorf("team %d roster is empty", team.TeamID)
		}
		for _, e := range team.Roster.Entries {
			if e.PlayerPoolEntry.Player.FullName == "" {
				t.Errorf("team %d: player %d has no name", team.TeamID, e.PlayerID)
			}
			if _, ok := LineupSlots[e.LineupSlotID]; !ok {
				t.Errorf("team %d: unknown lineup slot %d", team.TeamID, e.LineupSlotID)
			}
		}
	}
}

func TestScoreboard(t *testing.T) {
	matchups, err := fixtureClient(t, "scoreboard").Scoreboard(context.Background(), 7)
	if err != nil {
		t.Fatal(err)
	}
	checkOneWeekOfMatchups(t, matchups)
}

func TestBoxScores(t *testing.T) {
	matchups, err := fixtureClient(t, "box_scores").BoxScores(context.Background(), 7, 48)
	if err != nil {
		t.Fatal(err)
	}
	checkOneWeekOfMatchups(t, matchups)
	for _, m := range matchups {
		for _, side := range []*MatchupSide{&m.Home, m.Away} {
			if len(side.RosterForCurrentScoringPeriod.Entries) == 0 {
				t.Errorf("matchup %d team %d: no lineup", m.ID, side.TeamID)
			}
		}
	}
}

func checkOneWeekOfMatchups(t *testing.T, matchups []Matchup) {
	t.Helper()
	if len(matchups) != 5 {
		t.Fatalf("got %d matchups, want 5", len(matchups))
	}
	seen := map[int]bool{}
	var total float64
	for _, m := range matchups {
		if m.MatchupPeriodID != matchups[0].MatchupPeriodID {
			t.Errorf("matchup %d is in period %d, want %d", m.ID, m.MatchupPeriodID, matchups[0].MatchupPeriodID)
		}
		if m.Away == nil {
			t.Fatalf("matchup %d has no away team", m.ID)
		}
		for _, side := range []*MatchupSide{&m.Home, m.Away} {
			seen[side.TeamID] = true
			total += side.TotalPointsLive
			if len(side.PointsByScoringPeriod) == 0 {
				t.Errorf("team %d has no daily points", side.TeamID)
			}
		}
	}
	if len(seen) != 10 {
		t.Errorf("%d distinct teams played, want 10", len(seen))
	}
	if total == 0 {
		t.Error("every matchup score is zero")
	}
}

func TestFreeAgents(t *testing.T) {
	players, err := fixtureClient(t, "free_agents").FreeAgents(context.Background(), 48, 25)
	if err != nil {
		t.Fatal(err)
	}
	if len(players) == 0 {
		t.Fatal("no free agents")
	}
	trending := 0
	for _, p := range players {
		if p.OnTeamID != 0 || (p.Status != "FREEAGENT" && p.Status != "WAIVERS") {
			t.Errorf("%s is %s on team %d, not available", p.Player.FullName, p.Status, p.OnTeamID)
		}
		if p.Player.Ownership.PercentChange != 0 {
			trending++
		}
	}
	if trending == 0 {
		t.Error("no free agent has an ownership change; is percentChange decoded?")
	}
}

func TestProSchedule(t *testing.T) {
	s, err := fixtureClient(t, "pro_schedule").ProSchedule(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Days) != 30 {
		t.Errorf("%d teams have a schedule, want 30", len(s.Days))
	}
	for team, days := range s.Days {
		if len(days) != 82 || !slices.IsSorted(days) {
			t.Errorf("%s plays on %d days, want 82 in order", ProTeams[team], len(days))
		}
	}
	if h, m, _ := s.Day1.In(Eastern).Clock(); h != 0 || m != 0 {
		t.Errorf("day 1 is %v, want midnight Eastern", s.Day1)
	}
}

func TestProScheduleWeeksEndOnSunday(t *testing.T) {
	tuesday := ProSchedule{Day1: time.Date(2026, 10, 20, 0, 0, 0, 0, Eastern)}
	sunday := ProSchedule{Day1: time.Date(2026, 10, 18, 0, 0, 0, 0, Eastern)}
	for _, tt := range []struct {
		s          ProSchedule
		week, want int
	}{
		{tuesday, 1, 6}, {tuesday, 10, 69}, {sunday, 1, 1}, {sunday, 2, 8},
	} {
		if got := tt.s.WeekEnd(tt.week); got != tt.want {
			t.Errorf("day 1 %s: week %d ends on day %d, want %d", tt.s.Day1.Weekday(), tt.week, got, tt.want)
		}
	}
}

func TestPlayerInfo(t *testing.T) {
	players, err := fixtureClient(t, "player_info").PlayerInfo(context.Background(), []int{1, 2, 3}, 7)
	if err != nil {
		t.Fatal(err)
	}
	if len(players) != 3 {
		t.Fatalf("got %d players, want 3", len(players))
	}
	for _, p := range players {
		var games, totals int
		for _, s := range p.Player.Stats {
			switch s.ID[:2] {
			case "05":
				games++
			case "00":
				totals++
			}
		}
		if games == 0 || games > 7 || totals != 1 {
			t.Errorf("%s: %d game splits and %d season totals, want 1-7 and 1", p.Player.FullName, games, totals)
		}
	}
}

func TestPlayerInfoRejectsFewerThanOneRecentGame(t *testing.T) {
	requests := 0
	c := serverClient(t, func(w http.ResponseWriter, r *http.Request) {
		requests++
		w.Write([]byte(`{"players":[]}`))
	})
	for _, n := range []int{0, -1} {
		if _, err := c.PlayerInfo(context.Background(), []int{1}, n); err == nil {
			t.Errorf("recentGames %d: want an error", n)
		}
	}
	if requests != 0 {
		t.Errorf("made %d requests, want none", requests)
	}
}

func TestRecentActivity(t *testing.T) {
	activity, err := fixtureClient(t, "recent_activity").RecentActivity(context.Background(), 25)
	if err != nil {
		t.Fatal(err)
	}
	if len(activity) == 0 {
		t.Fatal("no activity")
	}
	for _, a := range activity {
		for _, m := range a.Messages {
			if m.MessageTypeID == 188 {
				t.Errorf("activity %s: lineup move (MOVED, 188) in recent activity", a.ID)
			}
			if _, ok := ActivityTypes[m.MessageTypeID]; !ok {
				t.Errorf("activity %s: unrequested message type %d", a.ID, m.MessageTypeID)
			}
		}
	}
}

func TestActivityMessageTeamID(t *testing.T) {
	tests := []struct {
		name string
		msg  ActivityMessage
		want int
	}{
		{"free agent added", ActivityMessage{MessageTypeID: 178, To: 3}, 3},
		{"waiver added", ActivityMessage{MessageTypeID: 180, To: 3}, 3},
		{"dropped", ActivityMessage{MessageTypeID: 179, To: 11}, 11},
		{"dropped from waivers", ActivityMessage{MessageTypeID: 181, To: 11}, 11},
		{"dropped for room", ActivityMessage{MessageTypeID: 239, From: 12, To: -1, For: 4}, 4},
		{"traded", ActivityMessage{MessageTypeID: 244, From: 4, To: 7}, 4},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.msg.TeamID(); got != tt.want {
				t.Errorf("TeamID() = %d, want %d", got, tt.want)
			}
		})
	}
}

func TestPlayers(t *testing.T) {
	names, err := fixtureClient(t, "players").Players(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(names) <= 1000 {
		t.Errorf("got %d players, want more than 1000", len(names))
	}
	for id, name := range names {
		if name == "" {
			t.Errorf("player %d has no name", id)
		}
	}
}

func TestPlayersAsksForEveryActivePlayerInTheSeason(t *testing.T) {
	var got *http.Request
	c := serverClient(t, func(w http.ResponseWriter, r *http.Request) {
		got = r
		w.Write([]byte(`[{"id":7,"fullName":"Some Player"}]`))
	})
	names, err := c.Players(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if names[7] != "Some Player" {
		t.Errorf("names = %v, want 7: Some Player", names)
	}
	if want := "/seasons/2027/players"; got.URL.Path != want {
		t.Errorf("path = %s, want %s", got.URL.Path, want)
	}
	if v := got.URL.Query(); v.Get("view") != "players_wl" || v.Get("scoringPeriodId") != "0" {
		t.Errorf("query = %s", got.URL.RawQuery)
	}
	if f := got.Header.Get("X-Fantasy-Filter"); f != `{"filterActive":{"value":true}}` {
		t.Errorf("X-Fantasy-Filter = %s, want only active players", f)
	}
}

func TestRequestCarriesCookiesViewsAndFilter(t *testing.T) {
	var got *http.Request
	c := serverClient(t, func(w http.ResponseWriter, r *http.Request) {
		got = r
		w.Write([]byte(`{"players":[]}`))
	})
	if _, err := c.FreeAgents(context.Background(), 48, 30); err != nil {
		t.Fatal(err)
	}

	if want := "/seasons/2027/segments/0/leagues/123"; got.URL.Path != want {
		t.Errorf("path = %s, want %s", got.URL.Path, want)
	}
	if v := got.URL.Query(); v.Get("view") != "kona_player_info" || v.Get("scoringPeriodId") != "48" {
		t.Errorf("query = %s", got.URL.RawQuery)
	}
	if s2, err := got.Cookie("espn_s2"); err != nil || s2.Value != "fake-s2" {
		t.Errorf("espn_s2 cookie = %v, %v", s2, err)
	}
	if swid, err := got.Cookie("SWID"); err != nil || swid.Value != "{FAKE-SWID}" {
		t.Errorf("SWID cookie = %v, %v", swid, err)
	}
	var filter struct {
		Players struct {
			Limit int `json:"limit"`
		} `json:"players"`
	}
	if err := json.Unmarshal([]byte(got.Header.Get("X-Fantasy-Filter")), &filter); err != nil {
		t.Fatalf("X-Fantasy-Filter: %v", err)
	}
	if filter.Players.Limit != 30 {
		t.Errorf("filter limit = %d, want 30", filter.Players.Limit)
	}
}

func TestErrors(t *testing.T) {
	tests := []struct {
		name         string
		status       int
		body         string
		unauthorized bool
	}{
		{"expired cookies", 401, `{"messages":["You are not authorized to view this League."],"details":[{"type":"AUTH_LEAGUE_NOT_VISIBLE"}]}`, true},
		{"forbidden", 403, `{}`, true},
		{"server error", 500, `{"messages":["oops"]}`, false},
		{"not found", 404, `{}`, false},
		{"garbage with 200", 200, `not json`, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := serverClient(t, func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tt.status)
				w.Write([]byte(tt.body))
			})
			_, err := c.League(context.Background())
			if err == nil {
				t.Fatal("want an error")
			}
			if errors.Is(err, ErrUnauthorized) != tt.unauthorized {
				t.Errorf("errors.Is(err, ErrUnauthorized) = %v, want %v (err: %v)", !tt.unauthorized, tt.unauthorized, err)
			}
			if strings.Contains(err.Error(), "fake-s2") {
				t.Errorf("error leaks the cookie: %v", err)
			}
		})
	}
}

func TestStatLineDecodesInfinity(t *testing.T) {
	var s StatLine
	if err := json.Unmarshal([]byte(`{"0": 12, "35": "Infinity"}`), &s); err != nil {
		t.Fatal(err)
	}
	if s[0] != 12 || !math.IsInf(s[35], 1) {
		t.Errorf("got %v, want PTS 12 and A/TO +Inf", s)
	}
}

func TestPlayerAverage(t *testing.T) {
	var p Player
	err := json.Unmarshal([]byte(`{"stats": [
		{"id": "002027", "appliedAverage": 31.5, "stats": {"42": 20}},
		{"id": "012027", "seasonId": 2027, "statSplitTypeId": 1}
	]}`), &p)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		split  string
		avg    float64
		played bool
	}{
		{SplitID(SplitSeasonTotal, 2027), 31.5, true},
		{SplitID(SplitLast7, 2027), 0, false},
		{SplitID(SplitLast15, 2027), 0, false},
	} {
		if avg, ok := p.Average(c.split); avg != c.avg || ok != c.played {
			t.Errorf("Average(%q) = %v, %v; want %v, %v", c.split, avg, ok, c.avg, c.played)
		}
	}
}

func TestStatLineRoundTripsInfinity(t *testing.T) {
	data, err := json.Marshal(StatLine{0: 12.5, 35: math.Inf(1)})
	if err != nil {
		t.Fatal(err)
	}
	var s StatLine
	if err := json.Unmarshal(data, &s); err != nil {
		t.Fatal(err)
	}
	if s[0] != 12.5 || !math.IsInf(s[35], 1) {
		t.Errorf("%s decoded as %v, want PTS 12.5 and A/TO +Inf", data, s)
	}
}

func TestNBAGamesParsesStartAndState(t *testing.T) {
	var cookie string
	c := serverClient(t, func(w http.ResponseWriter, r *http.Request) {
		cookie = r.Header.Get("Cookie")
		w.Write([]byte(`{"events": [
			{"id": "1", "date": "2026-12-19T23:00Z",
			 "status": {"period": 3, "displayClock": "4:12", "type": {"name": "STATUS_IN_PROGRESS", "state": "in"}},
			 "competitions": [{"competitors": [{"team": {"id": "17"}}, {"team": {"id": "27"}}]}]},
			{"id": "2", "date": "2026-12-20T01:00Z",
			 "status": {"period": 0, "displayClock": "0.0", "type": {"name": "STATUS_SCHEDULED", "state": "pre"}}},
			{"id": "3", "date": "2026-12-19T20:00Z",
			 "status": {"period": 4, "displayClock": "0.0", "type": {"name": "STATUS_FINAL", "state": "post"}}},
			{"id": "4", "date": "2026-12-19T21:00Z",
			 "status": {"type": {"name": "STATUS_POSTPONED", "state": "postponed"}}},
			{"id": "5", "date": "2026-12-19T22:00Z",
			 "status": {"period": 2, "displayClock": "0.0", "type": {"name": "STATUS_HALFTIME", "state": "in"}}},
			{"id": "6", "date": "2026-12-19T22:30Z",
			 "status": {"period": 1, "displayClock": "0.0", "type": {"name": "STATUS_END_PERIOD", "state": "in"}}}
		]}`))
	})
	c.ScoreboardURL = c.BaseURL
	games, err := c.NBAGames(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	at := func(day, hour, min int) time.Time { return time.Date(2026, 12, day, hour, min, 0, 0, time.UTC) }
	want := []Game{
		{ID: "1", Start: at(19, 23, 0), State: GameLive, Period: 3, Clock: "4:12", Teams: []int{17, 27}},
		{ID: "2", Start: at(20, 1, 0), State: GamePre, Clock: "0.0"},
		{ID: "3", Start: at(19, 20, 0), State: GameFinal, Period: 4, Clock: "0.0"},
		{ID: "4", Start: at(19, 21, 0), State: GameFinal},
		{ID: "5", Start: at(19, 22, 0), State: GameLive, Period: 2, Clock: "0.0", Break: true},
		{ID: "6", Start: at(19, 22, 30), State: GameLive, Period: 1, Clock: "0.0", Break: true},
	}
	if !reflect.DeepEqual(games, want) {
		t.Errorf("games = %+v, want %+v", games, want)
	}
	if cookie != "" {
		t.Errorf("scoreboard request sent cookies %q, want none", cookie)
	}
}

func TestNBAGamesOnAsksForItsDate(t *testing.T) {
	var query string
	c := serverClient(t, func(w http.ResponseWriter, r *http.Request) {
		query = r.URL.RawQuery
		w.Write([]byte(`{"events": [{"id": "1", "date": "2026-11-18T00:30Z", "status": {"type": {"state": "post"}}}]}`))
	})
	c.ScoreboardURL = c.BaseURL
	// Day 29 is after the clocks go back, so it is not 28 times 24 hours on.
	s := ProSchedule{Day1: time.Date(2026, 10, 20, 0, 0, 0, 0, Eastern)}
	games, err := c.NBAGamesOn(context.Background(), s.Date(29))
	if err != nil {
		t.Fatal(err)
	}
	if query != "dates=20261117" {
		t.Errorf("query for a day = %q, want dates=20261117", query)
	}
	if len(games) != 1 || games[0].State != GameFinal {
		t.Errorf("games = %+v, want the one final game", games)
	}
	if _, err := c.NBAGames(context.Background()); err != nil || query != "" {
		t.Errorf("query for today = %q (err %v), want none", query, err)
	}
}

// The summary fixture is a finished game, POR at CHA, where the last five
// players on the floor for each team are active.
func TestOnCourtFromSummaryFixture(t *testing.T) {
	body, err := os.ReadFile(filepath.Join("..", "testdata", "fixtures", "summary.json"))
	if err != nil {
		t.Fatal(err)
	}
	var cookie, event string
	c := serverClient(t, func(w http.ResponseWriter, r *http.Request) {
		cookie, event = r.Header.Get("Cookie"), r.URL.Query().Get("event")
		w.Write(body)
	})
	c.SummaryURL = c.BaseURL
	onCourt, err := c.OnCourt(context.Background(), "401910145")
	if err != nil {
		t.Fatal(err)
	}
	if event != "401910145" {
		t.Errorf("asked for event %q, want 401910145", event)
	}
	if cookie != "" {
		t.Errorf("summary request sent cookies %q, want none", cookie)
	}

	var fixture struct {
		Boxscore struct {
			Players []struct {
				Team struct {
					Abbreviation string `json:"abbreviation"`
				} `json:"team"`
				Statistics []struct {
					Athletes []struct {
						Athlete struct {
							ID string `json:"id"`
						} `json:"athlete"`
					} `json:"athletes"`
				} `json:"statistics"`
			} `json:"players"`
		} `json:"boxscore"`
	}
	if err := json.Unmarshal(body, &fixture); err != nil {
		t.Fatal(err)
	}
	players := 0
	for _, team := range fixture.Boxscore.Players {
		on := 0
		for _, a := range team.Statistics[0].Athletes {
			id, err := strconv.Atoi(a.Athlete.ID)
			if err != nil {
				t.Fatal(err)
			}
			players++
			court, ok := onCourt[id]
			if !ok {
				t.Errorf("player %d of %s is missing", id, team.Team.Abbreviation)
			}
			if court {
				on++
			}
		}
		if on != 5 {
			t.Errorf("%s has %d players on the floor, want 5", team.Team.Abbreviation, on)
		}
	}
	if len(onCourt) != players {
		t.Errorf("got %d players, want the box score's %d", len(onCourt), players)
	}
}
