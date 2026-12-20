package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"fbball_tui/espn"
)

var (
	upKey    = tea.KeyPressMsg{Code: tea.KeyUp}
	downKey  = tea.KeyPressMsg{Code: tea.KeyDown}
	enterKey = tea.KeyPressMsg{Code: tea.KeyEnter}
	escKey   = tea.KeyPressMsg{Code: tea.KeyEscape}
	jKey     = tea.KeyPressMsg{Code: 'j', Text: "j"}
	kKey     = tea.KeyPressMsg{Code: 'k', Text: "k"}
)

const (
	guards  = "guards"
	combo   = "combo"
	forward = "forward"
	big     = "big"
)

// eligibility lists the slots each kind of player may play in, as ESPN
// sends them: always UT, bench, and IR.
var eligibility = map[string][]int{
	guards:  {0, 1, 5, 11, 12, 13},
	combo:   {0, 1, 2, 5, 6, 11, 12, 13},
	forward: {2, 3, 6, 11, 12, 13},
	big:     {4, 11, 12, 13},
}

func player(id, slot int, name, kind string) espn.RosterEntry {
	e := rostered(slot, name, "ACTIVE")
	e.PlayerID = id
	e.PlayerPoolEntry.Player.EligibleSlots = eligibility[kind]
	return e
}

func locked(e espn.RosterEntry) espn.RosterEntry {
	e.PlayerPoolEntry.LineupLocked = true
	return e
}

// lineupEntries has rows, from the top: PG Point Guy, SG Two Guard, SF
// Empty, PF Empty, C Big Man, G and F Empty, UT Wing Guy and two Empty,
// the Bench label, BE Empty (drawn only while a starter is held), BE Bench
// Guard, BE Locked Big, then two IR Empty.
func lineupEntries() []espn.RosterEntry {
	return []espn.RosterEntry{
		player(1, 0, "Point Guy", guards),
		player(2, 1, "Two Guard", combo),
		player(3, 4, "Big Man", big),
		player(4, 11, "Wing Guy", forward),
		player(5, 12, "Bench Guard", guards),
		locked(player(6, 12, "Locked Big", big)),
	}
}

// espnServer stands in for ESPN: it answers a lineup move with status,
// and body, and records each move's items. It answers reads with no
// teams and no matchups, and records each read's views.
type espnServer struct {
	moves [][]map[string]any
	reads [][]string
}

func newESPNServer(t *testing.T, status int, body string) (*espnServer, *httptest.Server) {
	t.Helper()
	s := &espnServer{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			s.reads = append(s.reads, r.URL.Query()["view"])
			w.Write([]byte(`{"teams":[],"schedule":[]}`))
			return
		}
		var tx struct {
			Items []map[string]any `json:"items"`
		}
		b, _ := io.ReadAll(r.Body)
		if err := json.Unmarshal(b, &tx); err != nil {
			t.Errorf("move body is not JSON: %s", b)
		}
		s.moves = append(s.moves, tx.Items)
		w.WriteHeader(status)
		w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return s, srv
}

const executed = `{"status":"EXECUTED"}`

// lineupPage is My Roster showing lineupEntries, with every ESPN request
// going to srv.
func lineupPage(t *testing.T, srv *httptest.Server, entries ...espn.RosterEntry) tea.Model {
	t.Helper()
	if entries == nil {
		entries = lineupEntries()
	}
	m := rosterPage(t, rosterLeague(), myRoster(entries...))
	client := m.(model).client
	client.BaseURL, client.WriteURL = srv.URL, srv.URL
	return m
}

// pressAll sends keys in order and returns the model and the last key's command.
func pressAll(m tea.Model, keys ...tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	var cmd tea.Cmd
	for _, k := range keys {
		m, cmd = m.Update(k)
	}
	return m, cmd
}

// cursorText is the text drawn on the cursor's orange background.
func cursorText(m tea.Model) string {
	match := regexp.MustCompile(`48;2;245;135;59m([^\x1b]*)`).FindAllStringSubmatch(m.View().Content, -1)
	// The tab bar's active pill is the first match.
	if len(match) < 2 {
		return ""
	}
	return strings.TrimSpace(match[1][1])
}

