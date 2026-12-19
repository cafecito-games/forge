# Mixed cycle experiment log

Linux amd64, Go 1.26.9, Ryzen 7 PRO 8845HS, 8 cores / 16 threads,
affinity 0–15, shared host (initial load 4.22 / 4.65 / 5.99).
Main 3f9832f7ba05254c505cab5d432f9642b1ca4668 and experiment
7de3dc775f610961193828aa43e4ed7eca4df2d0. No core edits here.
All commands below start in examples/multicore. Keep raw files outside Git.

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

MapN.Get already shares liveIndex across columns. At the gather commit,
12k handles over 64 targets, P4 random median µs for three Map1 / Map2
plus Map1 / Map3 was 91 / 90 / 79. Rebinding took 77 with two allocations.
Packing then projecting took 90, counting by ID block with scatter back
95. ID proximity is only a proxy for table locality. A cleared 256-slot
full-handle memo took 86 but 10 vs 70 direct for 64 repeating keys.
Follow up on reuse across observers, retain prebound checked Map3.

## Early E

At the initial mixed fixture commit (TestMixed P4 120), crowd/200 mean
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

At the grid commit P4, 32×32 cells, 3×3 clipped neighborhoods, 25%
crowded, 200 concurrent views, 12k subjects. Rebuild slices / count
and scatter / edit sorted memberships p50 µs for 120 moves 61/64/57,
12k moves 72/80/1181. The edit maintenance mean alone rose from 10 to
995. Mixed with one dense tick in 16, grid share 74/1280 mean for
slices, p99 1705/1772/1822 respectively. Little headroom and a bad
dense tail. Keep simple bins. Eager projection with bins got 1455.
At this revision 4096 polls before parking vs ordinary participating
team, locked 1024: residual join 6.98 vs 6.85, CPU 453 vs 441,
p99 691 vs 533. Unlocked 1.92 vs 1.10, CPU 534 vs 624, p99 995 vs
925. No consistent reason to spin.

## Completing E

At the cutoff and exchange commit, P4 200 crowd indexed / parallel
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
