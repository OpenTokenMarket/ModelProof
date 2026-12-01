#!/usr/bin/env bash
# Run the headless UI check: fake backends + app on a spare port, then dev/e2e.cjs.
#   dev/e2e.sh [screenshot-dir]
set -euo pipefail
cd "$(dirname "$0")/.."
export PATH="$PATH:/home/robin89/.local/sdk/go/bin"
go build -o bin/mp-e2e ./cmd/modelproof
go build -o bin/fakeserver ./cmd/fakeserver
work=$(mktemp -d)
bin/fakeserver -addr 127.0.0.1:7812 >/dev/null 2>&1 & fpid=$!
# demo baseline: the fake "honest" backend plays official Claude Opus 5.5
mkdir -p "$work/bl"
MODELPROOF_KEY=test-key bin/mp-e2e run -base http://127.0.0.1:7812/honest/v1 -model claude-opus-5.5 -tier standard -workers 4 -json "$work/h1.json" -baselines "$work/none" >/dev/null 2>&1
MODELPROOF_KEY=test-key bin/mp-e2e run -base http://127.0.0.1:7812/honest/v1 -model claude-opus-5.5 -tier standard -workers 4 -json "$work/h2.json" -baselines "$work/none" >/dev/null 2>&1
bin/mp-e2e baseline -model claude-opus-5.5 -source "e2e fake official" -o "$work/bl/claude-opus-5.5.json" "$work/h1.json" "$work/h2.json" >/dev/null
HOME="$work" bin/mp-e2e serve -port 7821 -no-open -baselines "$work/bl" > "$work/serve.out" 2>&1 & spid=$!
trap 'kill $fpid $spid 2>/dev/null; rm -rf "$work"' EXIT
for i in $(seq 1 50); do grep -q "#t=" "$work/serve.out" 2>/dev/null && break; sleep 0.2; done
url=$(grep -o 'http://127.0.0.1:7821/#t=[0-9a-f]*' "$work/serve.out")
PW=/home/robin89/dev/TokenMarket/web/node_modules/playwright CHROME="${CHROME:-}" node dev/e2e.cjs "$url" "${1:-}"
