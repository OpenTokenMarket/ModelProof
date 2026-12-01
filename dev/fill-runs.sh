#!/usr/bin/env bash
# Run whatever full and fingerprint-only runs are missing, one at a time.
set -uo pipefail
cd "$(dirname "$0")/.."
export PATH="$PATH:/home/robin89/.local/sdk/go/bin"
go build -o bin/mp-runner ./cmd/modelproof
declare -A OTM=(
  [claude-opus-5.5]=claude-opus-5-5 [claude-fable-5.2]=claude-fable-5-2 [claude-sonnet-5.5]=claude-sonnet-5-5
  [claude-haiku-5.5]=claude-haiku-5-5 [chatgpt-6.2-astra]=gpt-6.2-astra [chatgpt-6.2-sol]=gpt-6.2-sol [chatgpt-6.1-terra]=gpt-6.1-terra
)
one() { # id kind(full|fp) n
  local id=$1 kind=$2 n=$3 out base name key dims="" workers=3
  if [ "$kind" = full ]; then out="runs/otm-$id-$n.json"; else out="runs/fp-$id-$n.json"; dims="-dims fingerprint"; fi
  [ "$id" = claude-fable-5.2 ] && workers=1 # upstream heavily rate-limited
  [ -f "$out" ] && return
  base=https://api.opentokenmarket.com/v1; name=${OTM[$id]}; key=$OTM_KEY
  echo "== $id $kind $n $(date +%T)"
  MODELPROOF_KEY="$key" bin/mp-runner run -base "$base" -model "$name" -claim "$id" -protocol openai -tier standard $dims \
    -workers $workers -json "$out" -baselines .demo/none >/dev/null 2>"${out%.json}.log" || echo "!! $id $kind $n exit $?"
  [ -f "$out" ] && python3 -c "import json; r=json.load(open('$out')); print('   calls', r['calls'], 'errors', len(r.get('errors') or []))"
}
# Cheap models get two runs; the expensive ones (Opus, Fable) only one full run.
for id in chatgpt-6.2-astra chatgpt-6.2-sol claude-sonnet-5.5; do one $id full 1; one $id full 2; done
for id in chatgpt-6.1-terra chatgpt-6.2-astra chatgpt-6.2-sol; do one $id fp 1; one $id fp 2; done
one claude-opus-5.5 full 1
one claude-fable-5.2 full 1
echo ALL DONE
