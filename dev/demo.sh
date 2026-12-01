#!/usr/bin/env bash
# Try ModelProof on pretend endpoints: builds, makes demo baselines from the
# fake "honest" and "cheap" backends, then serves the UI on 127.0.0.1:7801.
set -euo pipefail
cd "$(dirname "$0")/.."
export PATH="$PATH:$HOME/.local/sdk/go/bin:/home/robin89/.local/sdk/go/bin"
export HOME="${HOME:-/home/robin89}" GOCACHE="${GOCACHE:-/home/robin89/.cache/go-build}"
go build -o bin/modelproof ./cmd/modelproof
go build -o bin/fakeserver ./cmd/fakeserver
bin/fakeserver -addr 127.0.0.1:7812 &
trap 'kill $! 2>/dev/null' EXIT
sleep 0.5
mkdir -p .demo/baselines
if [ ! -f .demo/baselines/claude-opus-5.5.json ]; then
  for i in 1 2; do
    MODELPROOF_KEY=test-key bin/modelproof run -base http://127.0.0.1:7812/honest/v1 -model claude-opus-5.5 -tier standard -workers 4 -json .demo/honest$i.json -baselines .demo/none >/dev/null 2>&1
  done
  MODELPROOF_KEY=test-key bin/modelproof run -base http://127.0.0.1:7812/cheap/v1 -model deepseek-flash-1017 -tier standard -workers 4 -json .demo/cheap1.json -baselines .demo/none >/dev/null 2>&1
  bin/modelproof baseline -model claude-opus-5.5 -source "演示：假的官方后端" -o .demo/baselines/claude-opus-5.5.json .demo/honest1.json .demo/honest2.json
  bin/modelproof baseline -model deepseek-flash-1017 -source "演示：假的官方后端" -o .demo/baselines/deepseek-flash-1017.json .demo/cheap1.json
fi
bin/modelproof serve -port "${PORT:-7801}" -no-open -baselines .demo/baselines
