#!/bin/sh
# Run from any directory inside a local checkout of AgentSend Open.
set -eu
cd "$(dirname "$0")/../../.."
export GOWORK=off
run() {
    printf '$ %s\n' "$*"
    "$@"
}
run go version
run go build ./...
run go vet ./...
run go test -count=1 ./...
run go test -race -count=1 ./...
run go run . demo
