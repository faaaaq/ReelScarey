# Release 0.54.76

## Changes

- Diagnostic release: added a temporary log line in the direct tracker parser
  recording each table cell's text, its title/datetime attributes and the
  resulting `published_at`. This identifies why IPTorrents dates are still
  not captured despite the tooltip layout being supported.

## Validation

- `go vet ./...` and `go build ./cmd/reelscarey` pass.
- `gofmt -l internal/transfer` clean.
- Frontend untouched.

Routine diagnostic build; the log line will be removed once the cause is
identified.
