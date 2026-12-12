# Offline tests

The tests in `espn/` decode the saved ESPN responses in `testdata/fixtures/` through a local HTTP server, so a developer can check the client without network access. `main_test.go` tests the standings page's model (loading, seed order, the `>` row, the error screen, quit keys) with hand-built teams and no network.

## Sub-features

- `tests-decode` decodes every fixture into the client's Go types.
- `tests-skip` skips the fixture tests with a message to run fetchfixtures when `testdata/fixtures/` is missing.
- `tests-errors` maps 401 and 403 to `ErrUnauthorized` and never puts the cookie in an error.
- `tests-tui-model` checks the standings model's views and quit keys. It is unit-level only. Live TUI proof comes from the standings feature's `tui.sh` drive.

## How to get to it (user POV)

- Run `go vet ./... && go test ./...`.

## Driving it with the verify-fbball scripts

Preconditions:

- `testdata/fixtures/` exists. If not, run `go run ./cmd/fetchfixtures` (needs a passing doctor).

- **Run.** Run `go vet ./... && go test -count=1 -v ./... 2>&1 | tee verify-evidence/offline-tests-$(date +%Y%m%d-%H%M%S).txt`. Every test reports `PASS` and none reports `SKIP`: 11 in `fbball_tui/espn` and 3 in `fbball_tui`.
- **Skip path.** Run `mv testdata/fixtures testdata/fixtures.off && go test -count=1 -v ./espn/; mv testdata/fixtures.off testdata/fixtures`. The fixture tests report `SKIP` with the fetchfixtures message, and the request and error tests still pass. Always run the second `mv`.
- **Proof.** Keep the `verify-evidence/offline-tests-*.txt` file.

## Gotchas

- Passing tests prove only that the saved responses decode. They prove nothing about today's ESPN. Use the fetch-fixtures feature for that.
- `-count=1` bypasses Go's test cache. Without it, a cached PASS can hide a fixture change.
