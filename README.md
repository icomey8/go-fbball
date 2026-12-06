# fbball_tui

A terminal app for viewing an ESPN fantasy basketball league.

## Setup

The app reads two ESPN cookies, `espn_s2` and `SWID`, and your league id from the macOS Keychain.

1. Log in to espn.com in your browser.
2. Open the browser's developer tools. Go to the Application tab, then Cookies, then espn.com. Copy the values of `espn_s2` and `SWID`.
3. Copy the league id from the `leagueId=` part of your league's URL.
4. Store all three in the Keychain:

```sh
security add-generic-password -U -s fbball_tui -a espn_s2 -w 'AEB...your espn_s2...'
security add-generic-password -U -s fbball_tui -a swid -w '{XXXXXXXX-XXXX-XXXX-XXXX-XXXXXXXXXXXX}'
security add-generic-password -U -s fbball_tui -a league_id -w '12345678'
```

The `-U` flag replaces an existing entry. When the `espn_s2` cookie expires, copy the new value from the browser and rerun the first line.

The ESPN client is in `espn/`. Its tests and saved responses are described in [espn/README.md](espn/README.md).
