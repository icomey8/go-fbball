package espn

import "strconv"

// LineupSlots names a RosterEntry.LineupSlotID or a Player.EligibleSlots entry.
var LineupSlots = map[int]string{
	0: "PG", 1: "SG", 2: "SF", 3: "PF", 4: "C",
	5: "G", 6: "F", 7: "SG/SF", 8: "G/F", 9: "PF/C", 10: "F/C",
	11: "UT", 12: "BE", 13: "IR", 14: "", 15: "Rookie",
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
)

// SplitID is the StatSplit.ID of a season-long split, such as
// SplitID(SplitSeasonTotal, 2027) == "002027".
func SplitID(prefix string, season int) string {
	return prefix + strconv.Itoa(season)
}

// StatSplits names the two-digit prefix of a StatSplit.ID
// (StatSourceID then StatSplitTypeID).
var StatSplits = map[string]string{
	SplitSeasonTotal:      "total",
	SplitSeasonProjection: "projected",
	"01":                  "last_7",
	"02":                  "last_15",
	"03":                  "last_30",
	"05":                  "game",
}

// InjuryStatuses gives a short label for a Player.InjuryStatus. Roster
// entries also carry "NORMAL", which means healthy.
var InjuryStatuses = map[string]string{
	"ACTIVE":     "",
	"NORMAL":     "",
	"DAY_TO_DAY": "DTD",
	"OUT":        "O",
	"SUSPENSION": "SUSP",
}

// ActivityTypes names an ActivityMessage.MessageTypeID. For "TRADED" the
// team is From; for 239 "DROPPED" it is For; for "MOVED" From and To are
// lineup slot ids; otherwise the team is To.
var ActivityTypes = map[int]string{
	178: "FA ADDED",
	180: "WAIVER ADDED",
	179: "DROPPED",
	181: "DROPPED",
	188: "MOVED",
	239: "DROPPED",
	244: "TRADED",
}
