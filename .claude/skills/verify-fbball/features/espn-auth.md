# ESPN auth

The app reads the user's `espn_s2` and `SWID` cookies and league id from the macOS Keychain. ESPN accepts them until `espn_s2` expires, then answers HTTP 401 (or 403), which the client returns as `espn.ErrUnauthorized`.

## Sub-features

- `auth-keychain` loads the three Keychain entries.
- `auth-live` gets HTTP 200 JSON for the league with the stored cookies.
- `auth-expired` gets HTTP 401 with `AUTH_LEAGUE_NOT_VISIBLE` for bad cookies.

## How to get to it (user POV)

- Store credentials with `security add-generic-password -U -s fbball_tui -a <account> -w` for each of `espn_s2`, `swid`, and `league_id`. It prompts for the value.
- Any client call or `fetchfixtures` run uses them.

## Driving it with the verify-fbball scripts

Preconditions:

- None. This feature is how the other preconditions get checked.

- **Keychain and live check.** Run `.claude/skills/verify-fbball/scripts/doctor.sh`. It prints `ok` for each Keychain entry and ends with `ok    ESPN auth: HTTP 200, ...`.
- **Expired cookie contract.** Send a request with fake cookies. Run `printf 'cookie = "espn_s2=expired; SWID={00000000-0000-0000-0000-000000000000}"\n' | curl -s -K - -w '\n%{http_code}\n' "https://lm-api-reads.fantasy.espn.com/apis/v3/games/fba/seasons/2027/segments/0/leagues/$(security find-generic-password -s fbball_tui -a league_id -w)?view=mStatus"`. The output ends with `401`, and the body contains `AUTH_LEAGUE_NOT_VISIBLE`. The client maps this response to `ErrUnauthorized`, and `TestErrors` in `espn/client_test.go` covers that mapping.
- **Proof.** Save the doctor output and the curl output into the run's evidence directory.

## Gotchas

- Never swap the real Keychain values for bad ones to test expiry. Use the fake-cookie curl above.
- ESPN's login needs a captcha, so an agent cannot refresh an expired cookie. Ask the user.
- A wrong league id also returns an error, so a failure does not always mean the cookie expired. Check the league id first.
