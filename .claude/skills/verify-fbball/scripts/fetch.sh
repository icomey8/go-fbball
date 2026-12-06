#!/usr/bin/env bash
# Build fetchfixtures, run it against the live league into a fresh evidence
# directory, validate every file, and remove the build dir. Evidence is kept.
set -uo pipefail
repo="$(git -C "$(dirname "$0")" rev-parse --show-toplevel)"
cd "$repo"

run_id=$(date +%Y%m%d-%H%M%S)
evidence="$repo/verify-evidence/fetchfixtures-$run_id"
build=$(mktemp -d)
trap 'rm -rf "$build"' EXIT
mkdir -p "$evidence"
season=${SEASON:-$(( $(date +%m) >= 10 ? $(date +%Y) + 1 : $(date +%Y) ))}

go build -o "$build/fetchfixtures" ./cmd/fetchfixtures || { echo "FAIL build"; exit 1; }

{
  echo "\$ fetchfixtures -season $season -out $evidence/fixtures"
  "$build/fetchfixtures" -season "$season" -out "$evidence/fixtures" 2>&1
  echo "exit code: $?"
} | tee "$evidence/transcript.txt"

fail=0
{
  echo "run $run_id, commit $(git rev-parse --short HEAD), season $season"
  for f in league standings rosters scoreboard box_scores free_agents player_info recent_activity; do
    p="$evidence/fixtures/$f.json"
    if [ -s "$p" ] && jq -e . "$p" >/dev/null 2>&1; then
      printf 'ok    %-16s %10d bytes\n' "$f" "$(wc -c <"$p")"
    else
      printf 'FAIL  %-16s missing or not JSON\n' "$f"; fail=1
    fi
  done
  if [ "$fail" = 0 ]; then
    l="$evidence/fixtures/league.json"
    echo "league: $(jq '.teams|length' "$l") teams, scoring $(jq -r .settings.scoringSettings.scoringType "$l"), matchup period $(jq .status.currentMatchupPeriod "$l"), day $(jq .scoringPeriodId "$l")"
    echo "rosters: $(jq '[.teams[].roster.entries|length]|add' "$evidence/fixtures/rosters.json") rostered players"
    echo "scoreboard: $(jq '.schedule|length' "$evidence/fixtures/scoreboard.json") matchups this period"
    echo "free agents: $(jq '.players|length' "$evidence/fixtures/free_agents.json")"
  fi
} | tee "$evidence/summary.txt"

grep -q '^exit code: 0$' "$evidence/transcript.txt" || fail=1
grep -q '^FAIL' "$evidence/summary.txt" && fail=1
echo "evidence: $evidence"
exit "$fail"