// isFaint is whether name's row in the Lineup panel draws its name faint.
func isFaint(m tea.Model, name string) bool {
	return strings.Contains(lineWith(m.View().Content, name), "\x1b[2m"+name)
}

// emptyIsFaint is whether the Empty in slot's row draws faint.
func emptyIsFaint(t *testing.T, m tea.Model, slot string) bool {
	t.Helper()
	for _, line := range strings.Split(m.View().Content, "\n") {
		if strings.HasPrefix(words(ansi.Strip(line)), "│ "+slot+" Empty") {
			return strings.Contains(line, "\x1b[2mEmpty")
		}
	}
	t.Fatalf("no empty %s row", slot)
	return false
}

func heldName(m tea.Model) string {
	for _, cell := range boxColumn(view(m), 0) {
		if _, after, ok := strings.Cut(cell, "▸ "); ok {
			name, _, _ := strings.Cut(after, "  ")
			return name
		}
	}
	return ""
}

func TestLineupMoves(t *testing.T) {
	row := func(slot int, id int, kind string) rosterRow {
		return rosterRow{slotID: slot, section: sectionOf(slot), playerID: id, eligible: eligibility[kind]}
	}
	empty := func(slot int) rosterRow { return rosterRow{slotID: slot, section: sectionOf(slot), empty: true} }
	lockedRow := func(r rosterRow) rosterRow { r.locked = true; return r }
	move := func(id, from, to int) espn.LineupMove {
		return espn.LineupMove{PlayerID: id, FromSlot: from, ToSlot: to}
	}

	tests := []struct {
		name   string
		held   rosterRow
		target rosterRow
		want   []espn.LineupMove // nil when illegal
	}{
		{"into an empty slot he fits", row(12, 1, guards), empty(1), []espn.LineupMove{move(1, 12, 1)}},
		{"swap with a player who fits his slot", row(12, 1, guards), row(0, 2, guards), []espn.LineupMove{move(1, 12, 0), move(2, 0, 12)}},
		{"starter to the bench's open seat", row(4, 1, big), empty(12), []espn.LineupMove{move(1, 4, 12)}},
		{"UT to UT swap", row(11, 1, big), row(11, 2, forward), nil},
		{"bench to bench", row(12, 1, guards), row(12, 2, big), nil},
		{"bench player to the open seat", row(12, 1, guards), empty(12), nil},
		{"onto himself", row(0, 1, guards), row(0, 1, guards), nil},
		{"held player locked", lockedRow(row(12, 1, guards)), empty(1), nil},
		{"target player locked", row(12, 1, guards), lockedRow(row(0, 2, guards)), nil},
		{"held player not eligible for the slot", row(12, 1, big), empty(0), nil},
		{"target player not eligible for the held player's slot", row(4, 1, big), row(11, 2, guards), nil},
		{"target player eligible for the held player's slot", row(11, 1, guards), row(4, 2, big), nil},
		{"into an empty IR slot", row(12, 1, guards), empty(13), []espn.LineupMove{move(1, 12, 13)}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := lineupMoves(tt.held, tt.target)
			if ok != (tt.want != nil) || !reflect.DeepEqual(got, tt.want) {
				t.Errorf("lineupMoves = %v, %v; want %v", got, ok, tt.want)
			}
		})
	}
}

func TestCursorMovesOverTheLineup(t *testing.T) {
	_, srv := newESPNServer(t, 200, executed)
	m := lineupPage(t, srv)
	if got := cursorText(m); got != "Point Guy" {
		t.Errorf("cursor opens on %q, want the first row, Point Guy", got)
	}
	m = press(m, downKey, jKey)
	if got := cursorText(m); got != "Empty" || !strings.Contains(lineWith(view(m), "SF"), "Empty") {
		t.Errorf("two rows down, cursor is on %q, want SF's Empty", got)
	}
	m = press(m, kKey, upKey, upKey)
	if got := cursorText(m); got != "Point Guy" {
		t.Errorf("cursor went past the top to %q", got)
	}
	m = press(m, downKey, downKey, downKey, downKey, downKey, downKey, downKey, downKey, downKey, downKey)
	if got := cursorText(m); got != "Bench Guard" {
		t.Errorf("ten rows down, cursor is on %q, want Bench Guard: the open bench seat is only a stop while holding", got)
	}
}

