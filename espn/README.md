# espn

A read-only Go client for the ESPN fantasy basketball API.

## Credentials

`LoadCredentials` reads `espn_s2`, `swid`, and `league_id` from the Keychain service `fbball_tui`. The setup steps are in the [top-level README](../README.md).

ESPN answers an expired or missing cookie with HTTP 401 or 403. The client returns `ErrUnauthorized` for both.

## Fixtures and tests

The tests decode saved ESPN responses and make no network requests. Save fresh responses from your live league before you run them. Run these commands from the repository root:

```sh
go run ./cmd/fetchfixtures          # writes testdata/fixtures/*.json
go vet ./... && go test ./...
```

Git ignores `testdata/fixtures/` because the files hold the names of other league members. When the folder is missing, the fixture tests skip.
