#!/usr/bin/env bash
# Rebuild internal/baseline/data/*.json from every clean run in runs/:
# full runs (otm-<id>-N.json, ds-official-std-N.json), fingerprint-only
# runs (fp-<id>-N.json) and hard-question calibration runs (calib-<id>-N.json,
# the intelligence baselines).
set -euo pipefail
cd "$(dirname "$0")/.."
export PATH="$PATH:${GOROOT:+$GOROOT/bin}"
go build -o bin/modelproof ./cmd/modelproof
declare -A SRC=(
  [claude-opus-5.5]="OpenTokenMarket 官方自营（claude-opus-5-5）" [claude-fable-5.2]="OpenTokenMarket 官方自营（claude-fable-5-2）"
  [claude-sonnet-5.5]="OpenTokenMarket 官方自营（claude-sonnet-5-5）" [claude-haiku-5.5]="OpenTokenMarket 官方自营（claude-haiku-5-5）"
  [chatgpt-6.2-astra]="OpenTokenMarket 官方自营（gpt-6.2-astra）" [chatgpt-6.2-sol]="OpenTokenMarket 官方自营（gpt-6.2-sol）"
  [chatgpt-6.1-terra]="OpenTokenMarket 官方自营（gpt-6.1-terra）" [deepseek-flash-1017]="DeepSeek 官方 API（deepseek-flash）"
)
for id in "${!SRC[@]}"; do
  files=$(ls runs/otm-$id-*.json runs/fp-$id-*.json runs/calib-$id-*.json runs/iq-$id-*.json 2>/dev/null || true)
  [ "$id" = deepseek-flash-1017 ] && files="$(ls runs/ds-official-std-*.json 2>/dev/null) $files"
  [ -n "$(echo $files)" ] || { echo "skip $id (no runs)"; continue; }
  bin/modelproof baseline -model "$id" -source "${SRC[$id]}" -o "internal/baseline/data/$id.json" $files
done
