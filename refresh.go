package main

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"sync"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"fbball_tui/espn"
)

// scope is how much one refresh round fetches.
type scope int

const (
	// scopeLive refetches what changes during games: the NBA scoreboard,
	// the box scores, and the rosters, with the league's current ids.
	scopeLive scope = iota
	// scopeFull refetches the league and everything that hangs off it.
	scopeFull
)

const (
	// liveEvery is the wait between rounds while a game is on.
	liveEvery = 60 * time.Second
	// fullEvery is the longest wait between full rounds.
	fullEvery = 15 * time.Minute
	// manualGap is the shortest wait between a full round and a manual one.
	manualGap = 15 * time.Second
)

// tickMsg starts the next round if n is still the latest tick scheduled.
type tickMsg struct{ n int }

// on is whether g is being played. A game past its start time still
// marked pre counts, because the scoreboard it came from may be minutes old.
func on(now time.Time, g espn.Game) bool {
	return g.State == espn.GameLive || g.State == espn.GamePre && !g.Start.After(now)
}

func anyOn(now time.Time, games []espn.Game) bool {
	for _, g := range games {
		if on(now, g) {
			return true
		}
	}
	return false
}

// wait is how long after a round ends to start the next: until the next
// full round is due, or liveEvery while a game is on, or until the next
// tip-off.
func wait(now time.Time, games []espn.Game, lastFull time.Time) time.Duration {
	w := max(0, fullEvery-now.Sub(lastFull))
	for _, g := range games {
		switch {
		case on(now, g):
			w = min(w, liveEvery)
		case g.State == espn.GamePre:
			w = min(w, g.Start.Sub(now))
		}
	}
	return w
}

// scopeAt is full once fullEvery has passed since the last full round.
func scopeAt(now, lastFull time.Time) scope {
	if now.Sub(lastFull) >= fullEvery {
		return scopeFull
	}
	return scopeLive
}

// refresh starts a round. A full round fetches the league, whose arrival
// starts the three fetches that need its ids. A live round reuses the
// league already held.
func (m model) refresh(s scope) (model, tea.Cmd) {
	if m.league.asOf.IsZero() {
		s = scopeFull
	}
	cmds := []tea.Cmd{fetch(m.client.NBAGames)}
	if s == scopeFull {
		m.lastFull = time.Now()
		cmds = append(cmds, fetch(m.client.League))
		// The schedule hardly changes, so a round fetches it only until one holds.
		if m.schedule.asOf.IsZero() {
			cmds = append(cmds, fetch(m.client.ProSchedule))
		}
	} else {
		cmds = append(cmds, m.fetchToday(m.league.val)...)
	}
	m.pending += len(cmds)
	return m, tea.Batch(cmds...)
}

// fetchToday is the box scores and rosters for the league's current day.
func (m model) fetchToday(league espn.League) []tea.Cmd {
	return []tea.Cmd{
		fetch(func(ctx context.Context) ([]espn.Matchup, error) {
			return m.client.BoxScores(ctx, league.Status.CurrentMatchupPeriod, league.ScoringPeriodID)
		}),
		fetch(func(ctx context.Context) ([]espn.TeamRoster, error) {
			return m.client.Rosters(ctx, league.ScoringPeriodID)
		}),
	}
}

