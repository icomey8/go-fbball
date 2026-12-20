// Package espn is a read-only client for the ESPN fantasy basketball API.
package espn

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"
)

const DefaultBaseURL = "https://lm-api-reads.fantasy.espn.com/apis/v3/games/fba"

// ErrUnauthorized means ESPN refused the cookies, usually because espn_s2 expired.
var ErrUnauthorized = errors.New("espn: not authorized (espn_s2/SWID cookies missing or expired)")

// Client reads one league in one season.
type Client struct {
	BaseURL       string
	ScoreboardURL string
	SummaryURL    string
	HTTP          *http.Client
	Season        int // the year the NBA season ends: the 2026-27 season is 2027
	Creds         Credentials
}

func NewClient(creds Credentials, season int) *Client {
	return &Client{
		BaseURL:       DefaultBaseURL,
		ScoreboardURL: DefaultScoreboardURL,
		SummaryURL:    DefaultSummaryURL,
		HTTP: &http.Client{
			Timeout: 30 * time.Second,
		},
		Season: season,
		Creds:  creds,
	}
}

// leaguePath is the path of this client's league, plus suffix, below the season.
func (c *Client) leaguePath(suffix string) string {
	return fmt.Sprintf("/segments/0/leagues/%d%s", c.Creds.LeagueID, suffix)
}

// get fetches path, which is relative to the season, and decodes the JSON
// response into out.
func (c *Client) get(ctx context.Context, path string, views []string, query url.Values, filter any, out any) error {
	q := url.Values{}
	for k, vs := range query {
		q[k] = vs
	}
	for _, v := range views {
		q.Add("view", v)
	}
	u := fmt.Sprintf("%s/seasons/%d%s?%s", c.BaseURL, c.Season, path, q.Encode())

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Cookie", fmt.Sprintf("espn_s2=%s; SWID=%s", c.Creds.EspnS2, c.Creds.SWID))
	if filter != nil {
		f, err := json.Marshal(filter)
		if err != nil {
			return err
		}
		req.Header.Set("X-Fantasy-Filter", string(f))
	}

	resp, err := c.HTTP.Do(req)
	if err != nil {
		return fmt.Errorf("espn: GET %v: %w", views, err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("espn: reading %v: %w", views, err)
	}

	switch {
	case resp.StatusCode == http.StatusUnauthorized,
		resp.StatusCode == http.StatusForbidden:
		return fmt.Errorf("%w (HTTP %d)", ErrUnauthorized, resp.StatusCode)
	case resp.StatusCode != http.StatusOK:
		return fmt.Errorf("espn: GET %v: HTTP %d: %s", views, resp.StatusCode, snippet(body))
	case !json.Valid(body):
		return fmt.Errorf("espn: GET %v: body is not JSON: %s", views, snippet(body))
	}

	if err := json.Unmarshal(body, out); err != nil {
		return fmt.Errorf("espn: decoding %v: %w", views, err)
	}
	return nil
}

func snippet(body []byte) string {
	if len(body) > 200 {
		return string(body[:200]) + "..."
	}
	return string(body)
}
