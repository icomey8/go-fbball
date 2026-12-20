package main

import (
	"context"
	"fmt"
	"slices"

	tea "charm.land/bubbletea/v2"

	"fbball_tui/espn"
)

// editStep is where the user is in moving a player on My Roster.
type editStep int

const (
	// browsing moves the cursor over the lineup; nobody is picked up.
	browsing editStep = iota
	// holding has a player picked up, waiting for the slot to put him in.
	holding
	// saving has a move on its way to ESPN.
	saving
)

// lineupEdit is My Roster's edit state.
type lineupEdit struct {
	step editStep
	// cursor is the lineup row under the cursor. at keeps it on the lineup
	// when a refresh changes the rows.
	cursor int
	// held is the player id of the player picked up. It is an id, not a
	// row, so a refresh that moves rows keeps the same player in hand.
	held int
	// moving is the status line while saving, like "Moving X to PG…".
	moving string
	// err is the last refusal or failed move, shown until the next key.
	err string
}

// openSeat is the bench's empty row. It is only a place to put a held
// starter, so it is drawn, and the cursor stops on it, only then.
func openSeat(r rosterRow) bool {
	return r.section == bench && r.empty
}

// at is the row the cursor is on: the stored row kept inside the lineup,
// and off the open seat unless a player is held.
func (e lineupEdit) at(rows []rosterRow) int {
	i := max(0, min(e.cursor, len(rows)-1))
	if e.step != holding && openSeat(rows[i]) {
		if i+1 < len(rows) {
			i++
		} else if i > 0 {
			i--
		}
	}
	return i
}

// nextRow is the next row up (delta -1) or down (delta 1) from the cursor
// that it can stop on: any player or empty starter slot while browsing, and
// while holding only the held player's row and the slots he can go to.
func (e lineupEdit) nextRow(rows []rosterRow, delta int) int {
	h := e.heldRow(rows)
	for i := e.at(rows) + delta; i >= 0 && i < len(rows); i += delta {
		if e.step != holding {
			if !openSeat(rows[i]) {
				return i
			}
			continue
		}
		if h < 0 || i == h {
			return i
		}
		if _, legal := lineupMoves(rows[h], rows[i]); legal {
			return i
		}
	}
	return e.at(rows)
}

// heldRow is the held player's row, or -1 once a refresh no longer has
// him on the team.
func (e lineupEdit) heldRow(rows []rosterRow) int {
	return slices.IndexFunc(rows, func(r rosterRow) bool { return !r.empty && r.playerID == e.held })
}

// lineupMoves is what ESPN needs to put the held row's player in the
// target row's slot: one move into an empty slot, or two to swap with the
// player there. ok is false when ESPN would refuse it: the same slot, a
// player whose game has started, or a player not eligible for the slot
// he would land in.
func lineupMoves(held, target rosterRow) (moves []espn.LineupMove, ok bool) {
	switch {
	case held.slotID == target.slotID,
		held.locked,
		!target.empty && target.locked,
		!slices.Contains(held.eligible, target.slotID),
		!target.empty && !slices.Contains(target.eligible, held.slotID):
		return nil, false
	}
	moves = []espn.LineupMove{{PlayerID: held.playerID, FromSlot: held.slotID, ToSlot: target.slotID}}
	if !target.empty {
		moves = append(moves, espn.LineupMove{PlayerID: target.playerID, FromSlot: target.slotID, ToSlot: held.slotID})
	}
	return moves, true
}

// myLineup is the user's lineup rows, and false until the league and
// rosters have loaded or when no team in the league is the user's.
func (m model) myLineup() ([]rosterRow, bool) {
	if m.league.asOf.IsZero() || m.rosters.asOf.IsZero() {
		return nil, false
	}
	id := myTeamID(m.league.val, m.client.Creds.SWID)
	for _, r := range m.rosters.val {
		if r.TeamID == id {
			return rosterRows(r.Roster.Entries, m.league.val), true
		}
	}
	return nil, false
}

