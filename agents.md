# Agent notes

## Integration tests

- `tests/integration/spec.md` documents every case in the API integration suite
  (`tests/integration/*_test.go`).
- Keep it in sync with the tests. Whenever you add, remove or rename a test, or change
  what it asserts, update `spec.md` in the same change. It should always describe the
  tests as they currently are, not plans. Put future coverage under "Not covered yet".
- Run the suite with `make integration-test` from the repo root (needs Docker).
