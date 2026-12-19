package espn

import "strconv"

const (
	SlotBench = 12
	SlotIR    = 13
)

// LineupSlots names a RosterEntry.LineupSlotID or a Player.EligibleSlots entry.
var LineupSlots = map[int]string{
	0: "PG", 1: "SG", 2: "SF", 3: "PF", 4: "C",
	5: "G", 6: "F", 7: "SG/SF", 8: "G/F", 9: "PF/C", 10: "F/C",
	11: "UT", SlotBench: "BE", SlotIR: "IR", 14: "", 15: "Rookie",
}

// Positions names a Player.DefaultPositionID. It is LineupSlots shifted by
// one: ESPN numbers default positions from 1.
var Positions = map[int]string{
	1: "PG", 2: "SG", 3: "SF", 4: "PF", 5: "C",
}

// ProTeams gives the NBA team abbreviation for a Player.ProTeamID.
var ProTeams = map[int]string{
	0: "FA", 1: "ATL", 2: "BOS", 3: "NOP", 4: "CHI", 5: "CLE", 6: "DAL",
	7: "DEN", 8: "DET", 9: "GSW", 10: "HOU", 11: "IND", 12: "LAC",
	13: "LAL", 14: "MIA", 15: "MIL", 16: "MIN", 17: "BKN", 18: "NYK",
	19: "ORL", 20: "PHL", 21: "PHO", 22: "POR", 23: "SAC", 24: "SAS",
	25: "OKC", 26: "UTA", 27: "WAS", 28: "TOR", 29: "MEM", 30: "CHA",
}

// StatNames names the keys of StatSplit.Stats and ScoringItem.StatID.
var StatNames = map[int]string{
	0: "PTS", 1: "BLK", 2: "STL", 3: "AST", 4: "OREB", 5: "DREB", 6: "REB",
	7: "EJ", 8: "FF", 9: "PF", 10: "TF", 11: "TO", 12: "DQ",
	13: "FGM", 14: "FGA", 15: "FTM", 16: "FTA", 17: "3PM", 18: "3PA",
	19: "FG%", 20: "FT%", 21: "3PT%", 22: "AFG%", 23: "FGMI", 24: "FTMI", 25: "3PMI",
	26: "APG", 27: "BPG", 28: "MPG", 29: "PPG", 30: "RPG", 31: "SPG", 32: "TOPG",
	33: "3PG", 34: "PPM", 35: "A/TO", 36: "STR", 37: "DD", 38: "TD", 39: "QD",
	40: "MIN", 41: "GS", 42: "GP", 43: "TW", 44: "FTR", 45: "45",
}

const (
	SplitSeasonTotal      = "00"
	SplitSeasonProjection = "10"
	SplitLast7            = "01"
	SplitLast15           = "02"
	SplitLast30           = "03"
	SplitGame             = "05"
)

// SplitID is the StatSplit.ID of a season or last-N-days split, such as
// SplitID(SplitSeasonTotal, 2027) == "002027". A SplitGame id ends in a game
// id instead of the season.
func SplitID(prefix string, season int) string {
	return prefix + strconv.Itoa(season)
}

// StatSplits names the two-digit prefix of a StatSplit.ID
// (StatSourceID then StatSplitTypeID).
var StatSplits = map[string]string{
	SplitSeasonTotal:      "total",
	SplitSeasonProjection: "projected",
	SplitLast7:            "last_7",
	SplitLast15:           "last_15",
	SplitLast30:           "last_30",
	SplitGame:             "game",
}

const InjuryOut = "OUT"

// InjuryStatuses gives a short label for a Player.InjuryStatus. Roster
// entries also carry "NORMAL", which means healthy.
var InjuryStatuses = map[string]string{
	"ACTIVE":     "",
	"NORMAL":     "",
	"DAY_TO_DAY": "DTD",
	InjuryOut:    "OUT",
	"SUSPENSION": "SUSP",
}

// ActivityTypes names an ActivityMessage.MessageTypeID, and its keys are the
// message types RecentActivity asks for. ActivityMessage.TeamID says which
// field holds the team.
var ActivityTypes = map[int]string{
	178: "ADDED", // from free agents
	180: "ADDED", // from waivers
	179: "DROPPED",
	181: "DROPPED",
	239: "DROPPED",
	244: "TRADED",
}
