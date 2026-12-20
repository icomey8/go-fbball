package espn

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

// DefaultScoreboardURL is ESPN's public NBA scoreboard. It needs no cookies
// and lists today's games with their state.
const DefaultScoreboardURL = "https://site.api.espn.com/apis/site/v2/sports/basketball/nba/scoreboard"

type GameState int

const (
	GamePre GameState = iota
	GameLive
	GameFinal
)

// Game is one NBA game on today's scoreboard.
type Game struct {
	Start time.Time
	State GameState
}

// gameStates maps the scoreboard's status.type.state. Any other state,
// such as a postponed game's, reads as final: nothing more will score.
var gameStates = map[string]GameState{"pre": GamePre, "in": GameLive, "post": GameFinal}

// NBAGames returns today's NBA games from the public scoreboard.
func (c *Client) NBAGames(ctx context.Context) ([]Game, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.ScoreboardURL, nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, fmt.Errorf("espn: GET scoreboard: %w", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("espn: reading scoreboard: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("espn: GET scoreboard: HTTP %d: %s", resp.StatusCode, snippet(body))
	}
	var out struct {
		Events []struct {
			Date   string `json:"date"`
			Status struct {
				Type struct {
					State string `json:"state"`
				} `json:"type"`
			} `json:"status"`
		} `json:"events"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return nil, fmt.Errorf("espn: decoding scoreboard: %w", err)
	}
	games := make([]Game, len(out.Events))
	for i, e := range out.Events {
		start, err := time.Parse("2006-01-02T15:04Z07:00", e.Date)
		if err != nil {
			return nil, fmt.Errorf("espn: scoreboard game start %q: %w", e.Date, err)
		}
		state, ok := gameStates[e.Status.Type.State]
		if !ok {
			state = GameFinal
		}
		games[i] = Game{Start: start, State: state}
	}
	return games, nil
}
