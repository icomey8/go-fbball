// Command fetchfixtures calls every espn.Client endpoint against the live
// league and saves each raw JSON response under testdata/fixtures/ for the
// offline tests in package espn.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"

	"fbball_tui/espn"
)

// freeAgentLimit must match the count TestFreeAgents expects.
const freeAgentLimit = 25

func main() {
	season := flag.Int("season", 2027, "season id: the year the NBA season ends")
	dir := flag.String("out", "testdata/fixtures", "directory to write fixtures into")
	flag.Parse()

	creds, err := espn.LoadCredentials()
	if err != nil {
		log.Fatal(err)
	}
	client := espn.NewClient(creds, *season)
	rec := &recorder{}
	client.HTTP.Transport = rec

	if err := os.MkdirAll(*dir, 0o755); err != nil {
		log.Fatal(err)
	}
	// save writes the body of the request that just finished.
	save := func(name string, err error) {
		if err != nil {
			log.Fatalf("%s: %v", name, err)
		}
		var pretty bytes.Buffer
		if err := json.Indent(&pretty, rec.last, "", "  "); err != nil {
			log.Fatalf("%s: %v", name, err)
		}
		path := filepath.Join(*dir, name+".json")
		if err := os.WriteFile(path, pretty.Bytes(), 0o644); err != nil {
			log.Fatal(err)
		}
		fmt.Printf("wrote %s (%d bytes)\n", path, pretty.Len())
	}

	ctx := context.Background()
	league, err := client.League(ctx)
	save("league", err)
	matchupPeriod := league.Status.CurrentMatchupPeriod
	scoringPeriod := league.ScoringPeriodID

	_, err = client.Standings(ctx)
	save("standings", err)

	rosters, err := client.Rosters(ctx, scoringPeriod)
	save("rosters", err)

	_, err = client.Scoreboard(ctx, matchupPeriod)
	save("scoreboard", err)

	_, err = client.BoxScores(ctx, matchupPeriod, scoringPeriod)
	save("box_scores", err)

	_, err = client.FreeAgents(ctx, scoringPeriod, freeAgentLimit)
	save("free_agents", err)

	var ids []int
	for _, e := range rosters[0].Roster.Entries[:3] {
		ids = append(ids, e.PlayerID)
	}
	_, err = client.PlayerInfo(ctx, ids, 7)
	save("player_info", err)

	_, err = client.RecentActivity(ctx, 25)
	save("recent_activity", err)
}

// recorder is an http.RoundTripper that keeps the last response body so
// fixtures hold exactly the bytes ESPN sent.
type recorder struct {
	last []byte
}

func (r *recorder) RoundTrip(req *http.Request) (*http.Response, error) {
	resp, err := http.DefaultTransport.RoundTrip(req)
	if err != nil {
		return nil, err
	}
	body, err := io.ReadAll(resp.Body)
	resp.Body.Close()
	if err != nil {
		return nil, err
	}
	r.last = body
	resp.Body = io.NopCloser(bytes.NewReader(body))
	return resp, nil
}
