# Forge correctness and performance pass

## Scope and reproduction

The baseline was `fa89a30`. I ran the existing benchmarks before modifying the checkout and saved a clean archive of that commit. I copied only `ecs/performance_test.go` into the archive for the new comparisons. The main comparison alternated six runs of each test binary on Linux amd64 with Go 1.26.9, an AMD Ryzen 7 PRO 8845HS and GOMAXPROCS=2. Benchstat medians are per operation. These short runs capture this machine and workload. Small differences can vary with load. Measurements preceded the module directive change to Go 1.26.0 and used the same Go 1.26.9 compiler throughout.

To repeat, build each checkout with `go test -c -o /tmp/forge.test ./ecs` using distinct output paths. Alternate the binaries with the following flags, saving output separately, then run `benchstat before.txt after.txt`.

```sh
GOMAXPROCS=2 /tmp/forge.test -test.run '^$' -test.benchmem -test.benchtime=100ms \
  -test.bench 'BatchTargets|RelationQueries|TargetCleanup|Reads|Lifetime|CreateQuery|AddRemove|WorldReset|PosVelQueryCached|CreateEntity0|PosVelQueryInline_1000|PosVelQueryTables_1000'
```

The baseline CPU profile of cached target selection, lifecycle operations, query creation and repeated add/remove showed 15.8% in relation matching and 13.5% in memmove. Target conversion accounted for 95% of sampled allocation space in this mix. These percentages depend on the benchmark mix.

## Correctness

- Open cached queries retain stable entries across growth, swap removal, unregistering their own filter and ID reuse. Registration checks pointer identity. Cache and observer slots release references and recycle IDs. Reset handles the highest observer event without 8-bit overflow.
- Reset retains the index high-water mark and advances each reused slot's previous generation on demand. Bounds, table state and generation determine liveness. The index remains 12 bytes per entity and the entity handle remains 8 bytes. A 32-bit generation can wrap. Explicit snapshot restoration intentionally replaces generation history.
- Snapshot loading verifies reserved slots, live identities, counts and the entire free list before modifying the destination. Malformed JSON and binary entities leave the receiver unchanged.
- Separate queries can read a shared, configured filter concurrently. The lock snapshot is atomic and aligned on 32-bit systems. General concurrent world mutation remains unsupported. Debug builds diagnose closed query reads. Shrink requires an unlocked world and removes unused tables from every index.
- Batch mutation tests cover component addition and removal, retargeting, removal callbacks and target cleanup. Target constraints are conjunctive. Batch traversal order across tables is unspecified.

## Measurements

### Batch selection

Numbers below measure table selection alone. The setup builds one table per pair with a common first target and a distinct second target. For one dynamic target the filter selects the distinct target. The two-target case supplies both. Fixed plus dynamic registers the common target first. All measured selection paths used zero allocations in steady state.

| Tables | Filter | Constraints | Before | After |
| ---: | --- | --- | ---: | ---: |
| 4 | Uncached | None | 11.05 ns | 9.70 ns |
| 4 | Uncached | One | 15.08 ns | 14.85 ns |
| 4 | Uncached | Two | 16.54 ns | 16.32 ns |
| 4 | Cached | None | 8.29 ns | 5.44 ns |
| 4 | Cached | One | 13.69 ns | 12.21 ns |
| 4 | Cached | Two | 14.94 ns | 13.67 ns |
| 4 | Cached | Fixed | 5.64 ns | 3.71 ns |
| 4 | Cached | Fixed plus dynamic | 13.70 ns | 12.17 ns |
| 1,024 | Uncached | None | 859.2 ns | 32.98 ns |
| 1,024 | Uncached | One | 19.63 ns | 19.50 ns |
| 1,024 | Uncached | Two | 20.71 ns | 20.86 ns |
| 1,024 | Cached | None | 1,093 ns | 676.3 ns |
| 1,024 | Cached | One | 2,932 ns | 19.71 ns |
| 1,024 | Cached | Two | 3,047 ns | 24.45 ns |
| 1,024 | Cached | Fixed | 5.68 ns | 3.69 ns |
| 1,024 | Cached | Fixed plus dynamic | 2,993 ns | 22.20 ns |

An intermediate run regressed unfiltered cached selection by 19%. Skipping redundant target checks and copying unconstrained archetype table lists in bulk resolved that regression. The table uses the six-run follow-up for batch selection. The same follow-up measured 1,000-entity batch add/remove at 4.369 versus 4.275 µs for values and 8.066 versus 7.909 µs for pointer components. Neither difference was statistically conclusive. Selection gains depend on target selectivity and will be smaller when callbacks or actual moves dominate.

### Entity operations and queries

