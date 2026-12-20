package main

import (
	"errors"
	"strings"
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
		fetched[map[int]string]{val: map[int]string{}, at: time.Now()},
		fetched[[]espn.Matchup]{val: []espn.Matchup{{Home: side(myTeam, 101)}}, at: time.Now()},
		fetched[[]espn.TeamRoster]{at: time.Now()},
		fetched[[]espn.PoolPlayer]{at: time.Now()},
		fetched[[]espn.Activity]{at: time.Now()},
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

func TestEndOfRoundReplacesTheScheduledTick(t *testing.T) {
	m := loadedModel(t)
	before := m.tick
	next := press(m, tea.KeyPressMsg{Code: 'r', Text: "r"})
	next, _ = next.Update(fetched[[]espn.Game]{at: time.Now()})
	next, cmd := next.Update(fetched[espn.League]{err: espn.ErrUnauthorized, at: time.Now()})
	if cmd == nil || next.(model).tick != before+1 {
		t.Errorf("round ended with tick %d (was %d), want a new tick scheduled", next.(model).tick, before)
	}
}

func statusRow(m tea.Model) string { return strings.Split(view(m), "\n")[statusRowIndex] }

func TestLiveIndicatorDribblesAtTheRightOfLine2WhileAGameIsOn(t *testing.T) {
	m := loadedModel(t)
	got := statusRow(m)
	if !strings.HasSuffix(got, "LIVE · updated 0s ago") || ansi.StringWidth(got) != appWidth {
		t.Errorf("line 2 = %q, want the indicator flush right at %d cells", got, appWidth)
	}
	if !m.animating {
		t.Error("frames are not running with a game on")
	}
	next, cmd := m.Update(frameMsg{})
	if cmd == nil || statusRow(next) == got {
		t.Errorf("a frame did not move the ball: %q", statusRow(next))
	}
	mid, _ := m.Update(tickMsg{m.tick})
	if got := statusRow(mid); !strings.HasSuffix(got, "LIVE · updating…") {
		t.Errorf("line 2 mid-round = %q, want updating", got)
	}
}

func TestLiveIndicatorStopsWhenNoGameIsOn(t *testing.T) {
	m := loadedModel(t)
	m.games.val = []espn.Game{{Start: time.Now().Add(-3 * time.Hour), State: espn.GameFinal}}
	if got := statusRow(m); strings.Contains(got, "LIVE") {
		t.Errorf("line 2 = %q with every game final, want no indicator", got)
	}
	next, cmd := m.Update(frameMsg{})
	if cmd != nil || next.(model).animating {
		t.Error("frames kept running with no game on")
	}
}

func TestLiveIndicatorSharesLine2WithAFailure(t *testing.T) {
	m := loadedModel(t)
	m.freeAgents.err = errors.New(strings.Repeat("very long failure ", 10))
	got := statusRow(m)
	if !strings.HasPrefix(got, "Refresh failed: very long") || !strings.HasSuffix(got, "LIVE · updated 0s ago") {
		t.Errorf("line 2 = %q, want the failure cut short and the indicator kept", got)
	}
	if w := ansi.StringWidth(got); w != appWidth {
		t.Errorf("line 2 is %d cells, want %d", w, appWidth)
	}
}

func TestDribbleFramesAreOneCell(t *testing.T) {
	for _, f := range dribble {
		if w := ansi.StringWidth(f); w != 1 {
			t.Errorf("frame %q is %d cells, want 1", f, w)
		}
	}
}
