#!/bin/sh
set -eu
cd "$(dirname "$0")/.."
unformatted=$(gofmt -l backend tests scripts)
if [ -n "$unformatted" ]; then
  printf 'Run gofmt on the following files\n%s\n' "$unformatted" >&2
  exit 1
fi
go mod tidy -diff
go vet ./...
go test -count=1 ./...
