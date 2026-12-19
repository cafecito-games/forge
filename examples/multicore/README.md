# Trying the multicore experiment

Use a separate branch in the consuming Go module. Save the current dependency
version and inspect any local overrides before pinning the verified experiment
commit supplied by the branch owner.

```sh
go env GOWORK
go list -m -json github.com/cafecito-games/forge
go get "github.com/cafecito-games/forge@${FORGE_SHA}"
go list -m -json github.com/cafecito-games/forge
git diff -- go.mod go.sum
```

Set FORGE_SHA to the full remote commit first. Inspect Version and Replace.
A replacement in go.mod or an active go.work can redirect builds even after
go get. Check Dir and the dependency list of the actual server binary with
`go version -m path/to/server`. Resolve overrides within the experimental
checkout before attributing results to a commit. Keep the control binary and
fixture identical apart from the selected capability. Use the application's
existing dispatch budget. No new runtime service or dependency is required.

From Forge's examples directory run `go run ./multicore` and
`go test -race ./multicore`. The following steps can be tried independently.

1. **Shared subjects.** Keep the serial projection and compare it with
   [main.go](main.go). Construct maps before launching workers. Publish frozen
   inputs through synchronization. Checked Map1.Get and Map2.Get can read the
   same live handle. Keep storage, registration and reachable data immutable.
   No lazy caches, tracker access or retained pointers. Partition observers,
   collect private candidates and join before the owner publishes anything.
   If the server already does this, expect no lookup speedup from pinning
   Forge alone. The checked lookup instructions are unchanged.
2. **Row-local work.** Replace one independent scan with
   [Filter1.Ranges](dirty.go) or a higher arity through Filter8.
   Pass a positive maximum rows per partition, a synchronous dispatcher,
   a typed visit callback and any query relation arguments. Count can be
   zero. Resize scratch before dispatch, then use one slot per index.
   Run each index once, including when falling back to an inline loop.
   Ranges uses one world lock and plans table spans on each call. Never
   retain the cursor or use partition numbers as persistent IDs. Keep the
   ordinary query path for small workloads.
3. **Change delivery.** First replace an owner-side loop of Mark calls
   with `tracker.MarkBatch(slot)` per partition in index order. Then test
   `tracker.MarkBatch(d.unique())` separately for duplicate-heavy writes.
   Only coalesce within one tracker and phase when readers need final state.
   Mark before structural changes. A bad handle leaves the valid prefix
   recorded. Rebuild an overflowed reader's baseline before advancing it.
4. **Game decisions.** [intents.go](intents.go) collects active intents
   in parallel. The owner resolves them in unique NetworkID order against
   current reservations. Keep random draws, hazards, privacy and authoritative
   event order in the game. Movement assumes live handles and unchanged
   membership between collection and resolution. Apply removals afterwards.
   The despawn helper skips stale and duplicate handles, and normal removal
   observers run synchronously at playback.

A dispatcher must join every started callback even on panic, then propagate
failure on the owner. Drop incomplete output. In-place writes survive a
panic, so abort or reconcile the tick and rebuild affected baselines before
resuming. The example's helper limit excludes the caller. A saturated nested
call works inline.

## Decision procedure

Compare the pinned but otherwise unchanged server with the original build
first. Enable one change at a time and retain the best serial control.
Compare ordered output, private visibility, paths, timers, revisions and
events every tick with seeded input. Include stale generations, collisions,
slow readers, panic cleanup and reconnects. Run race and debug checks apart
from timings. On quiet hardware alternate fresh processes and measure
thousands of ticks after warmup. Record full-cycle p50/p95/p99, deadline
misses, CPU, allocations and GC. Include the join, conflict resolution,
replication and publication in the cycle.

Suggested review thresholds are identical output, at least 5% lower busy
world p99 and at most 2% sequential slowdown. The [synthetic measurements](../../benchmark/multicore.md)
screen candidates only. Leave the merge decision to the maintainers.
