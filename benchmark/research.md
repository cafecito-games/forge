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