func TestMovingAPlayerSendsTheMoveAndRefetchesTheLineup(t *testing.T) {
	espnSrv, srv := newESPNServer(t, 200, executed)
	m, cmd := pressAll(lineupPage(t, srv), downKey, enterKey, downKey, enterKey)
	if cmd == nil {
		t.Fatal("enter on a legal slot sent nothing")
	}
	if got := statusRow(m); !strings.HasPrefix(got, "Moving Two Guard to SF…") {
		t.Errorf("status line while saving = %q", got)
	}

	msg := cmd()
	want := [][]map[string]any{{{"playerId": 2.0, "type": "LINEUP", "fromLineupSlotId": 1.0, "toLineupSlotId": 2.0}}}
	if !reflect.DeepEqual(espnSrv.moves, want) {
		t.Fatalf("ESPN got moves %v, want %v", espnSrv.moves, want)
	}

	before := m.(model).pending
	m, cmd = m.Update(msg)
	if got := statusRow(m); strings.Contains(got, "Moving") {
		t.Errorf("status line after the move landed = %q, want the move gone", got)
	}
	if got := m.(model).pending; got != before+2 {
		t.Errorf("pending = %d after the move, want %d: rosters and box scores", got, before+2)
	}
	if cmd == nil {
		t.Fatal("a done move started no refetch")
	}
	for _, c := range cmd().(tea.BatchMsg) {
		c()
	}
	var views []string
	for _, v := range espnSrv.reads {
		views = append(views, strings.Join(v, ","))
	}
	if !strings.Contains(strings.Join(views, " "), "mRoster") || !strings.Contains(strings.Join(views, " "), "mScoreboard") {
		t.Errorf("after the move, ESPN got reads %v, want the rosters and the box scores", views)
	}
}

func TestSwapAndMoveToTheBench(t *testing.T) {
	espnSrv, srv := newESPNServer(t, 200, executed)
	m := lineupPage(t, srv)
	for range 10 {
		m = press(m, downKey)
	}
	m = press(m, enterKey, upKey, upKey, upKey, upKey, upKey)
	if got := cursorText(m); got != "Two Guard" {
		t.Fatalf("cursor on %q, want Two Guard", got)
	}
	_, cmd := m.Update(enterKey)
	if cmd == nil {
		t.Fatal("swap sent nothing")
	}
	cmd()

	m = press(lineupPage(t, srv), downKey, downKey, downKey, downKey, enterKey)
	m = press(m, downKey, downKey, downKey)
	if got := cursorText(m); got != "Empty" {
		t.Fatalf("holding Big Man, cursor on %q, want the open bench seat", got)
	}
	_, cmd = m.Update(enterKey)
	if cmd == nil {
		t.Fatal("move to the bench sent nothing")
	}
	cmd()

	want := [][]map[string]any{
		{
			{"playerId": 5.0, "type": "LINEUP", "fromLineupSlotId": 12.0, "toLineupSlotId": 1.0},
			{"playerId": 2.0, "type": "LINEUP", "fromLineupSlotId": 1.0, "toLineupSlotId": 12.0},
		},
		{{"playerId": 3.0, "type": "LINEUP", "fromLineupSlotId": 4.0, "toLineupSlotId": 12.0}},
	}
	if !reflect.DeepEqual(espnSrv.moves, want) {
		t.Errorf("ESPN got moves\n%v\nwant\n%v", espnSrv.moves, want)
	}
}

func TestLockedPlayerCannotBePickedUp(t *testing.T) {
	_, srv := newESPNServer(t, 200, executed)
	m := lineupPage(t, srv)
	for range 11 {
		m = press(m, downKey)
	}
	if got := cursorText(m); got != "Locked Big" {
		t.Fatalf("cursor on %q, want Locked Big", got)
	}
	m, cmd := m.Update(enterKey)
	if got := statusRow(m); !strings.HasPrefix(got, "Locked Big's game has started.") {
		t.Errorf("status line = %q, want the refusal", got)
	}
	if got := heldName(m); got != "" || cmd != nil {
		t.Errorf("a locked player was picked up: held %q", got)
	}
	m = press(m, upKey)
	if got := statusRow(m); strings.Contains(got, "has started") {
		t.Errorf("the refusal outlived the next key: %q", got)
	}
}