// fetchOnCourt starts one fetch of who is on the floor in the live games
// that a player in my matchup plays in, and counts it in the round. It
// starts nothing when no such game is live.
func (m *model) fetchOnCourt(games []espn.Game) tea.Cmd {
	teams := map[int]bool{}
	if mine, theirs, ok := myMatchup(m.matchups.val, myTeamID(m.league.val, m.client.Creds.SWID)); ok {
		for _, s := range []*espn.MatchupSide{&mine, theirs} {
			if s == nil {
				continue
			}
			for _, e := range s.RosterForCurrentScoringPeriod.Entries {
				teams[e.PlayerPoolEntry.Player.ProTeamID] = true
			}
		}
	}
	var ids []string
	for _, g := range games {
		if g.State == espn.GameLive && slices.ContainsFunc(g.Teams, func(t int) bool { return teams[t] }) {
			ids = append(ids, g.ID)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	m.pending++
	client := m.client
	return fetch(func(ctx context.Context) (map[int]bool, error) {
		found := make([]map[int]bool, len(ids))
		errs := make([]error, len(ids))
		var wg sync.WaitGroup
		for i, id := range ids {
			wg.Go(func() { found[i], errs[i] = client.OnCourt(ctx, id) })
		}
		wg.Wait()
		if err := errors.Join(errs...); err != nil {
			return nil, err
		}
		onCourt := map[int]bool{}
		for _, f := range found {
			maps.Copy(onCourt, f)
		}
		return onCourt, nil
	})
}

// settle runs when a fetch lands. Once the round has nothing in flight it
// saves the snapshot and schedules the next round, replacing any tick
// already scheduled so that only one chain of ticks is ever live.
func (m *model) settle() tea.Cmd {
	if m.pending > 0 {
		return nil
	}
	m.tick++
	n := m.tick
	return tea.Batch(m.save(), m.animate(), tea.Tick(wait(time.Now(), m.games.val, m.lastFull), func(time.Time) tea.Msg { return tickMsg{n} }))
}

// onTick starts the round a tick was for, unless a newer tick replaced it
// or a round is still running, whose end schedules the next tick.
func (m model) onTick(t tickMsg) (model, tea.Cmd) {
	if t.n != m.tick || m.pending > 0 {
		return m, nil
	}
	return m.refresh(scopeAt(time.Now(), m.lastFull))
}

// waitMsg redraws the wait note if n is still the latest tick scheduled.
type waitMsg struct{ n int }

// showWait puts the wait before r refreshes again on the status line.
func (m model) showWait() (model, tea.Cmd) {
	m.waitNote = true
	m.waitN++
	return m, m.nextWait()
}

// nextWait ticks when the countdown's whole seconds next change.
func (m model) nextWait() tea.Cmd {
	d := (manualGap - time.Since(m.lastFull)) % time.Second
	if d <= 0 {
		d += time.Second
	}
	n := m.waitN
	return tea.Tick(d, func(time.Time) tea.Msg { return waitMsg{n} })
}

// onWait redraws the countdown, and ends it once r would refresh.
func (m model) onWait(w waitMsg) (model, tea.Cmd) {
	if w.n != m.waitN || !m.waitNote {
		return m, nil
	}
	if time.Since(m.lastFull) >= manualGap {
		m.waitNote = false
		return m, nil
	}
	return m, m.nextWait()
}

// dribble is the live indicator's frames: a ball falling to the floor,
// flattening, and rising again.
var dribble = []string{"⠁", "⠂", "⠄", "⡀", "⣀", "⡀", "⠄", "⠂"}

// The ball dribbles faster while a round is fetching.
const (
	frameEvery         = 110 * time.Millisecond
	fetchingFrameEvery = 45 * time.Millisecond
)

// frameMsg advances the live indicator by one frame.
type frameMsg struct{}

// animate starts the indicator's frames if a game is on and they are not
// already running. Only one chain of frames ever runs, and it stops itself
// once no game is on, so an idle app does not redraw.
func (m *model) animate() tea.Cmd {
	if m.animating || !anyOn(time.Now(), m.games.val) {
		return nil
	}
	m.animating = true
	return m.nextFrame()
}

func (m model) nextFrame() tea.Cmd {
	d := frameEvery
	if m.pending > 0 {
		d = fetchingFrameEvery
	}
	return tea.Tick(d, func(time.Time) tea.Msg { return frameMsg{} })
}

func (m model) onFrame() (model, tea.Cmd) {
	if !anyOn(time.Now(), m.games.val) {
		m.animating = false
		return m, nil
	}
	m.frame++
	return m, m.nextFrame()
}

var liveStyle = lipgloss.NewStyle().Foreground(orange).Bold(true)

// liveIndicator is the right end of the footer while a game is on: a dribbling
// ball, LIVE, then whether a round is fetching or how long ago the scores
// last landed.
func (m model) liveIndicator(now time.Time) string {
	if !anyOn(now, m.games.val) {
		return ""
	}
	text := " · updating…"
	if m.pending == 0 {
		text = " · updated " + agoSeconds(now.Sub(m.matchups.asOf))
	}
	return liveStyle.Render(dribble[m.frame%len(dribble)]+" LIVE") + refreshLineStyle.Render(text)
}

func agoSeconds(d time.Duration) string {
	if d < time.Minute {
		return fmt.Sprintf("%ds ago", int(d.Seconds()))
	}
	return ago(d)
}

// statusLine is line 2: the status, cut short to the app's width.
func (m model) statusLine(now time.Time) string {
	return ansi.Truncate(m.status(now), appWidth, "…")
}
