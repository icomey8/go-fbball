package main

import (
	"encoding/json"
	"errors"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"fbball_tui/espn"
)

// evening is 8pm Eastern, well clear of the day boundary.
var evening = time.Date(2026, 12, 19, 20, 0, 0, 0, eastern)

func testSnapshot() snapshot {
	return snapshot{
		Version:  snapshotVersion,
		SavedAt:  evening.Add(-3 * time.Hour).UTC(),
		League:   espn.League{SeasonID: 2027, Teams: []espn.Team{team(myTeam, 1, "My Team", "{ME}")}},
		Matchups: []espn.Matchup{{Home: side(myTeam, 101)}},
		FreeAgents: []espn.PoolPlayer{freeAgent("Pickup Option", 1, 13, 50,
			espn.StatSplit{ID: "002027", Stats: espn.StatLine{35: math.Inf(1)}})},
		Players: map[int]string{1: "Some Player"},
	}
}

func TestSnapshotRoundTripsEveryField(t *testing.T) {
	path := filepath.Join(t.TempDir(), "s.json")
	want := testSnapshot()
	if err := saveSnapshot(path, want); err != nil {
		t.Fatal(err)
	}
	got, ok := loadSnapshot(path, evening)
	if !ok {
		t.Fatal("saved snapshot did not load")
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("loaded\n%+v\nwant\n%+v", got, want)
	}
}

// TestSnapshotRoundTripsFixtures saves real ESPN responses, so a field the
// JSON tags cannot carry back shows up here.
func TestSnapshotRoundTripsFixtures(t *testing.T) {
	var want snapshot
	var box struct{ Schedule []espn.Matchup }
	var rosters struct{ Teams []espn.TeamRoster }
	var agents struct{ Players []espn.PoolPlayer }
	var activity struct{ Topics []espn.Activity }
	for name, out := range map[string]any{
		"league": &want.League, "box_scores": &box, "rosters": &rosters,
		"free_agents": &agents, "recent_activity": &activity,
	} {
		data, err := os.ReadFile(filepath.Join("testdata", "fixtures", name+".json"))
		if errors.Is(err, fs.ErrNotExist) {
			t.Skipf("no %s fixture: run `go run ./cmd/fetchfixtures` first", name)
		}
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(data, out); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
	want.Version, want.SavedAt = snapshotVersion, evening.UTC()
	want.Matchups, want.Rosters, want.FreeAgents, want.Activity = box.Schedule, rosters.Teams, agents.Players, activity.Topics

	path := filepath.Join(t.TempDir(), "s.json")
	if err := saveSnapshot(path, want); err != nil {
		t.Fatal(err)
	}
	got, ok := loadSnapshot(path, evening)
	if !ok {
		t.Fatal("saved snapshot did not load")
	}
	if !reflect.DeepEqual(got, want) {
		t.Error("fixtures changed on the way through the snapshot file")
	}
}

func TestSnapshotThatShouldNotShowLoadsAsNone(t *testing.T) {
	write := func(t *testing.T, data string) string {
		path := filepath.Join(t.TempDir(), "s.json")
		if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
		return path
	}
	save := func(t *testing.T, s snapshot) string {
		path := filepath.Join(t.TempDir(), "s.json")
		if err := saveSnapshot(path, s); err != nil {
			t.Fatal(err)
		}
		return path
	}
	oldVersion := testSnapshot()
	oldVersion.Version = snapshotVersion - 1
	yesterday := testSnapshot()
	yesterday.SavedAt = time.Date(2026, 12, 18, 23, 59, 0, 0, eastern)

	tests := []struct {
		name string
		path func(t *testing.T) string
	}{
		{"missing", func(t *testing.T) string { return filepath.Join(t.TempDir(), "none.json") }},
		{"corrupt", func(t *testing.T) string { return write(t, `{"Version": 1, "SavedAt": `) }},
		{"wrong version", func(t *testing.T) string { return save(t, oldVersion) }},
		{"previous ESPN day", func(t *testing.T) string { return save(t, yesterday) }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, ok := loadSnapshot(tt.path(t), evening); ok {
				t.Error("loaded, want no snapshot")
			}
		})
	}
}

