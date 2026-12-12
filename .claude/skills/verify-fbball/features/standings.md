# Standings

`go run .` opens the standings page. It shows "Loading standings..." while it fetches, then one row per team sorted by playoff seed with record, games back, points for, points against, and streak. A `>` marks the user's own team. If the fetch fails, the page shows the error instead. `q`, `esc`, or `ctrl+c` quits.

## Sub-features

- `standings-loading` shows `Loading standings...` before the data arrives.
- `standings-table` lists all 10 teams in seed order under a column-padded header with `Seed`, `Team`, `W-L-T`, `GB`, `PF`, `PA`, and `Streak`.
- `standings-mine` puts `>` at the start of exactly one row, the team whose owners include the Keychain `swid`. In this league that is team id 4.
- `standings-error` shows `Could not load standings:` and the error when ESPN refuses the request.
- `standings-quit` exits with code 0 on `q`, `esc`, and `ctrl+c`.

## How to get to it (user POV)

- Run `go run .` from the repository root. Standings is the first and only page.

## Driving it with the verify-fbball scripts

Preconditions:

- `doctor.sh` exits 0.

- **Load and read.** Start the TUI and wait for the table. Run `.claude/skills/verify-fbball/scripts/tui.sh`. `steps.txt` shows `ok` for `wait=Loading`, `wait=Streak`, `snap=standings`, `key=q`, and `exit=0`.
- **Check the table.** Read `standings.txt` in the printed evidence directory. It has the header, 10 rows with seeds 1 to 10 in order, and `q quit`. Run `grep -c '^>' <evidence>/standings.txt`, which prints `1`. That row's record matches team id 4 in `fixtures/standings.json` of a `fetch.sh` run from the same minute.
- **Other quit keys.** Run `tui.sh wait=Streak key=esc exit=0` and `tui.sh wait=Streak key=ctrl+c exit=0`. Each exits 0.
- **Error screen.** Ask for a season the league did not play. Run `SEASON=1999 .claude/skills/verify-fbball/scripts/tui.sh 'wait=Could not load standings' snap=error key=q exit=0`. `error.txt` shows `Could not load standings:` followed by `HTTP 404`, and `q` still quits with code 0.
- **Proof.** Keep the evidence directories and quote `standings.txt` and `error.txt`.

## Gotchas

- The loading screen lasts only as long as the ESPN call, often under a second. `wait=Loading` proves it appeared. A `snap` taken after it usually catches the loaded table instead.
- Team names belong to other league members. Never paste `standings.txt` into a PR or anywhere public.
- The app does not truncate long lines. The terminal clips the 404 error at the window width, so `error.txt` ends mid-message at 100 columns.
- Records and streaks change daily. Assert order, row count, and the single `>` row, not fixed numbers.
- An expired cookie shows the error screen with `not authorized`. Run the doctor before reading that as a TUI bug.
