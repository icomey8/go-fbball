package espn

import (
	"context"
	"fmt"
	"net/http"
)

// LineupMove moves one player of the user's team from one lineup slot to
// another. Slots are keys into LineupSlots. A swap is two moves, one for
// each player.
type LineupMove struct {
	PlayerID int
	FromSlot int
	ToSlot   int
}

// MoveLineup makes moves, all at once, in teamID's lineup on
// scoringPeriodID. ESPN only accepts the league's current scoring period.
// It refuses an illegal move, such as a player in a slot he is not
// eligible for, and the error's text is ESPN's reason.
func (c *Client) MoveLineup(ctx context.Context, teamID, scoringPeriodID int, moves []LineupMove) error {
	type item struct {
		PlayerID int    `json:"playerId"`
		Type     string `json:"type"`
		From     int    `json:"fromLineupSlotId"`
		To       int    `json:"toLineupSlotId"`
	}
	items := make([]item, len(moves))
	for i, mv := range moves {
		items[i] = item{PlayerID: mv.PlayerID, Type: "LINEUP", From: mv.FromSlot, To: mv.ToSlot}
	}
	body := struct {
		IsLeagueManager bool   `json:"isLeagueManager"`
		TeamID          int    `json:"teamId"`
		Type            string `json:"type"`
		MemberID        string `json:"memberId"`
		ScoringPeriodID int    `json:"scoringPeriodId"`
		ExecutionType   string `json:"executionType"`
		Items           []item `json:"items"`
	}{
		TeamID:          teamID,
		Type:            "ROSTER",
		MemberID:        c.Creds.SWID,
		ScoringPeriodID: scoringPeriodID,
		ExecutionType:   "EXECUTE",
		Items:           items,
	}
	var out struct {
		Status string `json:"status"`
	}
	u := fmt.Sprintf("%s/seasons/%d%s", c.WriteURL, c.Season, c.leaguePath("/transactions/"))
	if err := c.do(ctx, http.MethodPost, u, body, nil, &out); err != nil {
		return err
	}
	if out.Status != "EXECUTED" {
		return fmt.Errorf("espn: lineup move not executed: status %q", out.Status)
	}
	return nil
}
