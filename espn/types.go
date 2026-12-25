package espn

import (
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata"
)

type League struct {
	ID              int      `json:"id"`
	SeasonID        int      `json:"seasonId"`
	ScoringPeriodID int      `json:"scoringPeriodId"` // today: one scoring period is one day
	Settings        Settings `json:"settings"`
	Status          Status   `json:"status"`
	Teams           []Team   `json:"teams"`
	Members         []Member `json:"members"`
}

type Settings struct {
	Name             string           `json:"name"`
	Size             int              `json:"size"`
	ScoringSettings  ScoringSettings  `json:"scoringSettings"`
	ScheduleSettings ScheduleSettings `json:"scheduleSettings"`
	RosterSettings   RosterSettings   `json:"rosterSettings"`
}

type ScoringSettings struct {
	ScoringType  string        `json:"scoringType"`
	ScoringItems []ScoringItem `json:"scoringItems"`
}

// ScoringItem is the fantasy points one unit of a stat is worth.
type ScoringItem struct {
	StatID int     `json:"statId"` // key into StatNames
	Points float64 `json:"points"`
}

type ScheduleSettings struct {
	MatchupPeriodCount int `json:"matchupPeriodCount"`
	PlayoffTeamCount   int `json:"playoffTeamCount"`
	// MatchupPeriods maps a matchup period to the schedule period(s) it spans.
	// These are week numbers, not scoring period (day) ids; use
	// MatchupSide.PointsByScoringPeriod to find a matchup's days.
	MatchupPeriods map[int][]int `json:"matchupPeriods"`
}

type RosterSettings struct {
	LineupSlotCounts map[int]int `json:"lineupSlotCounts"` // lineup slot id -> slots
}

type Status struct {
	CurrentMatchupPeriod int `json:"currentMatchupPeriod"`
	FirstScoringPeriod   int `json:"firstScoringPeriod"`
	FinalScoringPeriod   int `json:"finalScoringPeriod"`
	LatestScoringPeriod  int `json:"latestScoringPeriod"`
	// TransactionScoringPeriod is the first day a player added now can score.
	TransactionScoringPeriod int  `json:"transactionScoringPeriod"`
	IsActive                 bool `json:"isActive"`
}

type Member struct {
	ID          string `json:"id"` // SWID-style GUID; matches Team.Owners
	DisplayName string `json:"displayName"`
	FirstName   string `json:"firstName"`
	LastName    string `json:"lastName"`
}

type Team struct {
	ID           int      `json:"id"`
	Abbrev       string   `json:"abbrev"`
	Name         string   `json:"name"`
	Logo         string   `json:"logo"`
	Owners       []string `json:"owners"` // Member ids
	PrimaryOwner string   `json:"primaryOwner"`
	Points       float64  `json:"points"`
	PlayoffSeed  int      `json:"playoffSeed"` // current standings position
	// RankCalculatedFinal is the final standing once the season ends; 0 before.
	RankCalculatedFinal int `json:"rankCalculatedFinal"`
	Record              struct {
		Overall Record `json:"overall"`
	} `json:"record"`
}

type Record struct {
	Wins          int     `json:"wins"`
	Losses        int     `json:"losses"`
	Ties          int     `json:"ties"`
	Percentage    float64 `json:"percentage"`
	GamesBack     float64 `json:"gamesBack"`
	PointsFor     float64 `json:"pointsFor"`
	PointsAgainst float64 `json:"pointsAgainst"`
	StreakLength  int     `json:"streakLength"`
	StreakType    string  `json:"streakType"` // "WIN", "LOSS", "TIE"
}

type TeamRoster struct {
	TeamID int    `json:"id"`
	Roster Roster `json:"roster"`
}

type Roster struct {
	AppliedStatTotal float64       `json:"appliedStatTotal"` // fantasy points for the requested period
	Entries          []RosterEntry `json:"entries"`
}

type RosterEntry struct {
	PlayerID        int        `json:"playerId"`
	LineupSlotID    int        `json:"lineupSlotId"` // key into LineupSlots
	AcquisitionType string     `json:"acquisitionType"`
	PlayerPoolEntry PoolPlayer `json:"playerPoolEntry"`
}

