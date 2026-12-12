# fbball_tui verification map

This directory is the maintained source for verifying fbball_tui's user-facing behavior. Read this index first, then use the matching feature file as the recipe.

## Baseline preconditions

- Run commands from the repository root.
- `.claude/skills/verify-fbball/scripts/doctor.sh` exits 0.
- The league is the user's own league, read through their Keychain cookies. Nothing here writes to ESPN.

## Driving conventions

- Use the helper scripts. Run raw `curl` only for steps a feature file spells out, and always pass cookies through stdin with `-K -`.
- Read-only. No step changes ESPN state, the Keychain, or `testdata/fixtures/`.
- Treat commands as literal.

## Proof and skip reporting

- CLI proof includes the command, its output, its exit code, and the saved files.
- TUI proof includes `steps.txt` and the `snap` screens from `tui.sh`.
- Record the feature ID and evidence directory with every claim.
- If the doctor fails on auth, report the feature as blocked on expired cookies. Do not report it as verified through fixtures.

## Feature entry contract

Each feature file starts with an H1 and one paragraph on the user-visible behavior, then four H2s in this order: `Sub-features`, `How to get to it (user POV)`, `Driving it with the verify-fbball scripts`, `Gotchas`.

## Features

- [Standings](./standings.md) covers the TUI's first page: loading, the seeded table with the user's row marked, the error screen, and the quit keys.
- [Fetch fixtures](./fetch-fixtures.md) covers saving every live ESPN response and validating it.
- [ESPN auth](./espn-auth.md) covers Keychain credentials, a live auth check, and ESPN's expired-cookie response.
- [Offline tests](./offline-tests.md) covers decoding the saved responses without network access.
