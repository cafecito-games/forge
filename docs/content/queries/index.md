+++
title = 'Filters & queries'
type = "docs"
weight = 30
description = "Forge's queries and filters."
+++

Queries are the core feature for writing logic in an ECS.
A query iterates over all entities that possess all the component types specified by the query.

Queries are constructed from filters.
While queries are one-time use iterators that are cheap to create,
filters are more costly to create and should be stored permanently, e.g. in your [systems](../concepts#systems).

## Filters and queries

With basic filters, queries iterate all entities that have the given components,
and any additional components that are not of interest.

In the example below, the filter would match any entities that have
`Position` and `Velocity`, and potentially further components like `Altitude`.

{{< code-func queries_test.go TestQueriesBasic >}}

{{< api ecs Query2.Next >}} advances the query's cursor, and {{< api ecs Query2.Get >}} returns all queried components of the current entity.
The current entity can be obtained with {{< api ecs Query2.Entity >}}.

## Table-based iteration

Instead of iterating over individual entities and retrieving their components,
queries can also iterate over entire tables/archetypes ({{< api ecs Query2.NextTable >}})
and provide access to component columns ({{< api ecs Query2.GetColumns >}}).
This way of iterating is about two times as fast, but also requires more code due to an inner loop over entities:

{{< code-func queries_test.go TestQueriesTables >}}

## Query performance

Queries iteration is what an [archetype](../architecture)-based ECS is optimized for, and it is really fast.
This has two reasons.

Firstly, all entities with the same component composition are stored in the same archetype, or "table".
This means that filters only need to be checked against archetypes,
and the entities of a matching archetype can be iterated without any further checks.
Further, Forge maintains a mapping from each component to the set of archetypes that include it.
This is used to reduce the number of filter checks by pre-selecting archetypes by the most "rare" component of a query.

Secondly, all components of the same type (like `Position`) are stored in a dedicated column of the archetype.
A query only accesses the required components (i.e. columns), although entities may possess many more components.
Memory access is therefore completely linear and contiguous, and the CPUs cache is used as efficiently as possible.

The figure below compares Forge with an [Array of Structs](https://en.wikipedia.org/wiki/AoS_and_SoA) (AoS) implementation in the classical Position/Velocity example, depending on the number of variables per entity (different lines) and the number of entities (x axis).

{{< html >}}
<br/>
<img alt="Benchmarks vs. Array of Structs, light" width="600" class="light" src="./images/aos-light.svg"></img>
<img alt="Benchmarks vs. Array of Structs, dark" width="600" class="dark" src="./images/aos-dark.svg"></img>
{{< /html >}}  
*Benchmarks for the Position/Velocity example, Forge vs. [Array of Structs](https://en.wikipedia.org/wiki/AoS_and_SoA) (AoS). [Source code](https://github.com/cafecito-games/forge/tree/main/benchmark/aos).*

## World lock

The world gets locked for [component operations](../operations/) when a query is created.
The lock is automatically released when query iteration has finished.
When breaking out of the iteration, the query must be closed manually with {{< api ecs Query2.Close >}}.

The lock prevents entity creation and removal, as well as adding and removing components.
Thus, it may be necessary to collect entities during the iteration, and perform the operation afterwards:

{{< code-func queries_test.go TestQueriesLock >}}

## Advanced filters

Filters can be further specified using method chaining.

### With

{{< api ecs Filter2.With >}} (and related methods) allow to specify components that the queried entities should possess,
but that are not used inside the query iteration:

{{< code-func queries_test.go TestQueriesWith >}}

`With` can also be called multiple times instead of specifying multiple components in one call:

{{< code-func queries_test.go TestQueriesWith2 >}}

### Without

{{< api ecs Filter2.Without >}} (and related methods) allow to specify components that the queried entities should *not* possess:

{{< code-func queries_test.go TestQueriesWithout >}}

As with `With`, `Without` can be called multiple times:

{{< code-func queries_test.go TestQueriesWithout2 >}}

### Exclusive

{{< api ecs Filter2.Exclusive >}} (and related methods) make the filter exclusive on the given components,
i.e. it excludes all other components:

{{< code-func queries_test.go TestQueriesExclusive >}}

### Optional

There is no `Optional` provided, as it would require an additional check in {{< api ecs Query2.Get >}} et al.
Instead, use {{< api ecs Map.Has >}}, {{< api ecs Map.Get >}} or similar methods in {{< api ecs Map2 >}} et al.:

{{< code-func queries_test.go TestQueriesOptional >}}

## Filter caching

Although queries are highly performant, a huge number of [archetypes](../architecture) (like hundreds or thousands) may cause a slowdown.
To prevent this slowdown, filters can be registered to the world's filter cache via
{{< api ecs Filter2.Register >}}:

{{< code-func queries_test.go TestQueriesCached >}}

Registration caches the matching tables. When a query or batch supplies a relation target,
Forge can narrow a large set of tables using the relation index.
A batch still checks targets fixed at registration. Do not depend on table traversal order.

When a registered filter is not required anymore, it can be unregistered with
{{< api ecs Filter2.Unregister >}}.
Registration and unregistration on the same goroutine leave open queries usable, even when a query's own filter is unregistered.
Finish iteration or call `Close` before changing the world's structure, including calling `Shrink`.
A deferred `Close` is safe after iteration. With `forge_debug`, trying to count, access or iterate a closed query panics.

## Parallel queries

Forge in general is not thread-safe (see chapter [Design](../design/), section [Limitations](../design#limitations)).
Separate goroutines can create independent queries from a shared, configured filter and check `World.IsLocked`.
Each query belongs to one goroutine. Keep the filter and registry unchanged until all readers have finished.
This includes avoiding registration, unregistration, batch creation and structural changes during parallel reads.
The lock check is a snapshot and cannot synchronize writers.
This is especially useful for two scenarios:

1. Parallel execution of logic/systems that handle distinct sets of entities.
1. Parallel execution inside a system, partitioning entities using [entity relations](../relations/).

For the second use case, a [stand-alone example](https://github.com/cafecito-games/forge/blob/main/examples/parallel_queries/main.go)
is available that demonstrates the approach.

It is the user's responsibility to avoid access to the same entities from parallel queries,
which could cause data races and performance degradation due to [false sharing](https://en.wikipedia.org/wiki/False_sharing).
For the two use cases given above, this is guaranteed because the parallel queries affect different [archetypes](../architecture) or relation sub-tables, respectively.

## Shared indexed reads

When several observers see the same entity, split the observers among workers.
The checked `Map1.Get` and `Map2.Get` methods can share a preconfigured map
and the same live handle. A missing component yields nil. Dead handles panic.

Finish registration, map construction and lazy initialization first. Synchronize
publication (for example, start the goroutines after setup). Freeze the world,
including registration, storage, all component values and reachable data such
as shared backing arrays and nested maps. Keep trackers outside this phase.
The lookups read the generation and column pointers without acquiring a lock.
A structural lock alone cannot synchronize component access.

Treat pointers as read-only within the phase. Write private output and join all
readers even on panic before changing the world. Do not extend this guarantee
to unchecked lookups or other methods. See `examples/multicore`.

## Typed ranges

`Filter0` through `Filter8` support `Ranges(size, dispatch, visit, relations...)`.
Each nonempty table is divided into contiguous partitions of at most `size`
rows (a positive integer). One query lock spans planning and synchronous
dispatch, including when more than 64 partitions are scheduled.

For example, with a configured `Filter1[int]`, an inline dispatcher looks like this.

```go
filter.Ranges(256, func(count int, run func(int)) {
    for i := range count {
        run(i)
    }
}, func(part int, rows ecs.Range1[int]) {
    for rows.Next() {
        *rows.Get()++
    }
})
```

Before launching workers, reserve private scratch slots for indices
`[0, count)`. Each index belongs to one partition for this call only.
Run every index exactly once on success. Exhausting each cursor visits all
matching rows once. Returning early skips the remaining rows of that
partition. Do not retain callbacks, cursors or component pointers.
Avoid shared indirect writes even when rows are disjoint.

A concurrent dispatcher must catch worker panics, stop issuing work, join
all started work and propagate the panic to the caller. The lock is then
released. Direct writes remain. Discard incomplete buffered output. See
`examples/multicore` for bounded dispatch that can run inline when saturated.
