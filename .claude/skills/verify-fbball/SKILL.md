---
name: verify-fbball
description: Verify fbball_tui against the user's live ESPN fantasy basketball league. Use to prove a change to the espn/ client or cmd/fetchfixtures works on real ESPN data, to check whether the ESPN cookies are still valid, or before trusting saved fixtures. Covers the fetchfixtures CLI and the ESPN auth check. The Bubble Tea TUI is not built yet.
---

# Verify fbball_tui

fbball_tui is a Go app for viewing one ESPN fantasy basketball league. Today the user-facing parts are the `espn/` read client and the `cmd/fetchfixtures` command, which calls every client endpoint against the live league and saves the JSON responses. There is no TUI yet. When one lands, add its launch and drive steps here with `/maintain-verification-skill`. `tmux` is not installed on this machine, and a TUI drive will need it or another PTY harness.

All commands run from the repository root.

## Launch

Nothing stays running. `fetchfixtures` is a short-lived CLI. `scripts/fetch.sh` builds it into a temporary directory, runs it once, and deletes the build directory on exit.

Credentials come from the macOS Keychain, service `fbball_tui`, accounts `espn_s2`, `swid`, `league_id`. The README's Setup section shows how to store them. Never print, log, or write the cookie values. Pass them to `curl` through stdin with `-K -`, as `scripts/doctor.sh` does.

The season id is the year the NBA season ends. Both scripts compute it from today's date (October or later means next year). Override with `SEASON=2027`.

## Doctor

```sh
.claude/skills/verify-fbball/scripts/doctor.sh
```

Read-only. It checks the Go toolchain, the commit, that all three Keychain entries exist, that `league_id` is numeric, and that ESPN answers HTTP 200 JSON for the league. On success the last line reads `ok    ESPN auth: HTTP 200, season <year>, matchup period <n>, day <n>, 10 teams`. It exits 1 on any failure. An HTTP 401 or 403 means the `espn_s2` cookie expired. Only the user can refresh it, because ESPN's login needs a captcha. Stop and ask them.

Run the doctor first, and again whenever an ESPN call fails.

## Drive

```sh
.claude/skills/verify-fbball/scripts/fetch.sh
```

This is the real user path: the same binary the user runs, against the live league. It writes to a fresh evidence directory and never touches `testdata/fixtures/`, so runs can happen side by side and never overwrite the fixtures the tests use. Feature recipes are in [features/README.md](features/README.md).

To refresh the fixtures the tests read, the user path is `go run ./cmd/fetchfixtures` followed by `go test ./...`.

## Evidence

Each `fetch.sh` run writes `verify-evidence/fetchfixtures-<YYYYMMDD-HHMMSS>/` with:

- `transcript.txt`: the command, its output, and its exit code.
- `fixtures/*.json`: the eight saved responses.
- `summary.txt`: an ok or FAIL line per file with its size, then a summary read from the JSON: team count, scoring type, matchup period, day, rostered players, matchups, free agents.

The script exits 0 only when the command exited 0 and every file is non-empty valid JSON. A green exit alone is not proof. Read `summary.txt` and check that the numbers match the change you made.

Git ignores `verify-evidence/` because the JSON holds the names of other league members. Never commit it, paste it into a PR, or publish it.

Proof standards:

- Drive the real binary against the live league. Unit tests against fixtures are not proof of live behavior.
- For a change to a client method, show the field the change affects in the saved JSON and in the decoded output.
- ESPN can change its responses without notice. When a live run disagrees with the fixtures, trust the live run and refresh the fixtures.

## Cleanup

`fetch.sh` deletes its build directory through an EXIT trap, including on failure. It starts no long-running process. The evidence stays in `verify-evidence/`. Delete old runs by hand when they pile up. Each run is about 12 MB.

## Helpers

- `scripts/doctor.sh`: the read-only health check above. Respects `SEASON`.
- `scripts/fetch.sh`: build, run against the live league, validate, keep the evidence. Respects `SEASON`. Prints the evidence path as its last line.
