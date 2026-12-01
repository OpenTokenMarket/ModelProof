#!/usr/bin/env bash
# Calibration: ask every level of every hard question kind (suite.HardKinds),
# one model at a time, so the test can keep the levels that tell models
# apart. The runs also become those levels' baselines.
#   OTM_KEY=sk-... DEEPSEEK_KEY=sk-... dev/calib-runs.sh [model-id ...]
# Keys come from the environment only.
set -uo pipefail
cd "$(dirname "$0")/.."
export PATH="$PATH:/home/robin89/.local/sdk/go/bin"
go build -o bin/mp-calib ./cmd/modelproof
declare -A OTM=(
  [claude-opus-5.5]=claude-opus-5-5 [claude-fable-5.2]=claude-fable-5-2 [claude-sonnet-5.5]=claude-sonnet-5-5
  [claude-haiku-5.5]=claude-haiku-5-5 [chatgpt-6.2-astra]=gpt-6.2-astra [chatgpt-6.2-sol]=gpt-6.2-sol [chatgpt-6.1-terra]=gpt-6.1-terra
)
# cheapest first, so a problem shows up before the expensive models run
ids=("$@")
[ ${#ids[@]} -gt 0 ] || ids=(claude-haiku-5.5 deepseek-flash-1017 chatgpt-6.1-terra chatgpt-6.2-sol claude-sonnet-5.5 chatgpt-6.2-astra claude-opus-5.5 claude-fable-5.2)
for id in "${ids[@]}"; do
  out="runs/calib-$id-1.json"
  [ -f "$out" ] && continue
  if [ "$id" = deepseek-flash-1017 ]; then
    base=https://api.deepseek.com; name=deepseek-flash; key=${DEEPSEEK_KEY:?set DEEPSEEK_KEY}
  else
    base=https://api.opentokenmarket.com/v1; name=${OTM[$id]}; key=${OTM_KEY:?set OTM_KEY}
  fi
  workers=5
  [ "$id" = claude-fable-5.2 ] && workers=3 # upstream limits concurrency; the gate slows down further if needed
  echo "== $id $(date +%T)"
  MODELPROOF_KEY="$key" bin/mp-calib run -base "$base" -model "$name" -claim "$id" -protocol openai -tier calib -dims intelligence \
    -workers $workers -json "$out" -baselines .demo/none >/dev/null 2>"${out%.json}.log" || echo "!! $id exit $?"
  [ -f "$out" ] && python3 -c "
import json; r=json.load(open('$out')); m=r['metrics']
print('   calls', r['calls'], 'errors', len(r.get('errors') or []), 'in', r['prompt_tokens'], 'out', r['completion_tokens'], 'all %.2f' % m.get('iq2.all', {}).get('value', -1))"
done
echo ALL DONE
