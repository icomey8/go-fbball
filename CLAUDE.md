# postup

- Check with `go vet ./... && go test ./...`. A Stop hook runs this too.
- Many tests read `testdata/fixtures/`, which is gitignored because the raw ESPN responses hold other league members' names. Without fixtures those tests skip instead of failing, so a green run can still miss things. Regenerate the fixtures with `go run ./cmd/fetchfixtures`, which needs live ESPN credentials.
- ESPN cookies (`espn_s2`, `swid`) and `league_id` live in the macOS Keychain under service `fbball_tui`, the project's old name. Never print them or write them to files: they are the user's ESPN login.
- The season id is the year the NBA season ends (2026-27 is `2027`).
- Lineup moves write to the user's real league. For a live test, use `FUTURE_ROSTER` for a later day, move only unlocked players, and restore the exact lineup afterwards.
- To prove a change on live data or in the real TUI, use the `verify-fbball` skill.
- The user is new to TUIs, so keep the code beginner-readable.