func TestHoldingMarksThePlayerAndFadesSlotsHeCantTake(t *testing.T) {
	espnSrv, srv := newESPNServer(t, 200, executed)
	m := press(lineupPage(t, srv), enterKey)
	if got := heldName(m); got != "Point Guy" {
		t.Fatalf("held marker on %q, want Point Guy", got)
	}
	// Point Guy plays guard. Two Guard and Bench Guard can swap with him;
	// Big Man and Wing Guy can't play PG, and Locked Big's game is on.
	for name, want := range map[string]bool{"Two Guard": false, "Bench Guard": false, "Big Man": true, "Wing Guy": true, "Locked Big": true} {
		if got := isFaint(m, name); got != want {
			t.Errorf("%s faint = %v, want %v", name, got, want)
		}
	}

	if !emptyIsFaint(t, m, "SF") || emptyIsFaint(t, m, "G") {
		t.Error("want the empty G slot, where a guard can go, drawn plain, and the empty SF slot faint")
	}

	// The cursor jumps over slots he can't take: Big Man, the empty SF, PF
	// and F, Wing Guy, and Locked Big.
	var path []string
	for range 9 {
		m = press(m, downKey)
		path = append(path, cursorText(m))
	}
	want := []string{"Two Guard", "Empty", "Empty", "Empty", "Empty", "Bench Guard", "Empty", "Empty", "Empty"}
	if !reflect.DeepEqual(path, want) {
		t.Errorf("holding Point Guy, down stops on %q, want %q", path, want)
	}
	for range 9 {
		m = press(m, upKey)
	}
	if got := cursorText(m); got != "Point Guy" {
		t.Errorf("holding Point Guy, up from the bottom ends on %q, want his own row", got)
	}
	if len(espnSrv.moves) != 0 {
		t.Error("moving the cursor sent a move")
	}
}

func TestEscCancelsAHoldAndQuitsOtherwise(t *testing.T) {
	_, srv := newESPNServer(t, 200, executed)
	m, _ := pressAll(lineupPage(t, srv), enterKey)
	_, footer := headerAndFooter(m)
	if !strings.Contains(words(footer), "esc cancel") {
		t.Errorf("footer while holding = %q, want esc cancel", footer)
	}
	m, cmd := m.Update(escKey)
	if cmd != nil {
		t.Error("esc while holding quit")
	}
	if got := heldName(m); got != "" {
		t.Errorf("esc left %q held", got)
	}
	_, cmd = m.Update(escKey)
	if cmd == nil {
		t.Fatal("esc with nothing held did not quit")
	}
	if _, ok := cmd().(tea.QuitMsg); !ok {
		t.Error("esc with nothing held did not quit")
	}
}

func TestFailedMoveShowsESPNsReasonInRed(t *testing.T) {
	_, srv := newESPNServer(t, 409, `{"messages":["Big Man is not eligible for the PG slot."],"details":[{"message":"Big Man is not eligible for the PG slot.","type":"TRAN_ROSTER_INELIGIBLE_SLOT"}]}`)
	m, cmd := pressAll(lineupPage(t, srv), enterKey, downKey, enterKey)
	if cmd == nil {
		t.Fatal("no move sent")
	}
	before := m.(model).pending
	m, cmd = m.Update(cmd())
	if cmd == nil || m.(model).pending <= before {
		t.Error("a failed move started no refresh")
	}
	raw := strings.Split(m.View().Content, "\n")[statusRowIndex]
	if got := ansi.Strip(raw); !strings.Contains(got, "Big Man is not eligible for the PG slot.") {
		t.Errorf("status line = %q, want ESPN's reason", got)
	}
	if !strings.Contains(raw, "\x1b[31m") {
		t.Errorf("ESPN's reason is not red: %q", raw)
	}
	if got := heldName(m); got != "" {
		t.Errorf("after a failed move, %q is still held", got)
	}
	m = press(m, downKey)
	if got := statusRow(m); strings.Contains(got, "not eligible") {
		t.Errorf("the failure outlived the next key: %q", got)
	}
}

