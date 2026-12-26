package espn

import (
	"errors"
	"fmt"
	"strconv"
	"sync"

	"github.com/zalando/go-keyring"
)

// KeychainService keeps the app's old name, so credentials saved before the
// rename to postup still load.
const KeychainService = "fbball_tui"

type Credentials struct {
	EspnS2   string
	SWID     string
	LeagueID int
}

// LoadCredentials reads the espn_s2, swid and league_id entries from the
// Keychain. Each read runs /usr/bin/security, so the three run in parallel.
func LoadCredentials() (Credentials, error) {
	accounts := []string{"espn_s2", "swid", "league_id"}
	values := make([]string, len(accounts))
	errs := make([]error, len(accounts))
	var wg sync.WaitGroup
	for i, account := range accounts {
		wg.Go(func() {
			v, err := keyring.Get(KeychainService, account)
			if err != nil {
				err = fmt.Errorf("keychain %s/%s: %w", KeychainService, account, err)
			}
			values[i], errs[i] = v, err
		})
	}
	wg.Wait()
	if err := errors.Join(errs...); err != nil {
		return Credentials{}, err
	}

	s2, swid, rawID := values[0], values[1], values[2]
	leagueID, err := strconv.Atoi(rawID)
	if err != nil {
		return Credentials{}, fmt.Errorf("keychain league_id %q is not a number: %w", rawID, err)
	}
	return Credentials{EspnS2: s2, SWID: swid, LeagueID: leagueID}, nil
}
