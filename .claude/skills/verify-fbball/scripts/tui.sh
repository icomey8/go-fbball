#!/usr/bin/env bash
# Build the TUI and the tuidrive harness, run the TUI in a pseudo-terminal
# against the live league, apply the given steps, and keep the screens.
# With no steps it runs the standings journey.
set -uo pipefail
repo="$(git -C "$(dirname "$0")" rev-parse --show-toplevel)"
cd "$repo"

run_id=$(date +%Y%m%d-%H%M%S)
evidence="$repo/verify-evidence/tui-$run_id"
build=$(mktemp -d)
trap 'rm -rf "$build"' EXIT
season=${SEASON:-$(( $(date +%m) >= 10 ? $(date +%Y) + 1 : $(date +%Y) ))}

go build -o "$build/fbball_tui" . || { echo "FAIL build fbball_tui"; exit 1; }
(cd "$(dirname "$0")/tuidrive" && go build -o "$build/tuidrive" .) || { echo "FAIL build tuidrive"; exit 1; }

[ $# -gt 0 ] || set -- wait=Loading wait=Streak snap=standings key=q exit=0
echo "run $run_id, commit $(git rev-parse --short HEAD)$(git diff --quiet || echo ' (dirty)'), season $season"
"$build/tuidrive" -out "$evidence" -- "$build/fbball_tui" -season "$season" -- "$@"
code=$?
echo "evidence: $evidence"
exit "$code"