func TestApplyKeepsValueOnErrorAndReplacesOnSuccess(t *testing.T) {
	old := result[int]{val: 1, asOf: evening}
	failed := apply(old, fetched[int]{err: espn.ErrUnauthorized, at: evening.Add(time.Minute)})
	if failed.val != 1 || !failed.asOf.Equal(evening) || failed.err == nil {
		t.Errorf("after a failed fetch got %+v, want val 1 from %v with the error", failed, evening)
	}
	later := evening.Add(2 * time.Minute)
	ok := apply(failed, fetched[int]{val: 2, at: later})
	if ok.val != 2 || !ok.asOf.Equal(later) || ok.err != nil {
		t.Errorf("after a successful fetch got %+v, want val 2 from %v and no error", ok, later)
	}
}

// startedModel is a model seeded from a snapshot whose startup refresh has
// begun but no fetch has returned.
func startedModel(t *testing.T) tea.Model {
	t.Helper()
	saved := testSnapshot()
	saved.SavedAt = time.Now().Add(-3 * time.Hour)
	m := newTestModel().seed(saved)
	m.snapshotPath = filepath.Join(t.TempDir(), "s.json")
	next, cmd := m.Update(refreshMsg{})
	if cmd == nil {
		t.Fatal("refresh started no fetches")
	}
	return next
}

func TestSnapshotShowsMarkedUntilEveryDatasetIsLive(t *testing.T) {
	m := startedModel(t)
	got := view(m)
	if !strings.Contains(got, "Saved 3h ago · refreshing…") {
		t.Errorf("seeded view has no saved status line:\n%s", got)
	}
	if !strings.Contains(got, "101.0") {
		t.Errorf("seeded My Matchup does not show the saved score:\n%s", got)
	}

	league := testSnapshot().League
	m, _ = m.Update(fetched[espn.League]{val: league, at: time.Now()})
	m, _ = m.Update(fetched[[]espn.Matchup]{val: []espn.Matchup{{Home: side(myTeam, 117)}}, at: time.Now()})
	got = view(m)
	if !strings.Contains(got, "117.0") {
		t.Errorf("live box score did not replace the saved one:\n%s", got)
	}
	if !strings.Contains(got, "refreshing…") {
		t.Errorf("status line went away with four datasets still saved:\n%s", got)
	}

	m, _ = m.Update(fetched[[]espn.TeamRoster]{at: time.Now()})
	m, _ = m.Update(fetched[[]espn.PoolPlayer]{at: time.Now()})
	m, _ = m.Update(fetched[[]espn.Activity]{at: time.Now()})
	_, cmd := m.Update(fetched[map[int]string]{val: map[int]string{}, at: time.Now()})
	m, _ = m.Update(fetched[map[int]string]{val: map[int]string{}, at: time.Now()})
	if got := view(m); strings.Contains(got, "Saved") || strings.Contains(got, "Refresh failed") {
		t.Errorf("every dataset is live but the status line stayed:\n%s", got)
	}
	if cmd == nil {
		t.Error("the last fetch landed with no errors but nothing saved the snapshot")
	}
}

func TestLiveErrorOverSnapshotKeepsThePage(t *testing.T) {
	m, cmd := startedModel(t).Update(fetched[espn.League]{err: espn.ErrUnauthorized, at: time.Now()})
	got := view(m)
	if !strings.Contains(got, "Refresh failed: "+espn.ErrUnauthorized.Error()) {
		t.Errorf("no failure status line:\n%s", got)
	}
	if !strings.Contains(got, "101.0") {
		t.Errorf("saved My Matchup was replaced by the error:\n%s", got)
	}
	if cmd != nil {
		t.Error("failed league started more fetches or a save")
	}
}

func TestRefreshCountsEveryStartupFetch(t *testing.T) {
	m := startedModel(t).(model)
	if m.pending != 2 {
		t.Fatalf("pending = %d after refresh, want 2 (league, players)", m.pending)
	}
	next, _ := m.Update(fetched[espn.League]{at: time.Now()})
	if got := next.(model).pending; got != 5 {
		t.Errorf("pending = %d after league, want 5 (players and the four league fetches)", got)
	}
}