| Operation | Baseline | Changed |
| --- | ---: | ---: |
| Alive, one valid handle | 0.838 ns | 0.896 ns |
| Remove and immediately reuse | 12.61 ns | 13.11 ns |
| Reset and populate 1,000 components | 8.252 µs | 5.971 µs |
| Empty reset | 38.56 ns | 38.12 ns |
| Create 1,000 recycled entities | 8.719 µs | 7.772 µs |
| Add and remove one component | 56.02 ns | 56.06 ns |
| Same transition for 1,000 entities individually | 63.63 µs | 63.10 µs |
| Create and close a plain query | 20.10 ns | 20.90 ns |
| Same with a registered filter | 20.89 ns | 20.99 ns |
| Create and close one dynamic target query | 35.17 ns | 23.28 ns |
| Two overlapping queries with two dynamic targets each | 86.91 ns | 89.95 ns |
| Two overlapping queries with one fixed and one dynamic target each | 82.64 ns | 44.21 ns |
| Iterate 1,000 entities | 1.278 µs | 1.081 µs |
| Iterate 1,000 through cached query | 1.861 µs | 1.479 µs |
| Iterate 1,000 by table | 553.6 ns | 562.8 ns |
| Create and clean up 4 relation pairs | 2.010 µs | 1.481 µs |
| Create and clean up 1,024 relation pairs | 26.204 ms | 5.746 ms |

Single-target query creation fell from 16 B and one allocation to zero. The fixed-plus-dynamic pair fell from 48 B and two allocations to zero. Two dynamic targets still use independent slices, totaling 48 B and two allocations per pair. A larger inline array would increase every query's footprint. Computing strides from generic component types avoids storing one machine word per column.

The liveness check now rejects free slots and costs about 0.06 ns more on the valid-handle microbenchmark. Reuse and plain query creation cost about 0.5 ns and 0.8 ns more respectively. The table iteration change was under 2%. The individual add/remove, empty reset, recycled creation, unfiltered cached query creation and two-dynamic-target results were statistically inconclusive. I kept the existing archetype graph. The profile favored improving the entity write and target selection paths over replacing graph traversal.

### Checked component reads

Setup and deterministic shuffling were outside the timer. Values are per complete pass.

| Entities | Sequential before | Sequential after | Shuffled before | Shuffled after |
| ---: | ---: | ---: | ---: | ---: |
| 128 | 316.4 ns | 316.0 ns | 316.3 ns | 316.2 ns |
| 10,000 | 24.81 µs | 24.80 µs | 25.39 µs | 25.13 µs |
| 1,000,000 | 2.498 ms | 2.504 ms | 31.57 ms | 29.37 ms |

The additional slot check initially put the generic Get bodies over Go's inlining budget. Combining validation and lookup restored inlining for Map and Map1 (compiler cost 76, budget 80). Sequential throughput held steady. Shuffled access at one million entities remains sensitive to memory locality.

### Integer maps and rejected changes

I also benchmarked kamstrup/intmap v0.5.2 in a scratch module, using uint32 keys and pointer values, six 100 ms runs and cyclic lookups with a step of 7,919. The workloads used 8, 1,024 and 65,536 entries at strides 1 and 32. At 1,024 dense entries the Go map, intmap and slice measured 5.84, 2.21 and 0.88 ns per hit. At 65,536 entries with stride 32 they measured 9.14, 6.25 and 6.23 ns. The repository retains a dependency-free map versus slice benchmark.

Cache IDs are dense and bounded by peak registrations, so direct indexing is a good fit. Sparse target IDs can require disproportionate slice space. At stride 32 a 65,536-entry pointer slice indexed by ID needs about 16 MiB on amd64 by calculation. A third-party map would add a core dependency and isolated hit timings do not establish the cost of mutations or end-to-end wins. Relation indexes retain Go maps. Target cleanup now visits only the memberships of the freed table.

Related Ark discussions cover [integer maps](https://github.com/mlange-42/ark/issues/454), [relation preselection](https://github.com/mlange-42/ark/issues/464) and [structural operations](https://github.com/mlange-42/ark/issues/172).

## Verification and limits

- Focused tests first reproduced cache invalidation, ID growth, stale references, invalid liveness, malformed input acceptance, a race in IsLocked and stale relation tables after Shrink. The regression suite includes deterministic backing-array checks and a randomized lifecycle model with fixed seeds.
- Eight-second fuzz runs with two workers passed for FuzzEntityEncoding (407,226 executions), FuzzLifecycle (144,701) and FuzzEntityDump (319,357). These bounded campaigns cannot exclude all invalid inputs or concurrency schedules.
- All six modules require Go 1.26. The core tests passed on the minimum toolchain, Go 1.26.0. The Go 1.26.9 linux/386 suite passed after aligning the lock mask, scaling an existing heap test by word size and skipping the greater-than-2-GiB slice test on 32-bit architectures. The large copy test still runs on amd64.
- The complete Task 3.54.0 CI workflow passed, including generated sources, module checks, builds, vet, golangci-lint 2.11.4, standard, race, tiny, debug and combined tests, docs and examples. This host had the Xxf86vm runtime but lacked its unversioned linker name. I extracted Ubuntu's libxxf86vm-dev under /tmp and supplied LIBRARY_PATH for the build. The Ebitengine Stars example is a separate module. The core remains dependency-free. No system packages were installed.