// PoolPlayer is a player as the league sees them: rostered, free agent, or on waivers.
type PoolPlayer struct {
	ID               int     `json:"id"`
	OnTeamID         int     `json:"onTeamId"` // 0 when not rostered
	Status           string  `json:"status"`   // "ONTEAM", "FREEAGENT", "WAIVERS"
	AppliedStatTotal float64 `json:"appliedStatTotal"`
	// LineupLocked is true once his game today has started: his lineup
	// slot can't change until tomorrow. Only roster entries carry it.
	LineupLocked bool   `json:"lineupLocked"`
	Player       Player `json:"player"`
}

type Player struct {
	ID                int         `json:"id"`
	FullName          string      `json:"fullName"`
	DefaultPositionID int         `json:"defaultPositionId"` // key into Positions
	EligibleSlots     []int       `json:"eligibleSlots"`     // keys into LineupSlots
	ProTeamID         int         `json:"proTeamId"`         // key into ProTeams
	InjuryStatus      string      `json:"injuryStatus"`      // key into InjuryStatuses
	Injured           bool        `json:"injured"`
	Ownership         Ownership   `json:"ownership"`
	Stats             []StatSplit `json:"stats"`
}

// Average is the player's fantasy points per game in the split with this
// id, such as SplitID(SplitLast7, 2027). ok is false when he has no such
// split or played no games in it: ESPN sends a window with no games as a
// split with no stats and no average.
func (p Player) Average(splitID string) (avg float64, ok bool) {
	for _, s := range p.Stats {
		if s.ID == splitID {
			return s.AppliedAverage, len(s.Stats) > 0
		}
	}
	return 0, false
}

// GamePoints is the player's fantasy points in his game on this scoring
// period (day). ok is false when he has no game that day, or it has not
// started: ESPN adds the split at tip-off, and it keeps sending his latest
// game, so a split from another day means no game today. A player who is
// OUT still gets a 0-point split for his team's game.
func (p Player) GamePoints(scoringPeriod int) (pts float64, ok bool) {
	for _, s := range p.Stats {
		if strings.HasPrefix(s.ID, SplitGame) && s.ScoringPeriodID == scoringPeriod {
			return s.AppliedTotal, true
		}
	}
	return 0, false
}

// InjuryLabel is the short label for his injury status, "" when healthy.
func (p Player) InjuryLabel() string {
	if label, ok := InjuryStatuses[p.InjuryStatus]; ok {
		return label
	}
	return p.InjuryStatus
}

type Ownership struct {
	PercentOwned   float64 `json:"percentOwned"`
	PercentStarted float64 `json:"percentStarted"`
	PercentChange  float64 `json:"percentChange"` // recent change in PercentOwned, in percentage points
}

// StatSplit is one slice of a player's stats. ID encodes the slice: two
// digits from StatSplits ("00" season totals, "10" projections, "05" one
// game) followed by the season, or by a game id for "05".
type StatSplit struct {
	ID              string   `json:"id"`
	SeasonID        int      `json:"seasonId"`
	ScoringPeriodID int      `json:"scoringPeriodId"` // the day, for single-game splits; else 0
	StatSourceID    int      `json:"statSourceId"`    // 0 actual, 1 projected
	StatSplitTypeID int      `json:"statSplitTypeId"` // 0 season, 1 last 7, 2 last 15, 3 last 30, 5 game
	AppliedTotal    float64  `json:"appliedTotal"`    // fantasy points
	AppliedAverage  float64  `json:"appliedAverage"`  // fantasy points per game
	Stats           StatLine `json:"stats"`
	AverageStats    StatLine `json:"averageStats"`
}

// StatLine maps StatNames ids to values. ESPN sends a ratio stat whose
// denominator is zero (A/TO with no turnovers) as the string "Infinity";
// it decodes as +Inf.
type StatLine map[int]float64

// MarshalJSON writes +Inf back as a string, as ESPN sends it, because JSON
// numbers cannot hold it.
func (s StatLine) MarshalJSON() ([]byte, error) {
	if s == nil {
		return []byte("null"), nil
	}
	out := make(map[int]any, len(s))
	for id, f := range s {
		if math.IsInf(f, 0) || math.IsNaN(f) {
			out[id] = strconv.FormatFloat(f, 'g', -1, 64)
		} else {
			out[id] = f
		}
	}
	return json.Marshal(out)
}

