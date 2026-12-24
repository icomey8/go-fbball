package main

import (
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"fbball_tui/espn"
)

func TestWaitFollowsGamesAndTheFullRound(t *testing.T) {
	now := evening
	game := func(state espn.GameState, start time.Duration) espn.Game {
		return espn.Game{Start: now.Add(start), State: state}
	}
	tests := []struct {
		name     string
		games    []espn.Game
		lastFull time.Time
		want     time.Duration
	}{
		{"no games: until the next full round", nil, now.Add(-5 * time.Minute), 10 * time.Minute},
		{"a game on", []espn.Game{game(espn.GameFinal, -3*time.Hour), game(espn.GameLive, -time.Hour)}, now, liveEvery},
		{"next tip-off before the full round", []espn.Game{game(espn.GamePre, 4*time.Minute)}, now, 4 * time.Minute},
		{"next tip-off after the full round", []espn.Game{game(espn.GamePre, 2*time.Hour)}, now, fullEvery},
		{"pre game past its start counts as on", []espn.Game{game(espn.GamePre, -time.Minute)}, now, liveEvery},
		{"every game final", []espn.Game{game(espn.GameFinal, -3*time.Hour)}, now, fullEvery},
		{"full round overdue", []espn.Game{game(espn.GameLive, -time.Hour)}, now.Add(-20 * time.Minute), 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := wait(now, tt.games, tt.lastFull); got != tt.want {
				t.Errorf("wait = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestScopeIsFullOnceFullEveryHasPassed(t *testing.T) {
	if got := scopeAt(evening, time.Time{}); got != scopeFull {
		t.Error("first round is not full")
	}
	if got := scopeAt(evening, evening.Add(-fullEvery+time.Second)); got != scopeLive {
		t.Error("round just before fullEvery is not live")
	}
	if got := scopeAt(evening, evening.Add(-fullEvery)); got != scopeFull {
		t.Error("round at fullEvery is not full")
	}
}

// loadedModel has finished its startup round with My Matchup at 101.
func loadedModel(t *testing.T) model {
	t.Helper()
	m, _ := newTestModel().Update(tickMsg{})
	for _, msg := range []tea.Msg{
		fetched[espn.League]{val: testSnapshot().League, at: time.Now()},
		fetched[[]espn.Game]{val: []espn.Game{{Start: time.Now().Add(-time.Hour), State: espn.GameLive}}, at: time.Now()},
		fetched[[]espn.Matchup]{val: []espn.Matchup{{Home: side(myTeam, 101)}}, at: time.Now()},
		fetched[[]espn.TeamRoster]{at: time.Now()},
		fetched[[]espn.PoolPlayer]{at: time.Now()},
		fetched[espn.ProSchedule]{at: time.Now()},
	} {
		m, _ = m.Update(msg)
	}
	if got := m.(model).pending; got != 0 {
		t.Fatalf("pending = %d after the startup round, want 0", got)
	}
	return m.(model)
}

func TestLiveRoundRefetchesScoresWithoutLoadingOrStatus(t *testing.T) {
	m := loadedModel(t)
	full := m.lastFull
	next, cmd := m.Update(tickMsg{m.tick})
	if cmd == nil {
		t.Fatal("the tick started no round")
	}
	live := next.(model)
	if live.pending != 3 {
		t.Errorf("pending = %d in a live round, want 3 (scoreboard, box scores, rosters)", live.pending)
	}
	if !live.lastFull.Equal(full) {
		t.Error("a live round moved lastFull")
	}
	got := view(live)
	if strings.Contains(got, "Loading") || strings.Contains(got, "Saved") || strings.Contains(got, "refreshing") {
		t.Errorf("mid-round view shows loading or status:\n%s", got)
	}
	if !strings.Contains(got, "101.0") {
		t.Errorf("mid-round view lost the score:\n%s", got)
	}

	next, _ = next.Update(fetched[[]espn.Matchup]{val: []espn.Matchup{{Home: side(myTeam, 117)}}, at: time.Now()})
	if got := view(next); !strings.Contains(got, "117.0") {
		t.Errorf("live round's box score did not replace the old one:\n%s", got)
	}
}

func TestFailedLiveRoundKeepsScoresAndClearsOnTheNext(t *testing.T) {
	m := loadedModel(t)
	next, _ := m.Update(tickMsg{m.tick})
	next, _ = next.Update(fetched[[]espn.Matchup]{err: espn.ErrUnauthorized, at: time.Now()})
	got := view(next)
	if !strings.Contains(got, "101.0") || !strings.Contains(got, "Refresh failed") {
		t.Errorf("failed box score should keep 101.0 and show the failure:\n%s", got)
	}
	next, _ = next.Update(fetched[[]espn.Game]{at: time.Now()})
	next, _ = next.Update(fetched[[]espn.TeamRoster]{at: time.Now()})
	m = next.(model)
	next, _ = m.Update(tickMsg{m.tick})
	next, _ = next.Update(fetched[[]espn.Matchup]{val: []espn.Matchup{{Home: side(myTeam, 117)}}, at: time.Now()})
	if got := view(next); strings.Contains(got, "Refresh failed") || !strings.Contains(got, "117.0") {
		t.Errorf("next good round should clear the failure and show 117.0:\n%s", got)
	}
}

func TestOnlyTheLatestTickStartsARound(t *testing.T) {
	m := loadedModel(t)
	if next, cmd := m.Update(tickMsg{m.tick - 1}); cmd != nil || next.(model).pending != 0 {
		t.Error("a replaced tick started a round")
	}
	mid, _ := m.Update(tickMsg{m.tick})
	if next, cmd := mid.Update(tickMsg{m.tick}); cmd != nil || next.(model).pending != 3 {
		t.Error("a tick during a round started another")
	}
}

func TestRefreshKeyStartsAFullRoundWhenIdle(t *testing.T) {
	m := loadedModel(t)
	m.lastFull = time.Now().Add(-manualGap)
	next := press(m, tea.KeyPressMsg{Code: 'r', Text: "r"}).(model)
	if next.pending != 2 {
		t.Errorf("pending = %d after r, want 2 (scoreboard, league; the player list loads once)", next.pending)
	}
	if !next.lastFull.After(m.lastFull) {
		t.Error("r did not start a full round")
	}
	if again := press(next, tea.KeyPressMsg{Code: 'r', Text: "r"}).(model); again.pending != 2 {
		t.Errorf("pending = %d after r during a round, want it left at 2", again.pending)
	}
}

func TestRefreshKeyWaitsOutTheGapAfterAFullRound(t *testing.T) {
	m := loadedModel(t)
	m.lastFull = time.Now().Add(-4 * time.Second)
	next := press(m, tea.KeyPressMsg{Code: 'r', Text: "r"})
	if n := next.(model); n.pending != 0 || !n.lastFull.Equal(m.lastFull) {
		t.Errorf("r 4s after a full round started a round (pending = %d)", n.pending)
	}
	if got := statusRow(next); !strings.Contains(got, "Refresh started 4s ago · r again in 11s") {
		t.Errorf("status row = %q, want the cooldown note", got)
	}
	if got := statusRow(press(next, tea.KeyPressMsg{Code: 'x', Text: "x"})); strings.Contains(got, "r again") {
		t.Errorf("status row = %q after another key, want the note gone", got)
	}
}

func TestWaitNoteEndsWithTheGap(t *testing.T) {
	m := loadedModel(t)
	m.lastFull = time.Now().Add(-4 * time.Second)
	next := press(m, tea.KeyPressMsg{Code: 'r', Text: "r"}).(model)
	next.lastFull = time.Now().Add(-manualGap)
	after, cmd := next.Update(waitMsg{next.waitN})
	if cmd != nil {
		t.Error("the countdown kept ticking after the gap ended")
	}
	if got := statusRow(after); strings.Contains(got, "r again") {
		t.Errorf("status row = %q once the gap ended, want the note gone", got)
	}
}

func TestRefreshErrorOutranksTheWaitNote(t *testing.T) {
	m := loadedModel(t)
	m.lastFull = time.Now().Add(-4 * time.Second)
	m.matchups.err = espn.ErrUnauthorized
	if got := statusRow(press(m, tea.KeyPressMsg{Code: 'r', Text: "r"})); !strings.HasPrefix(got, "Refresh failed") {
		t.Errorf("status row = %q, want the refresh error", got)
	}
}

func TestEndOfRoundReplacesTheScheduledTick(t *testing.T) {
	m := loadedModel(t)
	m.lastFull = time.Now().Add(-manualGap)
	before := m.tick
	next := press(m, tea.KeyPressMsg{Code: 'r', Text: "r"})
	next, _ = next.Update(fetched[[]espn.Game]{at: time.Now()})
	next, cmd := next.Update(fetched[espn.League]{err: espn.ErrUnauthorized, at: time.Now()})
	if cmd == nil || next.(model).tick != before+1 {
		t.Errorf("round ended with tick %d (was %d), want a new tick scheduled", next.(model).tick, before)
	}
}

func statusRow(m tea.Model) string { return strings.Split(view(m), "\n")[statusRowIndex] }

func footerRow(m tea.Model) string { _, footer := headerAndFooter(m); return footer }

func TestLiveIndicatorDribblesAtTheRightOfTheFooterWhileAGameIsOn(t *testing.T) {
	m := loadedModel(t)
	got := footerRow(m)
	if !strings.HasSuffix(got, "LIVE · updated 0s ago") || ansi.StringWidth(got) != appWidth {
		t.Errorf("footer = %q, want the indicator flush right at %d cells", got, appWidth)
	}
	if strings.Contains(statusRow(m), "LIVE") {
		t.Errorf("line 2 = %q, want the indicator only in the footer", statusRow(m))
	}
	if !m.animating {
		t.Error("frames are not running with a game on")
	}
	next, cmd := m.Update(frameMsg{})
	if cmd == nil || footerRow(next) == got {
		t.Errorf("a frame did not move the ball: %q", footerRow(next))
	}
	mid, _ := m.Update(tickMsg{m.tick})
	if got := footerRow(mid); !strings.HasSuffix(got, "LIVE · updating…") {
		t.Errorf("footer mid-round = %q, want updating", got)
	}
}

func TestLiveIndicatorStopsWhenNoGameIsOn(t *testing.T) {
	m := loadedModel(t)
	m.games.val = []espn.Game{{Start: time.Now().Add(-3 * time.Hour), State: espn.GameFinal}}
	if got := footerRow(m); strings.Contains(got, "LIVE") {
		t.Errorf("footer = %q with every game final, want no indicator", got)
	}
	next, cmd := m.Update(frameMsg{})
	if cmd != nil || next.(model).animating {
		t.Error("frames kept running with no game on")
	}
}

func TestAFailureAndTheLiveIndicatorShowTogether(t *testing.T) {
	m := loadedModel(t)
	m.freeAgents.err = errors.New(strings.Repeat("very long failure ", 10))
	if got := statusRow(m); !strings.HasPrefix(got, "Refresh failed: very long") || ansi.StringWidth(got) > appWidth {
		t.Errorf("line 2 = %q, want the failure cut to %d cells", got, appWidth)
	}
	if got := footerRow(m); !strings.HasSuffix(got, "LIVE · updated 0s ago") {
		t.Errorf("footer = %q, want the indicator kept", got)
	}
}

func TestDribbleFramesAreOneCell(t *testing.T) {
	for _, f := range dribble {
		if w := ansi.StringWidth(f); w != 1 {
			t.Errorf("frame %q is %d cells, want 1", f, w)
		}
	}
}

// onPro is a roster entry for a player on an NBA team.
func onPro(slot, playerID, proTeam int) espn.RosterEntry {
	e := espn.RosterEntry{PlayerID: playerID, LineupSlotID: slot}
	e.PlayerPoolEntry.Player = espn.Player{ID: playerID, FullName: fmt.Sprint("Player ", playerID), ProTeamID: proTeam}
	return e
}

// runAll runs cmd and every command a batch holds, returning their messages.
func runAll(cmd tea.Cmd) []tea.Msg {
	if cmd == nil {
		return nil
	}
	msg := cmd()
	batch, ok := msg.(tea.BatchMsg)
	if !ok {
		return []tea.Msg{msg}
	}
	var msgs []tea.Msg
	for _, c := range batch {
		msgs = append(msgs, runAll(c)...)
	}
	return msgs
}

func TestOnCourtFetchStartsOnlyForLiveGamesInMyMatchup(t *testing.T) {
	var mu sync.Mutex
	var asked []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		event := r.URL.Query().Get("event")
		mu.Lock()
		asked = append(asked, event)
		mu.Unlock()
		fmt.Fprintf(w, `{"boxscore": {"players": [{"statistics": [{"athletes": [
			{"active": true, "athlete": {"id": "%s1"}}, {"active": false, "athlete": {"id": "%s2"}}]}]}]}}`, event, event)
	}))
	t.Cleanup(srv.Close)

	mine := side(myTeam, 101)
	mine.RosterForCurrentScoringPeriod.Entries = []espn.RosterEntry{onPro(0, 1, 17)}
	theirs := side(1, 90)
	theirs.RosterForCurrentScoringPeriod.Entries = []espn.RosterEntry{onPro(0, 2, 5)}
	live := func(id string, teams ...int) espn.Game {
		return espn.Game{ID: id, Start: time.Now().Add(-time.Hour), State: espn.GameLive, Teams: teams}
	}
	tests := []struct {
		name  string
		games []espn.Game
		want  []string
	}{
		{"my player's game and theirs are live", []espn.Game{live("8", 17, 27), live("9", 26, 5)}, []string{"8", "9"}},
		{"only a game of neither team is live", []espn.Game{live("7", 1, 2)}, nil},
		{"my player's game has not started", []espn.Game{{ID: "8", Start: time.Now().Add(time.Hour), State: espn.GamePre, Teams: []int{17, 27}}}, nil},
		{"my player's game is over", []espn.Game{{ID: "8", Start: time.Now().Add(-3 * time.Hour), State: espn.GameFinal, Teams: []int{17, 27}}}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			asked = nil
			m := loadedModel(t)
			m.client.SummaryURL = srv.URL
			m.matchups.val = []espn.Matchup{{Home: theirs, Away: &mine}}
			next, _ := m.Update(tickMsg{m.tick})
			before := next.(model).tick
			next, cmd := next.Update(fetched[[]espn.Game]{val: tt.games, at: time.Now()})
			var onCourt []fetched[map[int]bool]
			for _, msg := range runAll(cmd) {
				if f, ok := msg.(fetched[map[int]bool]); ok {
					onCourt = append(onCourt, f)
				}
			}
			slices.Sort(asked)
			if !slices.Equal(asked, tt.want) {
				t.Errorf("asked for games %v, want %v", asked, tt.want)
			}
			if len(tt.want) == 0 {
				if len(onCourt) != 0 {
					t.Errorf("started %d on-court fetches, want none", len(onCourt))
				}
				return
			}
			if len(onCourt) != 1 {
				t.Fatalf("started %d on-court fetches, want one for every game", len(onCourt))
			}
			if want := map[int]bool{81: true, 82: false, 91: true, 92: false}; !maps.Equal(onCourt[0].val, want) {
				t.Errorf("on court = %v, want %v", onCourt[0].val, want)
			}

			// The round settles once, when its last fetch lands.
			for _, msg := range []tea.Msg{
				fetched[[]espn.Matchup]{val: m.matchups.val, at: time.Now()},
				fetched[[]espn.TeamRoster]{at: time.Now()},
			} {
				next, _ = next.Update(msg)
				if got := next.(model).tick; got != before {
					t.Fatalf("round settled with the on-court fetch still running")
				}
			}
			next, _ = next.Update(onCourt[0])
			if got := next.(model); got.tick != before+1 || got.pending != 0 {
				t.Errorf("after the on-court fetch, tick = %d and pending = %d, want %d and 0", got.tick, got.pending, before+1)
			}
		})
	}
}

