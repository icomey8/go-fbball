package main

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"time"
	_ "time/tzdata"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"fbball_tui/espn"
)

// snapshotVersion changes whenever a snapshot field changes, so a file
// written by an older build loads as no snapshot.
const snapshotVersion = 2

// snapshot is every startup dataset from the last run that loaded all of them.
type snapshot struct {
	Version    int
	SavedAt    time.Time
	League     espn.League
	Matchups   []espn.Matchup
	Rosters    []espn.TeamRoster
	FreeAgents []espn.PoolPlayer
	Activity   []espn.Activity
	Players    map[int]string
}

// espnDayRollover is how long after midnight Eastern ESPN starts the next
// scoring period. Unmeasured; 0 errs toward dropping a snapshot near midnight.
const espnDayRollover = 0 * time.Hour

var eastern = mustLoadLocation("America/New_York")

func mustLoadLocation(name string) *time.Location {
	loc, err := time.LoadLocation(name)
	if err != nil {
		panic(err)
	}
	return loc
}

// espnDay is the ESPN game day t falls on, as a date.
func espnDay(t time.Time) string {
	return t.In(eastern).Add(-espnDayRollover).Format(time.DateOnly)
}

// snapshotPath is one file per league and season, so another season's
// data never shows. It is "" when the system has no cache directory.
func snapshotPath(leagueID, season int) string {
	dir, err := os.UserCacheDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "fbball_tui", fmt.Sprintf("%d-%d.json", leagueID, season))
}

// loadSnapshot returns false for a missing, unreadable, or wrong-version
// file, and for one saved on a different ESPN day than now.
func loadSnapshot(path string, now time.Time) (snapshot, bool) {
	data, err := os.ReadFile(path)
	if err != nil {
		return snapshot{}, false
	}
	var s snapshot
	if json.Unmarshal(data, &s) != nil || s.Version != snapshotVersion || espnDay(s.SavedAt) != espnDay(now) {
		return snapshot{}, false
	}
	return s, true
}

// saveSnapshot writes to a temporary file and renames it over the old one,
// so a crash mid-write never leaves a half-written snapshot.
func saveSnapshot(path string, s snapshot) error {
	data, err := json.Marshal(s)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

// seed shows the snapshot's datasets until live ones replace them.
func (m model) seed(s snapshot) model {
	m.league = result[espn.League]{val: s.League, asOf: s.SavedAt}
	m.matchups = result[[]espn.Matchup]{val: s.Matchups, asOf: s.SavedAt}
	m.rosters = result[[]espn.TeamRoster]{val: s.Rosters, asOf: s.SavedAt}
	m.freeAgents = result[[]espn.PoolPlayer]{val: s.FreeAgents, asOf: s.SavedAt}
	m.activity = result[[]espn.Activity]{val: s.Activity, asOf: s.SavedAt}
	m.players = result[map[int]string]{val: s.Players, asOf: s.SavedAt}
	m.savedAt = s.SavedAt
	return m
}

type stamp struct {
	asOf time.Time
	err  error
}

func (m model) stamps() []stamp {
	return []stamp{
		{m.league.asOf, m.league.err},
		{m.matchups.asOf, m.matchups.err},
		{m.rosters.asOf, m.rosters.err},
		{m.freeAgents.asOf, m.freeAgents.err},
		{m.activity.asOf, m.activity.err},
		{m.players.asOf, m.players.err},
	}
}

// save writes every dataset if none failed. settle calls it once a
// round has no fetches left. A failed write is dropped: the snapshot only
// speeds up the next start.
func (m model) save() tea.Cmd {
	if m.snapshotPath == "" {
		return nil
	}
	for _, s := range m.stamps() {
		if s.err != nil {
			return nil
		}
	}
	s := snapshot{
		Version:    snapshotVersion,
		SavedAt:    time.Now(),
		League:     m.league.val,
		Matchups:   m.matchups.val,
		Rosters:    m.rosters.val,
		FreeAgents: m.freeAgents.val,
		Activity:   m.activity.val,
		Players:    m.players.val,
	}
	path := m.snapshotPath
	return func() tea.Msg {
		_ = saveSnapshot(path, s)
		return nil
	}
}

var refreshLineStyle = lipgloss.NewStyle().Foreground(dim)

// status is the line under the tab bar: a lineup move's status, the error
// while a fetch has failed, the wait before r refreshes again, the
// snapshot's age while live data is on its way to replace it, and otherwise
// empty. Later rounds replace live data, so they show nothing.
func (m model) status(now time.Time) string {
	if s := m.edit.status(); s != "" {
		return s
	}
	fromSnapshot := false
	for _, s := range m.stamps() {
		if s.err != nil {
			return refreshLineStyle.Render(ansi.Truncate("Refresh failed: "+s.err.Error(), appWidth, "…"))
		}
		fromSnapshot = fromSnapshot || (!m.savedAt.IsZero() && s.asOf.Equal(m.savedAt))
	}
	if since := now.Sub(m.lastFull); m.waitNote && since < manualGap {
		return refreshLineStyle.Render(fmt.Sprintf("Refresh started %ds ago · r again in %ds", int(since.Seconds()), int(math.Ceil((manualGap - since).Seconds()))))
	}
	if !fromSnapshot || m.pending == 0 {
		return ""
	}
	return refreshLineStyle.Render(fmt.Sprintf("Saved %s · refreshing…", ago(now.Sub(m.savedAt))))
}

func ago(d time.Duration) string {
	switch {
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		return fmt.Sprintf("%dm ago", int(d.Minutes()))
	}
	return fmt.Sprintf("%dh ago", int(d.Hours()))
}
