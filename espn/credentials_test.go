package espn

import (
	"errors"
	"strings"
	"testing"

	"github.com/zalando/go-keyring"
)

func TestLoadCredentialsNamesEveryMissingEntry(t *testing.T) {
	keyring.MockInit()
	keyring.Set(KeychainService, "swid", "{ME}")

	_, err := LoadCredentials()
	if !errors.Is(err, keyring.ErrNotFound) {
		t.Fatalf("err = %v, want keyring.ErrNotFound", err)
	}
	for _, account := range []string{"espn_s2", "league_id"} {
		if !strings.Contains(err.Error(), KeychainService+"/"+account) {
			t.Errorf("error does not name missing %s:\n%v", account, err)
		}
	}
	if strings.Contains(err.Error(), "/swid") {
		t.Errorf("error names swid, which is present:\n%v", err)
	}
}

func TestLoadCredentials(t *testing.T) {
	keyring.MockInit()
	keyring.Set(KeychainService, "espn_s2", "s2")
	keyring.Set(KeychainService, "swid", "{ME}")
	keyring.Set(KeychainService, "league_id", "123")

	got, err := LoadCredentials()
	if err != nil {
		t.Fatal(err)
	}
	if want := (Credentials{EspnS2: "s2", SWID: "{ME}", LeagueID: 123}); got != want {
		t.Errorf("got %+v, want %+v", got, want)
	}
}
