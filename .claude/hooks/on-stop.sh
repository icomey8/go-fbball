#!/bin/bash
# Stop hook: Claude may not finish while go vet or go test fails.
# Exit 0 lets Claude stop. Exit 2 sends stderr back to Claude and it keeps working.
# Any other exit code counts as a broken hook, and Claude stops anyway.

cd "$CLAUDE_PROJECT_DIR" || exit 2

# Give up after 3 failed tries in one session, so a check Claude cannot fix
# does not loop forever. Run the tests yourself before merging.
session=$(jq -r '.session_id // "unknown"' 2>/dev/null)
tries_file="${TMPDIR:-/tmp}/fbball-stop-tries-${session:-unknown}"
tries=$(cat "$tries_file" 2>/dev/null || echo 0)

if go vet ./... >&2 && go test ./... >&2; then
  rm -f "$tries_file"
  echo "go vet and go test passed"
  exit 0
fi

tries=$((tries + 1))
echo "$tries" > "$tries_file"
if [ "$tries" -ge 3 ]; then
  rm -f "$tries_file"
  echo "Checks still failing after 3 tries; letting Claude stop. Fix before merging." >&2
  exit 0
fi

echo "go vet or go test failed (try $tries of 3). Fix the failures above before stopping." >&2
exit 2
