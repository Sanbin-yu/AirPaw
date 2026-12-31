#!/bin/zsh
# AirPaw v0.1 eval: run tasks sequentially, record result per task.
set -u
cd /Users/yusanbin/project/AirPaw
OUT="$HOME/.airpaw/eval-$(date +%Y%m%d-%H%M%S)"
mkdir -p "$OUT"
echo "$OUT" > "$HOME/.airpaw/eval-latest"
i=0
while IFS= read -r task; do
  i=$((i+1))
  printf '[%d/100] %s\n' "$i" "$task"
  start=$(date +%s)
  /opt/homebrew/bin/go run ./cmd/airpaw --execute "$task" > "$OUT/$(printf %03d $i).log" 2>&1
  rc=$?
  dur=$(( $(date +%s) - start ))
  status=$(grep -o 'status=[a-z_]*' "$OUT/$(printf %03d $i).log" | tail -1)
  steps=$(grep -o 'steps=[0-9]*' "$OUT/$(printf %03d $i).log" | tail -1)
  printf '%d\t%s\t%s\t%s\t%ds\trc=%d\n' "$i" "$status" "$steps" "$task" "$dur" "$rc" >> "$OUT/summary.tsv"
  printf '  -> %s %s %ds\n' "$status" "$steps" "$dur"
  sleep 2
done < eval/tasks.txt
echo "DONE $OUT"
cat "$OUT/summary.tsv"
