#!/bin/sh
# Screenshots of every screen and edge case for a UI review, with layout measurements (see shots.mjs).
# SHOTS=<dir> is required (never inside the repo); ONLY=<regex> shoots just the matching screens, FLOW=<regex> runs just the matching flows.
# Needs `npm install` done in e2e/; builds the server itself, because shots.mjs restarts it mid-round.
set -eu
cd "$(dirname "$0")/.."
: "${SHOTS:?set SHOTS=<directory for the screenshots>}"
mkdir -p "$SHOTS"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
go build -o "$tmp/duet" ./cmd/duet
port=${PORT:-18300}
while curl -s -o /dev/null "http://127.0.0.1:$port/"; do port=$((port + 1)); done # something answers: take the next one
DUET_BIN="$tmp/duet" DUET_TMP="$tmp" PORT=$port node e2e/shots.mjs
