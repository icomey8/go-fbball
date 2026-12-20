// Package espn is a client for the ESPN fantasy basketball API. It reads one
// league and can change the lineup of the user's own team.
package espn

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"
)

const (
	DefaultBaseURL  = "https://lm-api-reads.fantasy.espn.com/apis/v3/games/fba"
	DefaultWriteURL = "https://lm-api-writes.fantasy.espn.com/apis/v3/games/fba"
)

// ErrUnauthorized means ESPN refused the cookies, usually because espn_s2 expired.
var ErrUnauthorized = errors.New("espn: not authorized (espn_s2/SWID cookies missing or expired)")

// Client reads one league in one season, and writes to it through WriteURL.
type Client struct {
	BaseURL       string
	WriteURL      string
	ScoreboardURL string
	SummaryURL    string
	HTTP          *http.Client
	Season        int // the year the NBA season ends: the 2026-27 season is 2027
	Creds         Credentials
}

func NewClient(creds Credentials, season int) *Client {
	return &Client{
		BaseURL:       DefaultBaseURL,
		WriteURL:      DefaultWriteURL,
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
	return c.do(ctx, http.MethodGet, u, nil, filter, out)
}

// do sends one request with the league cookies and decodes the JSON
// response into out. body, when not nil, is sent as JSON, and filter as
// the X-Fantasy-Filter header. A refusal with a message from ESPN, such as
// "Jusuf Nurkic is not eligible for the PG slot.", becomes an error whose
// text is that message.
func (c *Client) do(ctx context.Context, method, u string, body, filter, out any) error {
	var payload io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		payload = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, u, payload)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Cookie", fmt.Sprintf("espn_s2=%s; SWID=%s", c.Creds.EspnS2, c.Creds.SWID))
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if filter != nil {
		f, err := json.Marshal(filter)
		if err != nil {
			return err
		}
		req.Header.Set("X-Fantasy-Filter", string(f))
	}

	what := method + " " + req.URL.RequestURI()
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return fmt.Errorf("espn: %s: %w", what, err)
	}
	defer resp.Body.Close()
	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("espn: reading %s: %w", what, err)
	}

	switch {
	case resp.StatusCode == http.StatusUnauthorized,
		resp.StatusCode == http.StatusForbidden:
		return fmt.Errorf("%w (HTTP %d)", ErrUnauthorized, resp.StatusCode)
	case resp.StatusCode < 200 || resp.StatusCode > 299:
		if msg := refusal(respBody); msg != "" {
			return errors.New(msg)
		}
		return fmt.Errorf("espn: %s: HTTP %d: %s", what, resp.StatusCode, snippet(respBody))
	case !json.Valid(respBody):
		return fmt.Errorf("espn: %s: body is not JSON: %s", what, snippet(respBody))
	}

	if err := json.Unmarshal(respBody, out); err != nil {
		return fmt.Errorf("espn: decoding %s: %w", what, err)
	}
	return nil
}

// refusal is the first message in an ESPN error body, as in
// {"details":[{"message":"...","type":"TRAN_ROSTER_INELIGIBLE_SLOT"}]},
// or "" when the body has none.
func refusal(body []byte) string {
	var out struct {
		Details []struct {
			Message string `json:"message"`
		} `json:"details"`
	}
	if json.Unmarshal(body, &out) != nil {
		return ""
	}
	for _, d := range out.Details {
		if d.Message != "" {
			return d.Message
		}
	}
	return ""
}

func snippet(body []byte) string {
	if len(body) > 200 {
		return string(body[:200]) + "..."
	}
	return string(body)
}
