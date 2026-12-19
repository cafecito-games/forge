# Multicore experiment

**Start with observer sharding for heavy overlap.** Use typed ranges for
independent rows. Keep a serial cutoff for light visibility. Batch distinct
writes directly and coalesce duplicate-heavy output only when consumers
can tolerate it. See the [integration guide](../examples/multicore/README.md)
for ownership rules and comparison steps.

## Scope

Linux amd64, Ryzen 7 PRO 8845HS (8 cores, 16 threads), Go 1.26.9. Four
unrelated CPU-bound processes could migrate onto these CPUs. These are
screening results on a shared machine. Synthetic cycles exclude transport,
encoding and the rest of a server tick. They cannot establish production
capacity or satisfy a quiet-machine merge gate.

Baseline `3f9832f7ba05254c505cab5d432f9642b1ca4668`. Fixture and measured
production sources at `dc92598d3aa7e8a1877a83e8ada82a20b131900f`.
The ECS test binary was built at `39a73f3` before the example harness commit.
Later fixed-target tests and template formatting leave generated code unchanged.

## Overlapping reads

For 200 observers and 12,000 subjects, each observer reads 3,000 handles.
Both fresh process runs used four Go processors and 3,000 measured cycles.
Numbers separated by a slash are the results in forward and reverse mode
order. Wall and process CPU times are in microseconds per cycle. Memory and
CPU are means, including runtime work.

| Method | p50 | p95 | p99 | CPU | Bytes | Allocations |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Serial | 2125 / 2178 | 2217 / 3697 | 2487 / 4844 | 2146 / 2377 | 0 / 0 | 0 / 0 |
| Indexed shards | 704 / 706 | 944 / 1036 | 1128 / 1168 | 2253 / 2291 | 295 / 274 | 11 / 11 |
| Typed ranges | 706 / 709 | 1037 / 770 | 1166 / 983 | 2299 / 2262 | 417 / 416 | 13 / 13 |
| Relation queries | 714 / 763 | 858 / 3127 | 1033 / 3695 | 2271 / 3248 | 304 / 325 | 12 / 12 |

All methods use the same checked lookups. The gains here come from running
the projection concurrently. The two fastest medians are close. The serial
and relation tails varied substantially. No long-run cycle exceeded 50 ms
and no GC occurred within those measurement windows.

The shorter matrix used two runs of 120 cycles per configuration. Below are
means of run medians in microseconds. P is GOMAXPROCS. A 120-cycle p99 is
the second-slowest sample. Across 42,240 measured cycles there were seven
GC cycles and no 50 ms misses.

| Views | P | Serial | Indexed | Ranges | Relations |
| --- | ---: | ---: | ---: | ---: | ---: |
| 50 crowded | 4 | 265 | 139 | 140 | 139 |
| 100 crowded | 4 | 1071 | 387 | 390 | 382 |
| 200 crowded | 1 | 2125 | 2121 | 2135 | 2132 |
| 200 crowded | 2 | 2215 | 1189 | 1259 | 1195 |
| 200 crowded | 4 | 2138 | 705 | 713 | 710 |
| 200 crowded | 8 | 2143 | 635 | 654 | 653 |
| 50 dispersed | 4 | 23 | 21 | 26 | 23 |
| 100 dispersed | 4 | 42 | 41 | 40 | 43 |
| 200 dispersed | 4 | 42 | 40 | 40 | 43 |

For 200 dispersed observers at P=4, serial p99 averaged 47 µs compared
with 52 µs indexed and 59 µs using ranges. At P=8 the crowded range p99
varied from 1338 to 2175 µs. Additional workers can increase tail costs.

## Movement and dirty tracking

At P=4, means of the two run statistics in microseconds. Each movement
partition contains at most 8,192 rows. The range cost includes table
counting, plan allocation and synchronous dispatch. The serial loop
allocated zero bytes. Fragmentation increases range scratch costs.

| Rows / tables | Serial p50 | Range p50 | Serial p99 | Range p99 | Range bytes / allocations |
| --- | ---: | ---: | ---: | ---: | ---: |
| 100k / 1 | 98 | 72 | 124 | 78 | 624 / 12 |
| 100k / 128 | 103 | 75 | 171 | 89 | 10608 / 16 |
| 1M / 1 | 1158 | 482 | 1347 | 587 | 3376 / 12 |
| 1M / 128 | 1266 | 545 | 1443 | 695 | 9520 / 13 |

The 1M single-table case used 1830 µs of CPU with ranges against 1180 µs
serial. Lower latency can cost more CPU.

Dirty cycles use four prefilled emission slices, 12,000 entities, a 24,000
event ring, a reader every cycle and another every fourth cycle. They time
writes, owner ingestion, SinceUnique and baseline refresh including full
rebuilds on overflow. Each method averaged zero allocations after warmup.
The repeated case produces 1,500 distinct handles eight times each.
Coalescing prevents the slow reader overflowing in that case. Dense output
still overflows. Each cell is p50 / p99 in microseconds at P=4.

