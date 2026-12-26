# espn

A Go client for the ESPN fantasy basketball API. It reads one league, and it makes one kind of change: `MoveLineup` moves players between lineup slots on the user's own team.

## Credentials

`LoadCredentials` reads `espn_s2`, `swid`, and `league_id` from the Keychain service `fbball_tui`, the project's old name. The setup steps are in the [top-level README](../README.md).

ESPN answers an expired or missing cookie with HTTP 401 or 403. The client returns `ErrUnauthorized` for both.

## Lineup moves

`MoveLineup` posts one transaction to `lm-api-writes.fantasy.espn.com` with the same cookies as the reads. It sends every move at once, so a swap is two moves, one for each player. ESPN accepts it only for the league's current scoring period.

When ESPN refuses a request, its body carries a reason, such as `Jusuf Nurkic is not eligible for the PG slot.` The client returns an error whose text is that reason, so the app can show it as it is.

## Fixtures and tests

The tests decode saved ESPN responses and make no network requests. Save fresh responses from your live league before you run them. Run these commands from the repository root:

```sh
go run ./cmd/fetchfixtures          # writes testdata/fixtures/*.json
go vet ./... && go test ./...
```

Git ignores `testdata/fixtures/` because the files hold the names of other league members. When the folder is missing, the fixture tests skip.
