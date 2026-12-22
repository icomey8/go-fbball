package espn

import (
	"context"
	"fmt"
	"maps"
	"net/url"
	"slices"
	"strconv"
	"time"
)

// League returns settings, teams with records and seeds, members, and season status.
func (c *Client) League(ctx context.Context) (League, error) {
	var out League
	err := c.get(ctx, c.leaguePath(""), []string{"mSettings", "mTeam", "mStatus"}, nil, nil, &out)
	return out, err
}

// Rosters returns every team's roster on scoringPeriodID (one day).
func (c *Client) Rosters(ctx context.Context, scoringPeriodID int) ([]TeamRoster, error) {
	q := url.Values{"scoringPeriodId": {strconv.Itoa(scoringPeriodID)}}
	var out struct {
		Teams []TeamRoster `json:"teams"`
	}
	err := c.get(ctx, c.leaguePath(""), []string{"mRoster"}, q, nil, &out)
	return out.Teams, err
}

// Scoreboard returns the matchups (both scores, per-day points) of one matchup period.
func (c *Client) Scoreboard(ctx context.Context, matchupPeriodID int) ([]Matchup, error) {
	var out struct {
		Schedule []Matchup `json:"schedule"`
	}
	err := c.get(ctx, c.leaguePath(""), []string{"mMatchup", "mMatchupScore"}, nil, matchupPeriodFilter(matchupPeriodID), &out)
	return out.Schedule, err
}

// BoxScores returns the matchups of one matchup period with each side's
// lineup and per-player points for scoringPeriodID (one day).
func (c *Client) BoxScores(ctx context.Context, matchupPeriodID, scoringPeriodID int) ([]Matchup, error) {
	q := url.Values{"scoringPeriodId": {strconv.Itoa(scoringPeriodID)}}
	var out struct {
		Schedule []Matchup `json:"schedule"`
	}
	err := c.get(ctx, c.leaguePath(""), []string{"mMatchupScore", "mScoreboard"}, q, matchupPeriodFilter(matchupPeriodID), &out)
	return out.Schedule, err
}

func matchupPeriodFilter(matchupPeriodID int) map[string]any {
	return map[string]any{
		"schedule": map[string]any{
			"filterMatchupPeriodIds": map[string]any{"value": []int{matchupPeriodID}},
		},
	}
}

// FreeAgents returns up to limit free agents and waiver players, most
// rostered first, with stats as of scoringPeriodID.
func (c *Client) FreeAgents(ctx context.Context, scoringPeriodID, limit int) ([]PoolPlayer, error) {
	q := url.Values{"scoringPeriodId": {strconv.Itoa(scoringPeriodID)}}
	filter := map[string]any{
		"players": map[string]any{
			"filterStatus":   map[string]any{"value": []string{"FREEAGENT", "WAIVERS"}},
			"filterSlotIds":  map[string]any{"value": []int{}},
			"limit":          limit,
			"sortPercOwned":  map[string]any{"sortPriority": 1, "sortAsc": false},
			"sortDraftRanks": map[string]any{"sortPriority": 100, "sortAsc": true, "value": "STANDARD"},
		},
	}
	var out struct {
		Players []PoolPlayer `json:"players"`
	}
	err := c.get(ctx, c.leaguePath(""), []string{"kona_player_info"}, q, filter, &out)
	return out.Players, err
}

// Players returns the full name of every active NBA player this season,
// keyed by player id. The list is not limited to the league.
func (c *Client) Players(ctx context.Context) (map[int]string, error) {
	q := url.Values{"scoringPeriodId": {"0"}}
	filter := map[string]any{"filterActive": map[string]any{"value": true}}
	var out []struct {
		ID       int    `json:"id"`
		FullName string `json:"fullName"`
	}
	if err := c.get(ctx, "/players", []string{"players_wl"}, q, filter, &out); err != nil {
		return nil, err
	}
	names := make(map[int]string, len(out))
	for _, p := range out {
		names[p.ID] = p.FullName
	}
	return names, nil
}

// PlayerInfo returns the player cards for the given player ids: season
// totals, season projections, and one stat split per game for the player's
// last recentGames games. recentGames must be at least 1.
func (c *Client) PlayerInfo(ctx context.Context, playerIDs []int, recentGames int) ([]PoolPlayer, error) {
	if recentGames < 1 {
		return nil, fmt.Errorf("espn: PlayerInfo: recentGames is %d, must be at least 1", recentGames)
	}
	filter := map[string]any{
		"players": map[string]any{
			"filterIds": map[string]any{"value": playerIDs},
			"filterStatsForTopScoringPeriodIds": map[string]any{
				"value":           recentGames,
				"additionalValue": []string{SplitID(SplitSeasonTotal, c.Season), SplitID(SplitSeasonProjection, c.Season)},
			},
		},
	}
	var out struct {
		Players []PoolPlayer `json:"players"`
	}
	err := c.get(ctx, c.leaguePath(""), []string{"kona_playercard"}, nil, filter, &out)
	return out.Players, err
}

// RecentActivity returns the latest adds, drops, and trades, newest first.
func (c *Client) RecentActivity(ctx context.Context, size int) ([]Activity, error) {
	filter := map[string]any{
		"topics": map[string]any{
			"filterType":                  map[string]any{"value": []string{"ACTIVITY_TRANSACTIONS"}},
			"limit":                       size,
			"limitPerMessageSet":          map[string]any{"value": 25},
			"offset":                      0,
			"sortMessageDate":             map[string]any{"sortPriority": 1, "sortAsc": false},
			"sortFor":                     map[string]any{"sortPriority": 2, "sortAsc": false},
			"filterIncludeMessageTypeIds": map[string]any{"value": slices.Sorted(maps.Keys(ActivityTypes))},
		},
	}
	var out struct {
		Topics []Activity `json:"topics"`
	}
	err := c.get(ctx, c.leaguePath("/communication/"), []string{"kona_league_communication"}, nil, filter, &out)
	return out.Topics, err
}

// ProSchedule returns the NBA season's schedule in scoring periods (days).
func (c *Client) ProSchedule(ctx context.Context) (ProSchedule, error) {
	var out struct {
		Settings struct {
			ProTeams []struct {
				ID                      int `json:"id"`
				ProGamesByScoringPeriod map[int][]struct {
					Date int64 `json:"date"` // tip-off, Unix milliseconds
				} `json:"proGamesByScoringPeriod"`
			} `json:"proTeams"`
		} `json:"settings"`
	}
	if err := c.get(ctx, "", []string{"proTeamSchedules_wl"}, nil, nil, &out); err != nil {
		return ProSchedule{}, err
	}
	s := ProSchedule{Days: make(map[int][]int, len(out.Settings.ProTeams))}
	for _, t := range out.Settings.ProTeams {
		if len(t.ProGamesByScoringPeriod) == 0 {
			continue // team 0, ESPN's stand-in for free agents
		}
		s.Days[t.ID] = slices.Sorted(maps.Keys(t.ProGamesByScoringPeriod))
		for day, games := range t.ProGamesByScoringPeriod {
			if len(games) > 0 && s.Day1.IsZero() {
				tip := time.UnixMilli(games[0].Date).In(Eastern)
				s.Day1 = time.Date(tip.Year(), tip.Month(), tip.Day()-(day-1), 0, 0, 0, 0, Eastern)
			}
		}
	}
	if s.Day1.IsZero() {
		return ProSchedule{}, fmt.Errorf("espn: pro schedule has no games")
	}
	return s, nil
}
