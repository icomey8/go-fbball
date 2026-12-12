#!/usr/bin/env bash
# Read-only health check: Go toolchain, Keychain credentials, and a live ESPN auth probe.
set -uo pipefail
cd "$(git -C "$(dirname "$0")" rev-parse --show-toplevel)"

fail=0
ok()  { printf 'ok    %s\n' "$1"; }
bad() { printf 'FAIL  %s\n' "$1"; fail=1; }

go version >/dev/null 2>&1 && ok "go: $(go version | awk '{print $3}')" || bad "go not on PATH"
ok "repo: $(git rev-parse --short HEAD)$(git diff --quiet || echo ' (dirty)')"

for acct in espn_s2 swid league_id; do
  security find-generic-password -s fbball_tui -a "$acct" >/dev/null 2>&1 \
    && ok "keychain fbball_tui/$acct present" || bad "keychain fbball_tui/$acct missing (security add-generic-password -U -s fbball_tui -a $acct -w)"
done
[ "$fail" = 0 ] || exit 1

league=$(security find-generic-password -s fbball_tui -a league_id -w)
[[ "$league" =~ ^[0-9]+$ ]] && ok "league_id is numeric" || { bad "league_id is not a number"; exit 1; }

season=${SEASON:-$(( $(date +%m) >= 10 ? $(date +%Y) + 1 : $(date +%Y) ))}
url="https://lm-api-reads.fantasy.espn.com/apis/v3/games/fba/seasons/$season/segments/0/leagues/$league?view=mStatus&view=mTeam"
body=$(mktemp)
# Cookies go through stdin (-K -) so they never appear in the process list.
code=$(printf 'cookie = "espn_s2=%s; SWID=%s"\n' \
    "$(security find-generic-password -s fbball_tui -a espn_s2 -w)" \
    "$(security find-generic-password -s fbball_tui -a swid -w)" \
  | curl -s -K - -o "$body" -w '%{http_code}' "$url")

case "$code" in
  200) jq -e . "$body" >/dev/null 2>&1 \
         && ok "ESPN auth: HTTP 200, season $season, matchup period $(jq .status.currentMatchupPeriod "$body"), day $(jq .scoringPeriodId "$body"), $(jq '.teams | length' "$body") teams" \
         || bad "ESPN returned 200 but the body is not JSON" ;;
  401|403) bad "ESPN auth: HTTP $code, cookies expired or wrong league. Check league_id, then refresh espn_s2 with: security add-generic-password -U -s fbball_tui -a espn_s2 -w" ;;
  *) bad "ESPN: HTTP $code: $(head -c 200 "$body")" ;;
esac
rm -f "$body"
exit "$fail"
