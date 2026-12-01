#!/usr/bin/env bash
# Fingerprint-only runs (cheap) to add to the full baseline runs.
#   OTM_KEY=... DEEPSEEK_KEY=... dev/fp-runs.sh [model ...]
set -uo pipefail
cd "$(dirname "$0")/.."
BIN=${BIN:-bin/modelproof}
declare -A OTM=(
  [claude-opus-5.5]=claude-opus-5-5 [claude-fable-5.2]=claude-fable-5-2
  [claude-sonnet-5.5]=claude-sonnet-5-5 [claude-haiku-5.5]=claude-haiku-5-5
  [chatgpt-6.2-astra]=gpt-6.2-astra [chatgpt-6.2-sol]=gpt-6.2-sol [chatgpt-6.1-terra]=gpt-6.1-terra
)
models=("$@"); [ ${#models[@]} -gt 0 ] || models=(deepseek-flash-1017 "${!OTM[@]}")
for id in "${models[@]}"; do
  if [ "$id" = deepseek-flash-1017 ]; then
    base=https://api.deepseek.com; name=deepseek-flash; key="${DEEPSEEK_KEY:?}"
  else
    base=https://api.opentokenmarket.com/v1; name="${OTM[$id]}"; key="${OTM_KEY:?}"
  fi
  for i in 1 2; do
    out="runs/fp-$id-$i.json"; [ -f "$out" ] && continue
    echo "== $id fp $i"
    MODELPROOF_KEY="$key" "$BIN" run -base "$base" -model "$name" -claim "$id" -protocol openai -tier standard -dims fingerprint \
      -workers 4 -json "$out" -baselines .demo/none >/dev/null 2>"runs/fp-$id-$i.log" || echo "!! $id fp $i failed"
  done
done
