package espn

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
)

// Each method below sends the same views and X-Fantasy-Filter that the
// espn-api Python library's basketball League sends for the same data.

// League returns settings, teams with records, members, and season status.
func (c *Client) League(ctx context.Context) (League, error) {
	var out League
	err := c.get(ctx, "", []string{"mSettings", "mTeam", "mStatus"}, nil, nil, &out)
	return out, err
}

// Standings returns every team's record and seed. Sort by Team.Rank.
func (c *Client) Standings(ctx context.Context) ([]Team, error) {
	var out struct {
		Teams []Team `json:"teams"`
	}
	err := c.get(ctx, "", []string{"mTeam", "mStandings"}, nil, nil, &out)
	return out.Teams, err
}

// Rosters returns every team's roster. scoringPeriodID picks the day;
// 0 means the current one.
func (c *Client) Rosters(ctx context.Context, scoringPeriodID int) ([]TeamRoster, error) {
	q := url.Values{}
	if scoringPeriodID > 0 {
		q.Set("scoringPeriodId", strconv.Itoa(scoringPeriodID))
	}
	var out struct {
		Teams []TeamRoster `json:"teams"`
	}
	err := c.get(ctx, "", []string{"mRoster"}, q, nil, &out)
	return out.Teams, err
}

// Scoreboard returns the matchups (both scores, per-day points) of one matchup period.
func (c *Client) Scoreboard(ctx context.Context, matchupPeriodID int) ([]Matchup, error) {
	var out struct {
		Schedule []Matchup `json:"schedule"`
	}
	err := c.get(ctx, "", []string{"mMatchup", "mMatchupScore"}, nil, matchupPeriodFilter(matchupPeriodID), &out)
	return out.Schedule, err
}

// BoxScores returns the matchups of one matchup period with each side's
// lineup and per-player points for scoringPeriodID (one day).
func (c *Client) BoxScores(ctx context.Context, matchupPeriodID, scoringPeriodID int) ([]Matchup, error) {
	q := url.Values{"scoringPeriodId": {strconv.Itoa(scoringPeriodID)}}
	var out struct {
		Schedule []Matchup `json:"schedule"`
	}
	err := c.get(ctx, "", []string{"mMatchupScore", "mScoreboard"}, q, matchupPeriodFilter(matchupPeriodID), &out)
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
	err := c.get(ctx, "", []string{"kona_player_info"}, q, filter, &out)
	return out.Players, err
}

// PlayerInfo returns the player cards for the given player ids: season
// totals, season projections, and one stat split per game for the player's
// last recentGames games.
func (c *Client) PlayerInfo(ctx context.Context, playerIDs []int, recentGames int) ([]PoolPlayer, error) {
	filter := map[string]any{
		"players": map[string]any{
			"filterIds": map[string]any{"value": playerIDs},
			"filterStatsForTopScoringPeriodIds": map[string]any{
				"value": recentGames,
				// Season totals ("00") and season projections ("10").
				"additionalValue": []string{fmt.Sprintf("00%d", c.Season), fmt.Sprintf("10%d", c.Season)},
			},
		},
	}
	var out struct {
		Players []PoolPlayer `json:"players"`
	}
	err := c.get(ctx, "", []string{"kona_playercard"}, nil, filter, &out)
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
			"filterIncludeMessageTypeIds": map[string]any{"value": activityMessageTypes},
		},
	}
	var out struct {
		Topics []Activity `json:"topics"`
	}
	err := c.get(ctx, "/communication/", []string{"kona_league_communication"}, nil, filter, &out)
	return out.Topics, err
}