// With no snapshot, the scoreboard can land before the matchup that says
// which of its games to look up.
func TestOnCourtFetchWaitsForTheFirstMatchup(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"boxscore": {"players": [{"statistics": [{"athletes": [{"active": false, "athlete": {"id": "1"}}]}]}]}}`)
	}))
	t.Cleanup(srv.Close)

	mine := side(myTeam, 101)
	mine.RosterForCurrentScoringPeriod.Entries = []espn.RosterEntry{onPro(0, 1, 17)}
	games := fetched[[]espn.Game]{val: []espn.Game{{ID: "8", Start: time.Now().Add(-time.Hour), State: espn.GameLive, Teams: []int{17, 27}}}, at: time.Now()}
	matchups := fetched[[]espn.Matchup]{val: []espn.Matchup{{Home: mine}}, at: time.Now()}

	for name, order := range map[string][]tea.Msg{
		"scoreboard first": {games, matchups},
		"matchup first":    {matchups, games},
	} {
		t.Run(name, func(t *testing.T) {
			start := newTestModel()
			start.client.SummaryURL = srv.URL
			m, _ := start.Update(tickMsg{})
			m, _ = m.Update(fetched[espn.League]{val: testSnapshot().League, at: time.Now()})
			m, _ = m.Update(order[0])
			m, cmd := m.Update(order[1])
			var onCourt []fetched[map[int]bool]
			for _, msg := range runAll(cmd) {
				if f, ok := msg.(fetched[map[int]bool]); ok {
					onCourt = append(onCourt, f)
				}
			}
			if len(onCourt) != 1 {
				t.Fatalf("started %d on-court fetches, want 1", len(onCourt))
			}
			m, _ = m.Update(onCourt[0])
			if on, ok := m.(model).onCourt.val[1]; !ok || on {
				t.Errorf("player 1 on court = %v, known = %v, want known and off the floor", on, ok)
			}
		})
	}
}