func (s *StatLine) UnmarshalJSON(data []byte) error {
	if string(data) == "null" {
		return nil
	}
	var raw map[int]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	*s = make(StatLine, len(raw))
	for id, v := range raw {
		var f float64
		if err := json.Unmarshal(v, &f); err != nil {
			var text string
			if json.Unmarshal(v, &text) != nil {
				return fmt.Errorf("stat %d: %s is neither a number nor a string", id, v)
			}
			if f, err = strconv.ParseFloat(text, 64); err != nil {
				return fmt.Errorf("stat %d: %w", id, err)
			}
		}
		(*s)[id] = f
	}
	return nil
}

type Matchup struct {
	ID              int          `json:"id"`
	MatchupPeriodID int          `json:"matchupPeriodId"`
	Winner          string       `json:"winner"` // "HOME", "AWAY", "TIE", "UNDECIDED"
	Home            MatchupSide  `json:"home"`
	Away            *MatchupSide `json:"away"` // nil on a bye
}

type MatchupSide struct {
	TeamID int `json:"teamId"`
	// TotalPoints is the settled score; TotalPointsLive adds games in progress.
	TotalPoints     float64 `json:"totalPoints"`
	TotalPointsLive float64 `json:"totalPointsLive"`
	// PointsByScoringPeriod maps each day of the matchup to that day's points.
	PointsByScoringPeriod map[int]float64 `json:"pointsByScoringPeriod"`
	// RosterForMatchupPeriod has each player's points for the whole matchup;
	// RosterForCurrentScoringPeriod has the lineup and points for the
	// requested day only.
	RosterForMatchupPeriod        Roster `json:"rosterForMatchupPeriod"`
	RosterForCurrentScoringPeriod Roster `json:"rosterForCurrentScoringPeriod"`
}

// Activity is one league transaction (an add, drop, or trade).
type Activity struct {
	ID       string            `json:"id"`
	Date     int64             `json:"date"` // Unix milliseconds
	Messages []ActivityMessage `json:"messages"`
}

// ActivityMessage is one leg of an Activity. Which of From/To/For holds the
// team id depends on MessageTypeID; TeamID reads the right one.
type ActivityMessage struct {
	MessageTypeID int `json:"messageTypeId"` // key into ActivityTypes
	TargetID      int `json:"targetId"`      // player id
	From          int `json:"from"`
	To            int `json:"to"`
	For           int `json:"for"`
}

// TeamID is the team that made this leg: the team giving the player up in a
// trade, the team dropping him for type 239, and otherwise the team he moved to.
func (m ActivityMessage) TeamID() int {
	switch m.MessageTypeID {
	case 244:
		return m.From
	case 239:
		return m.For
	}
	return m.To
}

// Eastern is ESPN's time zone: a scoring period is one day in it.
var Eastern = mustLoadLocation("America/New_York")

func mustLoadLocation(name string) *time.Location {
	loc, err := time.LoadLocation(name)
	if err != nil {
		panic(err)
	}
	return loc
}

// ProSchedule is the NBA season's schedule in scoring periods (days).
type ProSchedule struct {
	Day1 time.Time     // the date of scoring period 1, midnight Eastern
	Days map[int][]int // the days each pro team plays on, in order
}

// Date is the calendar date of a scoring period (day), midnight Eastern.
func (s ProSchedule) Date(day int) time.Time {
	return s.Day1.In(Eastern).AddDate(0, 0, day-1)
}

// WeekEnd is the last day of a schedule week: a Sunday, the first one on
// or after day 1 for week 1, and seven days later for each week after.
func (s ProSchedule) WeekEnd(week int) int {
	firstSunday := 1 + (7-int(s.Day1.In(Eastern).Weekday()))%7
	return firstSunday + 7*(week-1)
}

// Games counts the days from first through last that a pro team plays on.
func (s ProSchedule) Games(proTeamID, first, last int) int {
	n := 0
	for _, d := range s.Days[proTeamID] {
		if d >= first && d <= last {
			n++
		}
	}
	return n
}
