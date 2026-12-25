package espn

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

// DefaultScoreboardURL is ESPN's public NBA scoreboard. It needs no cookies
// and lists today's games with their state.
const DefaultScoreboardURL = "https://site.api.espn.com/apis/site/v2/sports/basketball/nba/scoreboard"

// DefaultSummaryURL is ESPN's public NBA game summary. It needs no cookies
// and holds one game's box score.
const DefaultSummaryURL = "https://site.api.espn.com/apis/site/v2/sports/basketball/nba/summary"

type GameState int

const (
	GamePre GameState = iota
	GameLive
	GameFinal
)

// Game is one NBA game on the scoreboard.
type Game struct {
	ID     string // ESPN event id, the key for OnCourt
	Start  time.Time
	State  GameState
	Period int    // 0 before tip-off; 5 is the first overtime
	Clock  string // time left in the period, like "4:12"
	// Break is whether play is stopped between periods: halftime, or the
	// end of any other period.
	Break bool
	Teams []int // the two teams' ids, keys into ProTeams
}

// gameStates maps the scoreboard's status.type.state. Any other state,
// such as a postponed game's, reads as final: nothing more will score.
var gameStates = map[string]GameState{"pre": GamePre, "in": GameLive, "post": GameFinal}

// breaks are the scoreboard's status.type.name values for a stop between
// periods.
var breaks = map[string]bool{"STATUS_HALFTIME": true, "STATUS_END_PERIOD": true}

// NBAGames returns today's NBA games from the public scoreboard.
func (c *Client) NBAGames(ctx context.Context) ([]Game, error) {
	return c.scoreboardGames(ctx, c.ScoreboardURL)
}

// NBAGamesOn returns the NBA games on date's calendar day.
func (c *Client) NBAGamesOn(ctx context.Context, date time.Time) ([]Game, error) {
	return c.scoreboardGames(ctx, c.ScoreboardURL+"?"+url.Values{"dates": {date.Format("20060102")}}.Encode())
}

// scoreboardGames fetches the scoreboard at u and returns its games.
func (c *Client) scoreboardGames(ctx context.Context, u string) ([]Game, error) {
	var out struct {
		Events []struct {
			ID     string `json:"id"`
			Date   string `json:"date"`
			Status struct {
				Period       int    `json:"period"`
				DisplayClock string `json:"displayClock"`
				Type         struct {
					Name  string `json:"name"`
					State string `json:"state"`
				} `json:"type"`
			} `json:"status"`
			Competitions []struct {
				Competitors []struct {
					Team struct {
						ID string `json:"id"`
					} `json:"team"`
				} `json:"competitors"`
			} `json:"competitions"`
		} `json:"events"`
	}
	if err := c.getPublic(ctx, u, "scoreboard", &out); err != nil {
		return nil, err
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
		g := Game{
			ID:     e.ID,
			Start:  start,
			State:  state,
			Period: e.Status.Period,
			Clock:  e.Status.DisplayClock,
			Break:  breaks[e.Status.Type.Name],
		}
		for _, comp := range e.Competitions {
			for _, team := range comp.Competitors {
				id, err := strconv.Atoi(team.Team.ID)
				if err != nil {
					return nil, fmt.Errorf("espn: scoreboard team id %q: %w", team.Team.ID, err)
				}
				g.Teams = append(g.Teams, id)
			}
		}
		games[i] = g
	}
	return games, nil
}

// OnCourt returns whether each player in a game's box score is on the
// floor, keyed by player id. A player missing from the map is not in the
// box score.
func (c *Client) OnCourt(ctx context.Context, gameID string) (map[int]bool, error) {
	var out struct {
		Boxscore struct {
			Players []struct {
				Statistics []struct {
					Athletes []struct {
						Active  bool `json:"active"`
						Athlete struct {
							ID string `json:"id"`
						} `json:"athlete"`
					} `json:"athletes"`
				} `json:"statistics"`
			} `json:"players"`
		} `json:"boxscore"`
	}
	if err := c.getPublic(ctx, c.SummaryURL+"?"+url.Values{"event": {gameID}}.Encode(), "summary", &out); err != nil {
		return nil, err
	}
	onCourt := map[int]bool{}
	for _, team := range out.Boxscore.Players {
		for _, stats := range team.Statistics {
			for _, a := range stats.Athletes {
				id, err := strconv.Atoi(a.Athlete.ID)
				if err != nil {
					return nil, fmt.Errorf("espn: summary athlete id %q: %w", a.Athlete.ID, err)
				}
				onCourt[id] = a.Active
			}
		}
	}
	return onCourt, nil
}

// getPublic fetches one of ESPN's public NBA endpoints, which need no
// cookies, and decodes the JSON response into out. what names the
// endpoint in errors.
func (c *Client) getPublic(ctx context.Context, u, what string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return err
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return fmt.Errorf("espn: GET %s: %w", what, err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("espn: reading %s: %w", what, err)
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("espn: GET %s: HTTP %d: %s", what, resp.StatusCode, snippet(body))
	}
	if err := json.Unmarshal(body, out); err != nil {
		return fmt.Errorf("espn: decoding %s: %w", what, err)
	}
	return nil
}
