package main

import (
	"context"
	"fmt"
	"strings"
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
// starts the four fetches that need its ids, and the season's player list
// on the first round only. A live round reuses the league already held.
func (m model) refresh(s scope) (model, tea.Cmd) {
	if m.league.asOf.IsZero() {
		s = scopeFull
	}
	cmds := []tea.Cmd{fetch(m.client.NBAGames)}
	if s == scopeFull {
		if m.lastFull.IsZero() {
			cmds = append(cmds, fetch(m.client.Players))
		}
		m.lastFull = time.Now()
		cmds = append(cmds, fetch(m.client.League))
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

// liveIndicator is the right end of line 2 while a game is on: a dribbling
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

// statusLine is line 2: the status on the left and the live indicator
// flush right, with the status cut short to make room.
func (m model) statusLine(now time.Time) string {
	live := m.liveIndicator(now)
	room := appWidth - lipgloss.Width(live)
	if live != "" {
		room--
	}
	left := ansi.Truncate(m.status(now), room, "…")
	if live == "" {
		return left
	}
	return left + strings.Repeat(" ", appWidth-lipgloss.Width(left)-lipgloss.Width(live)) + live
}