| Writes | Mark | MarkBatch | Unique then Mark | Unique then MarkBatch |
| --- | ---: | ---: | ---: | ---: |
| 120 | 4 / 8 | 4 / 8 | 4 / 8 | 4 / 9 |
| 12,000 | 480 / 689 | 453 / 651 | 492 / 882 | 478 / 664 |
| Repeated | 142 / 324 | 122 / 381 | 103 / 179 | 100 / 155 |

The isolated ingestion benchmark for 12,000 distinct handles took 45.0 µs
for Mark and 27.8 µs for MarkBatch (four-run medians, zero allocations).
The owner still validates every handle. Replacing a division per event with
a wrap comparison helps ingestion more than it helps the entire cycle.

## Reproduction

Run from the Forge root on Linux. The cycle fixture has deterministic inputs
(no random seed). The separate movement conflict test uses PCG seeds 10 and
20. Each fixture checks one cycle, warms another 20, measures and checks
again outside the timer. The output after MC gives P, fixture, p50/p95/p99
in µs, cycles over 50 ms, process CPU µs per cycle, bytes and allocations
per cycle and total collections. Leave GC enabled. Change CPU affinity to
suit the host. Run this on an idle machine for adoption decisions.

```sh
set -eu
dir=$(mktemp -d)
(cd examples && go test -c -o "$dir/cycles" ./multicore)
for reverse in '' 1; do
  for p in 1 2 4 8; do
    MC_REVERSE="$reverse" MC_TICKS=120 GOMAXPROCS="$p" taskset -c 0-7 \
      "$dir/cycles" -test.run '^TestCycles$' > "$dir/screen-$p-$reverse"
  done
done
for reverse in '' 1; do
  MC_REVERSE="$reverse" MC_FILTER=crowd/200 MC_TICKS=3000 GOMAXPROCS=4 \
    taskset -c 0-7 "$dir/cycles" -test.run '^TestCycles$' > "$dir/long-$reverse"
done
go test ./ecs -run TestMarkBatch -bench BenchmarkMarkBatch -benchmem -benchtime=200ms -count=4
```

Remove MC_FILTER and set MC_TICKS to 3000 for the full long matrix. The
fixture uses 50/100/200 observers with 6,000/12,000/12,000 subjects. Each
crowded view spans a quarter of the subjects starting at an offset of
17 times the observer index modulo the available start span. Dispersed
views partition all subjects evenly. Serial walks the prepared views
directly. Indexed shards split observers into P groups. Ranges use
ceil(observers/P) rows. Relations rotate one membership each tick among P
targets. Each projection includes repeated work on overlapping subjects,
dispatch, waiting for the last reader and copying results into observer
order. Visibility construction is fixed setup. Each fixture measures one
operation independently. Do not add their percentiles.

### Sequential controls

Build the original and experimental ECS binaries in clean directories.
For a third control, use exactly the baseline test files with the new
production code. This avoids changing test registrations and can reveal
sensitivity to binary layout. The source of the ordinary query and checked
map loops is unchanged. All four benchmarks use 1,000 rows and Go's
adaptive benchmark warmup.

```sh
base=3f9832f7ba05254c505cab5d432f9642b1ca4668
head=39a73f31b5427caae3b387584a51acba3d9092b2
for rev in "$base" "$head"; do
  mkdir "$dir/$rev"
  git archive "$rev" | tar -x -C "$dir/$rev"
done
(cd "$dir/$base" && go test -c -o "$dir/base" ./ecs)
(cd "$dir/$head" && go test -c -o "$dir/head" ./ecs)
for source in ranges.go changes.go query_gen.go maps_gen.go; do
  cp "$dir/$head/ecs/$source" "$dir/$base/ecs/"
done
(cd "$dir/$base" && go test -c -o "$dir/matched" ./ecs)
for variant in head matched; do
  duration=1s
  if [ "$variant" = matched ]; then duration=500ms; fi
  for exe in base "$variant" "$variant" base base "$variant" "$variant" base base "$variant" "$variant" base; do
    echo "$exe"
    GOMAXPROCS=1 taskset -c 0 "$dir/$exe" -test.run '^$' \
      -test.bench '^BenchmarkPosVel(Map_1000|QueryInline_1000|QueryCached_1000|QueryTables_1000)$' \
      -test.benchmem -test.benchtime="$duration"
  done
done
```

Six alternating pairs per comparison. Medians in ns per 1,000 rows, zero
allocations in all cases. Compare each experiment column with its own base.

| Benchmark | Base 1s | Experiment 1s | Base 500ms | Matched tests 500ms |
| --- | ---: | ---: | ---: | ---: |
| Inline query | 1016.5 | 1061.0 | 1030.5 | 1029.5 |
| Table query | 544.9 | 541.1 | 548.3 | 555.8 |
| Cached query | 1528.5 | 1466.0 | 1542.0 | 1546.5 |
| Checked map | 4216.5 | 4180.5 | 4214.0 | 4219.0 |

The full test binary shows a **4.4% inline slowdown**, above the proposed
2% limit. With matched tests that difference disappears and the largest
median slowdown is 1.4% for table iteration. The inline loop moved in the
full test binary and retained its base address in the matched binary.
This is consistent with layout sensitivity, but the cause is unresolved.
Repeat with identical application harnesses and isolated CPUs before merging.