func TestRosterFooterAddsLineupKeysAndFits(t *testing.T) {
	_, srv := newESPNServer(t, 200, executed)
	m := lineupPage(t, srv)
	_, footer := headerAndFooter(m)
	if got, want := words(footer), "↑↓ select enter move tab next 1-5 jump r refresh q quit"; got != want {
		t.Errorf("My Roster footer = %q, want %q", got, want)
	}
	m, _ = pressAll(m, enterKey)
	checkFits(t, m.View().Content, 30)
	_, footer = headerAndFooter(openTab(m, "Standings"))
	if got, want := words(footer), "tab next 1-5 jump r refresh q quit"; got != want {
		t.Errorf("Standings footer = %q, want %q", got, want)
	}
}

func TestCursorHighlightEndsWithTheName(t *testing.T) {
	_, srv := newESPNServer(t, 200, executed)
	m := lineupPage(t, srv)
	match := regexp.MustCompile(`48;2;245;135;59m([^\x1b]*)`).FindAllStringSubmatch(m.View().Content, -1)
	if len(match) < 2 || match[1][1] != "Point Guy" {
		t.Errorf("highlighted text = %q, want exactly \"Point Guy\"", match[1][1])
	}
}

func TestOpenBenchSeatShowsOnlyWhileHoldingAPlayerWhoCanGoThere(t *testing.T) {
	_, srv := newESPNServer(t, 200, executed)
	m := lineupPage(t, srv)
	if strings.Contains(words(view(m)), "BE Empty") {
		t.Error("browsing shows an open bench seat")
	}
	if got := words(view(press(m, enterKey))); !strings.Contains(got, "BE Empty") {
		t.Error("holding Point Guy shows no open bench seat")
	}
	for range 10 {
		m = press(m, downKey)
	}
	m = press(m, enterKey)
	if got := heldName(m); got != "Bench Guard" {
		t.Fatalf("held %q, want Bench Guard", got)
	}
	if strings.Contains(words(view(m)), "BE Empty") {
		t.Error("holding a bench player shows an open bench seat")
	}
}

func TestEscWhileSavingDoesNotQuit(t *testing.T) {
	_, srv := newESPNServer(t, 200, executed)
	m, _ := pressAll(lineupPage(t, srv), enterKey, downKey, enterKey)
	if !strings.Contains(statusRow(m), "Moving") {
		t.Fatalf("status line = %q, want a move saving", statusRow(m))
	}
	if _, cmd := m.Update(escKey); cmd != nil {
		t.Error("esc while a move is saving returned a command, want nothing")
	}
}

func TestLeavingMyRosterPutsBackTheHeldPlayer(t *testing.T) {
	_, srv := newESPNServer(t, 200, executed)
	m := press(lineupPage(t, srv), enterKey, tabKey, shiftTabKey)
	if got := heldName(m); got != "" {
		t.Errorf("after leaving My Roster and coming back, %q is held", got)
	}
}

func TestSnapshotLineupCannotBeEdited(t *testing.T) {
	_, srv := newESPNServer(t, 200, executed)
	page := lineupPage(t, srv).(model)
	page.savedAt = page.rosters.asOf
	m, cmd := pressAll(page, enterKey)
	if got := heldName(m); got != "" || cmd != nil {
		t.Errorf("picked up %q from the saved snapshot", got)
	}
	if got := statusRow(m); !strings.Contains(got, "Waiting for the live lineup") {
		t.Errorf("status line = %q, want the wait message", got)
	}
}

func TestOlderFetchDoesNotReplaceNewerData(t *testing.T) {
	newer := result[int]{val: 2, asOf: fetchedAt}
	if got := apply(newer, fetched[int]{val: 1, at: fetchedAt.Add(-time.Second)}); got.val != 2 || got.err != nil {
		t.Errorf("a request started before the held value replaced it: %+v", got)
	}
}
