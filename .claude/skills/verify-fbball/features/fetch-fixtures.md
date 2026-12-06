# Fetch fixtures

`fetchfixtures` calls every ESPN client endpoint against the user's live league and saves each JSON response, so the user can see current league data and the tests can decode real responses.

## Sub-features

- `fetch-all` saves all eight responses: league, standings, rosters, scoreboard, box_scores, free_agents, player_info, recent_activity.
- `fetch-valid` makes every saved file non-empty, valid JSON.
- `fetch-one-request` fails the run if any save follows other than exactly one HTTP request.
- `fetch-season` reads the season from `-season`.

## How to get to it (user POV)

- Run `go run ./cmd/fetchfixtures` to write into `testdata/fixtures/`.
- Run `go run ./cmd/fetchfixtures -out <dir> -season <year>` to write somewhere else.

## Driving it with the verify-fbball scripts

Preconditions:

- `doctor.sh` exits 0.

- **Fetch.** Run `.claude/skills/verify-fbball/scripts/fetch.sh`. The transcript shows eight `wrote ... (<n> bytes)` lines and `exit code: 0`.
- **Validate.** Read `summary.txt` in the printed evidence directory. Eight `ok` lines. The summary reads `10 teams, scoring H2H_POINTS`, with a current matchup period and day.
- **Failure path.** Run `SEASON=1999 .claude/skills/verify-fbball/scripts/fetch.sh`. It exits 1 and `summary.txt` has FAIL lines, because ESPN answers 404 for a season the league did not play. Delete that run's evidence directory afterward.
- **Proof.** Keep the evidence directory and quote its `summary.txt`.

## Gotchas

- `rosters.json` and `scoreboard.json` are 4 to 5 MB each. A run takes a few seconds.
- The day and matchup period change daily. Assert that they are present and match the doctor's line from the same minute, not fixed numbers.
- The free agent count is whatever `cmd/fetchfixtures` asks for, currently 25.
- `fetchfixtures` defaults to `-season 2027`. After October 2027 it needs `-season 2028`. The scripts compute the season themselves.
