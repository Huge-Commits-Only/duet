#!/bin/sh
# Plays every game mode in a real browser: one projector page and two phones.
# Expects the server binary at bin/duet (go build -o bin/duet ./cmd/duet) and `npm install` done in e2e/.
set -eu
cd "$(dirname "$0")/.."
tmp=$(mktemp -d)
trap 'kill $pid 2>/dev/null || true; rm -rf "$tmp"' EXIT
port=${PORT:-18080} # another port lets several runs go side by side
# a real-length address under the QR code, as on a home server (the projector menu must still fit)
DATA_DIR="$tmp" PORT=$port PUBLIC_URL=https://duet.twoja-domena.pl ./bin/duet >"$tmp/duet.log" 2>&1 &
pid=$!
for _ in $(seq 50); do curl -fs -o /dev/null http://127.0.0.1:$port/screen && break; sleep 0.2; done
# Ostro has no built-in cards yet: a dare with a clock and a penalty for play.mjs (packs are read anew for every game)
mkdir -p "$tmp/questions"
cat >"$tmp/questions/e2e.json" <<'EOF'
{"mode": "wyzwania", "items": [
  {"tone": "ostro", "kind": "prawda", "q": "Prawda pierwsza?"}, {"tone": "ostro", "kind": "prawda", "q": "Prawda druga?"},
  {"tone": "ostro", "kind": "wyzwanie", "q": "Zadanie na czas.", "secs": 10}, {"tone": "ostro", "kind": "wyzwanie", "q": "Drugie zadanie na czas.", "secs": 10},
  {"tone": "ostro", "kind": "kara", "q": "Dziesięć klapsów od partnera."}]}
EOF
node e2e/play.mjs http://127.0.0.1:$port || { cat "$tmp/duet.log"; exit 1; }