// rosterKeys handles My Roster's keys. handled is false for any other key,
// which then does what it does on every page.
func rosterKeys(m model, key string) (next model, cmd tea.Cmd, handled bool) {
	rows, ok := m.myLineup()
	if !ok {
		return m, nil, false
	}
	switch key {
	case "up", "k":
		m.edit.cursor = m.edit.nextRow(rows, -1)
	case "down", "j":
		m.edit.cursor = m.edit.nextRow(rows, 1)
	case "enter":
		m, cmd = m.pressEnter(rows)
	case "esc":
		switch m.edit.step {
		case browsing:
			return m, nil, false
		case holding:
			m.edit.step = browsing
		}
	default:
		return m, nil, false
	}
	return m, cmd, true
}

// pressEnter picks up the player under the cursor, or, with a player held,
// sends the move that puts him there. Enter on the held player puts him
// back, and enter on a slot he can't go to does nothing.
func (m model) pressEnter(rows []rosterRow) (model, tea.Cmd) {
	at := m.edit.at(rows)
	target := rows[at]
	switch m.edit.step {
	case browsing:
		switch {
		case !m.savedAt.IsZero() && !m.rosters.asOf.After(m.savedAt):
			m.edit.err = "Waiting for the live lineup…"
		case target.empty:
			m.edit.err = "Nobody is in that slot."
		case target.locked:
			m.edit.err = target.name + "'s game has started."
		default:
			m.edit.step, m.edit.held = holding, target.playerID
		}
	case holding:
		h := m.edit.heldRow(rows)
		if h < 0 || h == at {
			m.edit.step = browsing
			return m, nil
		}
		moves, ok := lineupMoves(rows[h], target)
		if !ok {
			return m, nil
		}
		m.edit.step = saving
		m.edit.moving = fmt.Sprintf("Moving %s to %s…", rows[h].name, espn.LineupSlots[target.slotID])
		return m, m.sendMoves(moves)
	}
	return m, nil
}

// moved is the message a lineup move sends back to Update.
type moved struct{ err error }

func (m model) sendMoves(moves []espn.LineupMove) tea.Cmd {
	client, league := m.client, m.league.val
	team := myTeamID(league, client.Creds.SWID)
	return func() tea.Msg {
		return moved{client.MoveLineup(context.Background(), team, league.ScoringPeriodID, moves)}
	}
}

// onMoved ends the move. A done move refetches today's rosters and box
// scores, so My Roster and My Matchup both show the new lineup, and the end
// of that fetch saves the snapshot. A failed move shows ESPN's reason and
// refetches the league too, since ESPN often refuses a move made from stale
// data: yesterday's day, or a game that has since started.
func (m model) onMoved(msg moved) (model, tea.Cmd) {
	m.edit.step, m.edit.moving = browsing, ""
	if msg.err != nil {
		m.edit.err = msg.err.Error()
		return m.refresh(scopeFull)
	}
	cmds := m.fetchToday(m.league.val)
	m.pending += len(cmds)
	return m, tea.Batch(cmds...)
}

// status is the edit's part of the status line: the last refusal or
// failure in red, or the move being saved.
func (e lineupEdit) status() string {
	switch {
	case e.err != "":
		return red.Render(e.err)
	case e.step == saving:
		return e.moving
	}
	return ""
}

// looks is how each lineup row draws in the current edit state.
func (e lineupEdit) looks(rows []rosterRow) []rowLook {
	looks := make([]rowLook, len(rows))
	looks[e.at(rows)].cursor = true
	if e.step == browsing {
		return looks
	}
	h := e.heldRow(rows)
	if h < 0 {
		return looks
	}
	looks[h].role = roleHeld
	if e.step != holding {
		return looks
	}
	for i, r := range rows {
		if i == h {
			continue
		}
		looks[i].role = roleBlocked
		if _, legal := lineupMoves(rows[h], r); legal {
			looks[i].role = roleTarget
		}
	}
	return looks
}

// rosterHints are My Roster's footer keys, before the keys every page has.
func rosterHints(m model) []keyHint {
	hints := []keyHint{{"↑↓", "select"}, {"enter", "move"}}
	if m.edit.step == holding {
		hints = append(hints, keyHint{"esc", "cancel"})
	}
	return hints
}
