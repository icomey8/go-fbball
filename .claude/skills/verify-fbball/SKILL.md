---
name: verify-fbball
description: Verify fbball_tui against the user's live ESPN fantasy basketball league. Use to prove a change to the espn/ client or cmd/fetchfixtures works on real ESPN data, to check whether the ESPN cookies are still valid, or before trusting saved fixtures. Also use to prove a change to the Bubble Tea TUI (the standings page) by driving the real binary in a pseudo-terminal and saving its screens. Covers the TUI, the fetchfixtures CLI, and the ESPN auth check.
---

# Verify fbball_tui

fbball_tui is a Go app for viewing one ESPN fantasy basketball league. The user-facing parts are the TUI (`go run .`, which opens the standings page), the `espn/` read client, and the `cmd/fetchfixtures` command, which calls every client endpoint against the live league and saves the JSON responses. `tmux` is not installed on this machine. The TUI is driven by `scripts/tuidrive`, a small Go program that runs it in a pseudo-terminal and renders the output with Charm's `x/vt` emulator.

All commands run from the repository root.

## Launch

Nothing stays running. `fetchfixtures` is a short-lived CLI, and the TUI runs only for one drive. `scripts/fetch.sh` and `scripts/tui.sh` each build into a temporary directory, run once, and delete the build directory on exit. Every `tui.sh` run starts its own TUI in its own pseudo-terminal, so runs can happen side by side.

Credentials come from the macOS Keychain, service `fbball_tui`, accounts `espn_s2`, `swid`, `league_id`. The user stores them with `security add-generic-password -U -s fbball_tui -a <account> -w`, which prompts for the value. `swid` keeps its `{...}` braces, `league_id` is digits only, and `-U` replaces an existing entry, so the same command refreshes an expired `espn_s2`. Never print, log, or write the cookie values. Pass them to `curl` through stdin with `-K -`, as `scripts/doctor.sh` does.

The season id is the year the NBA season ends. All three scripts compute it from today's date (October or later means next year). Override with `SEASON=2027`.

## Doctor

```sh
.claude/skills/verify-fbball/scripts/doctor.sh
```

Read-only. It checks the Go toolchain, the commit, that all three Keychain entries exist, that `league_id` is numeric, and that ESPN answers HTTP 200 JSON for the league. On success the last line reads `ok    ESPN auth: HTTP 200, season <year>, matchup period <n>, day <n>, <n> teams`. It exits 1 on any failure. An HTTP 401 or 403 means the cookies expired or the league id is wrong. Check that `league_id` matches the league's URL first. Otherwise the `espn_s2` cookie expired, and only the user can refresh it, because ESPN's login needs a captcha. Stop and ask them.

Run the doctor first, and again whenever an ESPN call fails.

## Drive

```sh
.claude/skills/verify-fbball/scripts/fetch.sh
```

This is the real user path: the same binary the user runs, against the live league. It writes to a fresh evidence directory and never touches `testdata/fixtures/`, so runs can happen side by side and never overwrite the fixtures the tests use. Feature recipes are in [features/README.md](features/README.md).

### TUI

```sh
.claude/skills/verify-fbball/scripts/tui.sh                      # standings journey
.claude/skills/verify-fbball/scripts/tui.sh STEP...              # custom steps
```

`tui.sh` builds `fbball_tui` from the working tree and runs it at 100x30 against the live league. With no steps it runs `wait=Loading wait=Streak snap=standings key=q exit=0`. Steps run in order and stop at the first failure:

- `wait=TEXT` waits up to 20 s for TEXT on screen.
- `snap=NAME` saves the screen as plain text to `NAME.txt`.
- `key=KEY` presses `q`, `esc`, `ctrl+c`, `enter`, `tab`, `up`, `down`, `left`, `right`, or one character.
- `exit=CODE` waits up to 20 s for the TUI to exit with CODE.

Quote a step that has spaces: `tui.sh 'wait=Could not load standings' snap=error key=q exit=0`. The script exits 0 when every step passed and 1 otherwise.

### fetchfixtures

To refresh the fixtures the tests read, the user path is `go run ./cmd/fetchfixtures` followed by `go test ./...`.

## Evidence

Each `tui.sh` run writes `verify-evidence/tui-<YYYYMMDD-HHMMSS>/` with:

- `steps.txt`: a `start` line with the program and window size, then an `ok` or `FAIL` line per step.
- `<name>.txt`: one plain-text screen per `snap` step.
- `failure-screen.txt`: the screen at the failed step, only when a step failed.

Each `fetch.sh` run writes `verify-evidence/fetchfixtures-<YYYYMMDD-HHMMSS>/` with:

- `transcript.txt`: the command, its output, and its exit code.
- `fixtures/*.json`: the eight saved responses.
- `summary.txt`: a `run`, `commit`, `season` header, then an `ok` line with the size or a `FAIL ... missing or not JSON` line per file, then, only when all eight are ok, a summary read from the JSON: team count, scoring type, matchup period, day, rostered players, matchups, free agents.

The script exits 0 only when the command exited 0 and every file is non-empty valid JSON. A green exit alone is not proof. Read `summary.txt` and check that the numbers match the change you made.

Git ignores `verify-evidence/` because the JSON holds the names of other league members. Never commit it, paste it into a PR, or publish it.

Proof standards:

- Drive the real binary against the live league. For the TUI, that means `tui.sh`, not `go test` on the model.
- For a TUI change, capture the screen before and after the key that changes it. Unit tests against fixtures are not proof of live behavior.
- For a change to a client method, show the field the change affects in the saved JSON and in the decoded output.
- ESPN can change its responses without notice. When a live run disagrees with the fixtures, trust the live run and refresh the fixtures.

## Cleanup

`fetch.sh` and `tui.sh` delete their build directories through an EXIT trap, including on failure. `tuidrive` kills the TUI if it is still running after the last step, so nothing outlives a drive. The evidence stays in `verify-evidence/`. Delete old runs by hand when they pile up. Each `fetch.sh` run is about 12 MB. A `tui.sh` run is a few KB.

## Helpers

- `scripts/doctor.sh`: the read-only health check above. Respects `SEASON`.
- `scripts/fetch.sh`: build, run against the live league, validate, keep the evidence. Respects `SEASON`. Prints the evidence path as its last line.
- `scripts/tui.sh`: build the TUI and `tuidrive`, run the steps, keep the screens. Respects `SEASON`. Prints the evidence path as its last line.
- `scripts/tuidrive/`: the pseudo-terminal driver `tui.sh` calls. It is its own Go module so its dependencies stay out of the app's `go.mod`. Run it directly with `go run . -out DIR -- PROGRAM [ARGS...] -- STEP...` from that directory.
