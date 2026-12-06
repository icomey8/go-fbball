# fbball_tui

A terminal viewer for an ESPN fantasy basketball league.

## ESPN credentials

The ESPN API needs two cookies from a logged-in browser session, `espn_s2`
and `SWID`, plus your league id. Find the cookies in your browser's dev tools
(Application > Cookies > espn.com) and the league id in the league URL
(`leagueId=...`). Store all three in the macOS Keychain:

```sh
security add-generic-password -U -s fbball_tui -a espn_s2 -w 'AEB...your espn_s2...'
security add-generic-password -U -s fbball_tui -a swid -w '{XXXXXXXX-XXXX-XXXX-XXXX-XXXXXXXXXXXX}'
security add-generic-password -U -s fbball_tui -a league_id -w '12345678'
```

`-U` updates an existing entry, so rerun the `espn_s2` line when the cookie
expires. An expired cookie shows up as `espn.ErrUnauthorized`.

## Fixtures and tests

The tests in `espn/` decode saved ESPN responses and never touch the
network. Save fresh responses from your live league first:

```sh
go run ./cmd/fetchfixtures          # writes testdata/fixtures/*.json
go vet ./... && go test ./...
```

`testdata/fixtures/` is git-ignored because it holds other league members'
names. Without it, the fixture tests skip.
