#!/usr/bin/env bash
# Run from examples/multicore on Linux. Keep the directory for paired analysis.
set -eu
dir=$(mktemp -d)
echo "$dir"
go test -c -o "$dir/cycles" .
run_series() {
  local p=$1 layout=$2
  shift 2
  local modes=("$@") i j k mode
  for i in {1..6}; do
    for j in "${!modes[@]}"; do
      k=$j
      if (( i%2 == 0 )); then k=$(( ${#modes[@]} - j - 1 )); fi
      mode=${modes[k]}
      GOMAXPROCS="$p" MC_FILTER="mixed/$layout/$mode" MC_TICKS="${TICKS:-2000}" \
        "$dir/cycles" -test.run '^Test(Mixed|GridTick)$' > "$dir/$layout-$i-$mode"
      grep '^MC ' "$dir/$layout-$i-$mode"
    done
  done
}
run_series 4 crowd indexed share lazy owner combo
run_series 4 grid bins share owner
run_series 4 burst indexed owner
run_series 1 far indexed owner
