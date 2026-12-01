#!/usr/bin/env bash
# Measure official baselines on OpenTokenMarket's own offers.
#   OTM_KEY=sk-... dev/otm-baselines.sh [model ...]
# Two standard runs per model (about 90-110 calls each), then
# internal/baseline/data/<id>.json. The key is read from the environment only.
set -euo pipefail
cd "$(dirname "$0")/.."
: "${OTM_KEY:?set OTM_KEY to an OpenTokenMarket API key with balance}"
export PATH="$PATH:/home/robin89/.local/sdk/go/bin" MODELPROOF_KEY="$OTM_KEY"
BASE="${OTM_BASE:-https://api.opentokenmarket.com/v1}"
go build -o bin/modelproof ./cmd/modelproof
# claimed id = OTM public model name
declare -A OTM=(
  [claude-opus-5.5]=claude-opus-5-5 [claude-fable-5.2]=claude-fable-5-2
  [claude-sonnet-5.5]=claude-sonnet-5-5 [claude-haiku-5.5]=claude-haiku-5-5
  [deepseek-flash-1017]=deepseek-flash [chatgpt-6.2-astra]=gpt-6.2-astra
  [chatgpt-6.2-sol]=gpt-6.2-sol [chatgpt-6.1-terra]=gpt-6.1-terra
)
models=("$@"); [ ${#models[@]} -gt 0 ] || models=("${!OTM[@]}")
mkdir -p runs
for id in "${models[@]}"; do
  name="${OTM[$id]}"
  for i in 1 2; do
    out="runs/otm-$id-$i.json"
    [ -f "$out" ] && continue
    echo "== $id ($name) run $i"
    bin/modelproof run -base "$BASE" -model "$name" -claim "$id" -protocol openai -tier standard -workers 3 \
      -json "$out" -baselines .demo/none 2>"runs/otm-$id-$i.log" | tail -12 || echo "!! $id run $i failed (see runs/otm-$id-$i.log)"
  done
  if [ -f "runs/otm-$id-1.json" ] && [ -f "runs/otm-$id-2.json" ]; then
    bin/modelproof baseline -model "$id" -source "OpenTokenMarket 官方自营（$name）" \
      -o "internal/baseline/data/$id.json" "runs/otm-$id-1.json" "runs/otm-$id-2.json"
  fi
done
go build -o bin/modelproof ./cmd/modelproof
echo "done; rebuild Windows: GOOS=windows go build -o bin/modelproof.exe ./cmd/modelproof"
