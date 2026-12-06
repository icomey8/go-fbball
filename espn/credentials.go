package espn

import (
	"fmt"
	"strconv"

	"github.com/zalando/go-keyring"
)

// KeychainService is the macOS Keychain service name the credentials live under.
const KeychainService = "fbball_tui"

// Credentials are the ESPN login cookies plus the league they unlock.
type Credentials struct {
	EspnS2   string
	SWID     string
	LeagueID int
}

// LoadCredentials reads the espn_s2, swid and league_id entries from the Keychain.
func LoadCredentials() (Credentials, error) {
	read := func(account string) (string, error) {
		v, err := keyring.Get(KeychainService, account)
		if err != nil {
			return "", fmt.Errorf("keychain %s/%s: %w", KeychainService, account, err)
		}
		return v, nil
	}

	s2, err := read("espn_s2")
	if err != nil {
		return Credentials{}, err
	}
	swid, err := read("swid")
	if err != nil {
		return Credentials{}, err
	}
	rawID, err := read("league_id")
	if err != nil {
		return Credentials{}, err
	}
	leagueID, err := strconv.Atoi(rawID)
	if err != nil {
		return Credentials{}, fmt.Errorf("keychain league_id %q is not a number: %w", rawID, err)
	}
	return Credentials{EspnS2: s2, SWID: swid, LeagueID: leagueID}, nil
}
