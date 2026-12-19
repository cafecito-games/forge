# Mixed cycle experiment log

Linux amd64, Go 1.26.9, Ryzen 7 PRO 8845HS, 8 cores / 16 threads,
affinity 0–15, shared host (initial load 4.22 / 4.65 / 5.99).
Main 3f9832f7ba05254c505cab5d432f9642b1ca4668 and experiment
7de3dc775f610961193828aa43e4ed7eca4df2d0. No core edits here.
All commands below start in examples/multicore. Keep raw files outside Git.

**Trial priority.** Measure a shared immutable public snapshot before
changing schedulers. Keep serial movement. [Final comparisons](#alternating-process-results)
and [Linux commands](#reproduction) below. No change to core code
from the experimental starting point, so a pin alone offers no new
runtime optimization.

## A and B

At 540bb5b (pending files on starting head), reproduced serial ~391 µs
including 13 µs collection. Even free collection buys only 3.4%.
At 7920835 tried reusing helpers and delegating the owner to avoid
scheduler costs. At 4 processors, unlocked 1024, serial / inline /
local workers / participating team / delegated team p50 in µs was
365 / 384 / 422 / 372 / 383. Mean claim alone was 305 / 313 / 414 /
400 / 423. Team empty dispatch took 1.00 / 0.56 median, mean residual
join 1.22 / 1.33 after the last range. Locking brought team claims
to 298 / 301 but increased residual join to 5.87 / 7.32. The CPU
profile put 71% of samples in claim. Scheduler trace attributed 90%
of aggregate runnable delay to channel sends, not necessarily on
the critical path. perf stat denied counters (paranoid 4). No CPU
pinning or causal inference. Check bounded polling separately and
try reducing serial lookup work without reordering decisions.

A second screen at 979b7c0 gave unlocked p99 µs as follows.
A 120-tick p99 is the second slowest observation.

| P | Serial | Local workers 128 | Participating team 1024 |
|---|---:|---:|---:|
| 1 | 517 | 633 | 756 |
| 2 | 430 | 733 | 417 |
| 4 | 662 | 966 | 925 |
| 8 | 424 | 1086 | 1076 |

MapN.Get already shares liveIndex across columns. At 70dc554,
12k handles over 64 targets, P4 random median µs for three Map1 / Map2
plus Map1 / Map3 was 91 / 90 / 79. Rebinding took 77 with two allocations.
Packing then projecting took 90, counting by ID block with scatter back
95. ID proximity is only a proxy for table locality. A cleared 256-slot
full-handle memo took 86 but 10 vs 70 direct for 64 repeating keys.
Follow up on reuse across observers, retain prebound checked Map3.

## Early E

At 64215e0 (TestMixed P4 120), crowd/200 mean
µs input 9, movement 455, constructing changing windows 1111, projection
1845, publication with delivery 226. Optimistic ceilings about 12%, 30%,
51%, 6% respectively. Pre-ranking immutable disjoint neighborhoods once
reduced movement to 128 and p50/p99 from 3590/4209 to 3005/3816. This
specialization is invalid with changing costs or other reservations.
Challenge it separately with rebuild costs. Avoid per-entry modulus by
slicing repeated immutable indices, then test projection against that
stronger baseline. Actual spatial maintenance remains unmeasured.

## C and D

At 9d9b4ce P4 crowded 200 projection p50 µs indexed 1219, serial 3323,
relations 1019, ranges 1017, persistent 1023, shard memo 523, eager
305, demand 400. In mixed cycles slicing a doubled ring cut discovery
from 1018 to 0.72 mean. Relative to this indexed path, demand reduced
projection from 1191 to 212 but movement rose from 414 to 538. Mixed
p50/p99 indexed 1627/2287, pool 1465/2671, eager 930/1459, demand
854/1462. Test both reuse strategies, current-work cutoffs and publication
by buffer exchange (copy still ~154 µs). No persistent pool default.

At 979b7c0 P4, 32×32 cells, 3×3 clipped neighborhoods, 25%
crowded, 200 concurrent views, 12k subjects. Rebuild slices / count
and scatter / edit sorted memberships p50 µs for 120 moves 61/64/57,
12k moves 72/80/1181. The edit maintenance mean alone rose from 10 to
995. Mixed with one dense tick in 16, grid share 74/1280 mean for
slices, p99 1705/1772/1822 respectively. Little headroom and a bad
dense tail. Keep simple bins. Eager projection with bins got 1455.
At this revision 4096 polls before parking vs ordinary participating
team with locked owner and 1024 rows gave residual join 6.98 vs 6.85, CPU 453 vs 441,
p99 691 vs 533. Unlocked 1.92 vs 1.10, CPU 534 vs 624, p99 995 vs
925. No consistent reason to spin.

## Completing E

At 7770933, P4 200 crowd indexed / parallel
movement p99 2121 / 2476 µs. Re-ranking every tick pushed movement to
951 mean vs 447 direct and 114 static. Reject generalizing static ranks.
Exchanging instead of copying alone cut publication plus delivery mean
148 → 3 but p99 rose to 2431. With eager reuse and a light cutoff,
exchange took p99 1483 vs 1678 copy, demand plus exchange 1351.
Burst p99 indexed 2811, eager adaptive exchange 1045, demand exchange
1231. P1 crowd eager exchange 931 vs P4 1483 suggests testing a serial
owner even in a multi-processor process. The initial cross-partition
oracle incorrectly indexed the first partition. Fixed it to compare
all actors by stable ID, including independently permuted rows.

## What the measurements cover

These are synthetic simulation ticks with no frame pacing, encoding or transport.
They cannot establish headroom in a real 50 ms tick. GC is on. The driver
checks one tick, warms 40, then measures 120 for screens or 2000 for each
finalist process. MC columns are P, workload, p50/p95/p99 wall µs, count
over 50 ms, user + system µs, bytes and allocations per tick, total GC.
Quantiles are nearest ranks of complete ticks. Phase means in µs include
the first tick and warmup. Ignore trailing zero columns. For A the fields
are planning, dispatch through last callback, remaining join and return,
keys, sort, claim, cleanup and serial timer reads. Atomic timestamps
perturb short ranges. Unlocked replay P4 at 1024 still gave 310 vs 438 µs
mean claim for serial vs local workers. For D the fields are maintenance
and query including join. Mixed fields appear below.

P is GOMAXPROCS. Use P shards including caller, P−1 helpers, or P helpers
with waiting owner for delegated A (P1 inline). Ranges in A use 128 and
1024 rows. A locked owner stays on an OS thread which can migrate.
B uses PCG(10,20), stride 7919, consecutive rows or 64 repeated handles,
one table or 64 relation targets with optional badges. The memo is
cleared per batch. Checked getters reject dead generations.

C uses 50/100/200 observers and 6k/12k/12k subjects. Crowds read a
quarter each with starts 17 apart, hotspot starts coincide, far spans
one subject population in total. Starts advance each tick. Observer
ranges use ceil(observers/P), relation membership rotates each tick.
At 9d9b4ce P4 projection p99 µs including publication and delivery:

| Work | Indexed | Eager | Demand |
|---|---:|---:|---:|
| 50 crowd | 284 | 122 | 108 |
| 100 crowd | 669 | 374 | 256 |
| 200 crowd | 2010 | 403 | 535 |
| 200 hot | 1812 | 412 | 442 |
| 200 far | 137 | 358 | 189 |

The mixed world has separate movement and observer populations. Each tick
updates 1% of revisions (100% every 16th tick), recycles a handle after
each burst, decrements follower timers, collects clustered requests,
sorts, resolves, emits ordered IDs and clears reservations. Movement is
serial except the workers control. Each fourth tick a slow consumer
advances its snapshot and the tracker reader refreshes from unique changes
or rebuilds on overflow. Burst switches from crowd to far after one tick.
The grid case uses ordinary bins, 120 moves or 12k every 16th tick,
and parallel discovery even for owner projection. Readers join before
the next mutation. Observer zero retains its previous output between
publications. Buffer exchange requires exclusive reuse after release.

- Indexed and bins project directly with checked Map3 in application
  shards and copy on publication. P1 uses a serial loop.
- Share computes one immutable public integer per live subject then
  shards observer-private transforms and exchanges completed buffers.
- Owner uses the same algorithm with serial projection throughout.
- Lazy uses share's scheduling with demand-driven reuse. It relies on
  monotone window starts, invalidation on every public write and full
  generation keys. It cannot directly handle arbitrary neighborhoods.
  The separate memo control has private per-shard slots with full keys
  and revision comparison, including forced collisions in tests.
- All three use serial direct reads at ≤2 references per subject on
  average, based on current view lengths. Combo adds the static rank
  shortcut to share. Its one-time 64×256 ranking is outside timing.
  This is an artificial upper opportunity for this fixture only.

The public value is deliberately small and private state is an observer
mask. Real privacy rules, missing components, sparse subscriptions,
snapshot retention and invalidation costs can change the tradeoff.
The correctness suite checks ordered projections each tick, slow
baselines, events and all follower fields with PCG seeds (1…8,20),
plus randomized two-claimant priority. Timing checks first and last
output outside measurement. Setup and retained scratch are excluded
from allocation rates. No unchecked getters or new library API.

At 7770933 the crowded mixed p50/p99 screen in µs was:

| P | Indexed | Share | Combo |
|---|---:|---:|---:|
| 1 | 3737/4447 | 793/931 | 466/569 |
| 2 | 2220/3356 | 679/1316 | 508/784 |
| 4 | 1458/2121 | 1072/1483 | 293/391 |
| 8 | 1397/1905 | 958/1344 | 269/458 |

At e7527ae moved recycling to a visible slot and tested owner projection
(P4 crowd 779/885). Challenge that result against the same binary on
changing windows, actual grid queries and a sequential light control.

## Alternating process results

At e7527ae, 6 rounds per layout, fresh process for each mode, reverse
the full order every other round. P4 except P1 far. 144,000 measured
ticks. Medians of run statistics in µs, bytes and allocation counts
per tick, GC and misses summed. Percentages are median within-round
relative changes from the first mode of each layout. Negative is lower.
Phase columns report medians of run means. No sums of percentiles.

| Layout | Mode | p50 | p95 | p99 | Paired p99 % | CPU | Paired CPU % | B | Allocs | GC | Misses |
|---|---|---|---|---|---|---|---|---|---|---|---|
| crowd | indexed | 1496.2 | 2288.8 | 2494.6 | — | 4413.0 | — | 315.4 | 11.05 | 0 | 0 |
| crowd | share | 804.0 | 1298.2 | 1451.8 | -41.7 | 1236.6 | -71.3 | 320.5 | 11.07 | 0 | 0 |
| crowd | lazy | 718.9 | 1234.6 | 1375.6 | -44.8 | 1152.0 | -73.4 | 323.2 | 11.07 | 0 | 0 |
| crowd | owner | 790.4 | 880.9 | 912.2 | -63.1 | 805.8 | -81.7 | 0.9 | 0.00 | 0 | 0 |
| crowd | combo | 309.7 | 443.3 | 611.2 | -75.7 | 617.2 | -86.4 | 317.5 | 11.06 | 0 | 0 |
| grid | bins | 1243.0 | 1575.5 | 1785.8 | — | 2720.9 | — | 3982.0 | 22.57 | 5 | 0 |
| grid | share | 691.6 | 1241.8 | 1390.6 | -22.0 | 1064.8 | -61.2 | 5271.8 | 22.72 | 6 | 0 |
| grid | owner | 1070.7 | 1473.7 | 1670.6 | -7.7 | 1118.3 | -58.7 | 4986.9 | 11.73 | 5 | 0 |
| burst | indexed | 710.2 | 2225.2 | 2935.5 | — | 1120.8 | — | 318.4 | 11.07 | 0 | 0 |
| burst | owner | 472.8 | 862.5 | 886.2 | -69.4 | 501.3 | -55.0 | 0.9 | 0.00 | 0 | 0 |
| far | indexed | 471.8 | 564.4 | 579.1 | — | 482.6 | — | 0.9 | 0.00 | 0 | 0 |
| far | owner | 469.0 | 561.9 | 571.9 | -0.5 | 479.2 | -0.6 | 0.9 | 0.00 | 0 | 0 |

| Layout | Mode | Individual p99 in run order | Input | Movement | Discovery | Projection | Publish and deliver |
|---|---|---|---|---|---|---|---|
| crowd | indexed | 2547, 2538, 2480, 2510, 2453, 2437 | 8.8 | 448.6 | 0.6 | 1110.6 | 145.6 |
| crowd | share | 1489, 1405, 1443, 1409, 1481, 1460 | 11.1 | 600.6 | 0.7 | 276.7 | 4.5 |
| crowd | lazy | 1352, 1390, 1353, 1394, 1388, 1363 | 11.7 | 600.3 | 0.7 | 213.4 | 4.4 |
| crowd | owner | 941, 895, 918, 910, 907, 915 | 7.3 | 407.6 | 0.4 | 389.7 | 2.6 |
| crowd | combo | 652, 633, 639, 589, 580, 514 | 7.6 | 92.6 | 0.7 | 225.6 | 3.1 |
| grid | bins | 1803, 1763, 1758, 1769, 1842, 1850 | 8.0 | 442.0 | 69.3 | 673.0 | 65.9 |
| grid | share | 1381, 1367, 1400, 1403, 1444, 1311 | 9.5 | 546.0 | 72.9 | 186.6 | 3.8 |
| grid | owner | 1689, 1674, 1626, 1630, 1669, 1672 | 11.9 | 557.8 | 74.7 | 407.1 | 4.5 |
| burst | indexed | 2918, 2885, 2984, 2953, 3343, 2882 | 12.0 | 629.7 | 0.8 | 155.5 | 21.2 |
| burst | owner | 906, 891, 989, 882, 873, 874 | 7.1 | 405.6 | 0.4 | 86.5 | 2.5 |
| far | indexed | 571, 585, 588, 567, 603, 574 | 7.2 | 403.2 | 0.5 | 64.4 | 4.2 |
| far | owner | 569, 571, 573, 572, 710, 570 | 7.1 | 404.3 | 0.4 | 64.4 | 2.5 |

Owner beat indexed on every crowd and burst p99 pair. With a single
owner the public transform itself took longer than share but movement
fell from 601 to 408 µs. With parallel spatial discovery already active,
share won every grid pair against both alternatives. Its additional
buffer growth cost about 1.3 kB per tick versus bins. Lazy only modestly
beat share on crowded tails and depends on visibility geometry.
The light paired median looks acceptable but one pair went from 603
to 710 µs. This is a shared machine and the comparisons are provisional.
The 5% busy and 2% sequential gates remain unverified on quiet hardware.

Keep serial movement and current checked reads. First trial one immutable
public snapshot per tick while retaining existing shards and copies.
Then isolate buffer exchange with explicit reader release. Compare a
single owner with the same public snapshot, especially when no other
parallel phase runs. Measure the *next* serial work. Validate private
fields and ordered snapshots before timing. Do not transfer static
ranking without proving the cost, tie and reservation invariants.
No general executor, gather API or spatial package is justified here.

## Reproduction

From examples/multicore on Linux with Go 1.26.9 and the normal GC.
For exact historical screens use a clean directory from the indicated
commit for each invocation. At the final head these commands also work
together with all controls in the same executable. New code can change
layout and timings. Use an idle host, keep the CPU set fixed across all
runs, record affinity and do not run CI or diagnostics concurrently.

```bash
set -eu
out=$(mktemp -d)
go version
taskset -pc $$
uptime
go test -c -o "$out/cycles" .
# 540bb5b
for lock in 0 1; do
  LOCK_OWNER=$lock GOMAXPROCS=4 "$out/cycles" -test.run TestIntentConsumption \
    -test.bench 'IntentConsumption|OwnerReplay' -test.benchtime=120x
done
# 64215e0
GOMAXPROCS=4 MC_TICKS=120 "$out/cycles" -test.run 'Mixed|Equivalent'
# Select one row at its recorded revision or run all on the final binary.
screen() {
  local order="4 1 2 8"
  if [[ $1 == 7920835 || $1 == 70dc554 ]]; then order="1 2 4 8"; fi
  for p in $order; do
    GOMAXPROCS=$p MC_TICKS=120 MC_FILTER="${3:-}" "$out/cycles" \
      -test.run "$2" > "$out/$1$p"
  done
}
screen 7920835 Schedule
screen 70dc554 'Gather|StaleRead'
screen 9d9b4ce 'Projection$|Mixed$'
screen 979b7c0 'Spatial|GridTick|Schedule'
screen 7770933 'Mixed|GridTick'
screen e7527ae 'Mixed|GridTick' /owner
# Diagnostics at 7920835
GOMAXPROCS=4 MC_TICKS=120 MC_FILTER=teamfalse1024 "$out/cycles" \
  -test.run Schedule -test.trace="$out/trace" -test.cpuprofile="$out/profile"
go tool trace -pprof=sched "$out/trace" > "$out/sched"
go tool pprof -top "$out/cycles" "$out/sched"
go tool pprof -top "$out/cycles" "$out/profile"
# Separate process counters, final binary
for mode in serial workers1024 teamfalse1024; do
  GOMAXPROCS=4 MC_TICKS=120 MC_FILTER=scan/false/false/$mode \
    /usr/bin/time -v "$out/cycles" -test.run Schedule
done
# Finalists, e7527aed905ebef40f77525b705bb81ad9e9472d
bash ../../benchmark/research-pairs.sh | tee "$out/pairs"
python3 ../../benchmark/research-summary.py "$(head -1 "$out/pairs")"
```

A and B ran in ascending P order. The other screens ran P4 first.
Set TICKS=5000 for a longer replication. Archive the printed directory,
including the binary and per-process results, outside version control.

Separate GNU time runs on e7527ae counted voluntary/involuntary
context switches of 154/3 serial, 669/12 local workers, 644/9 team
for whole processes including startup. These counts do not identify
the resuming CPU. Hardware events and migrations were unavailable.

The standard, tiny, debug and race example suites were separate from
timing. For an additional untimed race/debug smoke test of opt-in paths
run the following from examples/multicore.

```bash
GOMAXPROCS=4 MC_TICKS=2 go test -race -tags forge_debug -count=1 \
  -run '^Test(Schedule|Spatial|GridTick|Mixed|Projection)$' .
```
