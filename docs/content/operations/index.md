+++
title = 'Component operations'
type = "docs"
weight = 40
description = "Manipulating components."
+++

Components contain the data associated to your game or simulation entities.
This chapter explains how to manipulate them.
For general information on components, see section [Components](../concepts#components) in chapter [Concepts](../concepts).

## Component mappers

Component mappers {{< api ecs Map1 >}}, {{< api ecs Map2 >}} etc.
are helpers that allow to create entities with components,
to add components to entities, and to remove components from entities.
They are parametrized by the component types they handle.

{{< code-func operations_test.go TestComponentMapper >}}

In this example, the `2` in {{< api ecs NewMap2 >}} denotes the number of mapped components.
Unfortunately, this is required due to the limitations of Go's generics.

In addition to {{< api ecs Map1 >}}, {{< api ecs Map2 >}}, etc., there is {{< api ecs Map >}}.
It is a dedicated mapper for a single component and provides a few additional methods.

## Component access

Component mappers are also used to access components for specific entities:

{{< code-func operations_test.go TestComponentMapperGet 0 12 >}}

> [!IMPORTANT]
> The component pointers obtained should never be stored
> outside of the current context, as they are not persistent inside the world.

## Component exchange

Adding and removing components are relatively costly operations,
as entities and their components must be moved between [archetypes](../architecture).
It is most efficient to perform component additions and removals in a single operation,
instead of using multiple operations.

For that sake, Forge provides {{< api ecs Exchange1 >}}, {{< api ecs Exchange2 >}} etc.,
to do additions and removals in one go.
It adds the components given by the generics, and removes those specified with {{< api ecs Exchange2.Removes >}}.

{{< code-func operations_test.go TestExchange >}}

## Reusable spawn layouts

For a fixed set wider than Map12, let each subsystem declare its slots before building.

```go
builder := ecs.NewLayoutBuilder(world)
pos := ecs.SlotFor[Position](builder)
hp := ecs.SlotFor[Health](builder)
player := builder.Build()
e := player.NewEntityFn(func(row ecs.InitRow) {
    pos.Set(row, Position{X: x, Y: y})
    hp.Set(row, Health{Current: 100})
})
```

Build while the world is unlocked. The layout and slots survive Reset.
Duplicate types and relations panic. Only use slots from this builder during the callback.
Forge locks structural changes and keeps the new row out of queries until the callback returns.
Omitted components start at zero. A panic discards the row without firing observers.
On success, creation observers see the initialized entity.

## Checking temporary component references

Map and Map1 offer Borrow for code that calls helpers between accesses.

```go
ref := health.Borrow(e)
before := ref.Get().Current
runEffects(world)
if world.Alive(e) && health.Has(e) {
    ref = health.Borrow(e)
    ref.Get().Current = before - damage
}
```

Run with `-tags forge_debug` to diagnose stale calls to Get. Resizing a table
or removing any row invalidates every borrow from that table, even when your row
did not move. Ordinary writes and mutations of unrelated tables leave it valid.
Borrow panics for a dead entity. For a missing component, Get returns nil.

In regular builds Get returns the original pointer. Saving that pointer also
bypasses all later checks in debug builds. Re-borrow after structural work and
keep using normal synchronization for concurrent access.

## Reserving an exact component set

Call `creatures.Reserve(10_000)` on a mapper or layout before loading a known
population. The total includes existing rows. Component order is irrelevant,
and tables with additional components keep their own capacities. No entities
are created. The global entity index can still grow independently.

Reserve while unlocked. A smaller or repeated request leaves pointers valid.
Growth invalidates existing pointers and checked borrows in that table.
Reset retains the allocation and Shrink can reclaim it. Negative counts,
relation components and counts beyond the table growth limit (2³¹ rows or
a total table size above the platform maximum int) panic. These checks do not
guarantee available memory. A large allocation can exhaust the process.

### Reserving the entity index

For a known total population, reserve the index independently of component tables.

```go
world.ReserveEntities(50_000)
creatures.Reserve(40_000)
players.Reserve(10_000)
```

The index includes live entities and reusable IDs. Supply the total population,
excluding the two internal slots counted by Stats().Entities.Capacity.
Reserve while unlocked. This preserves component pointers, leaves all tables alone
and consumes no IDs. Reset and Shrink retain index space. Loading an entity dump
can replace the index. Choose a total that fits available memory.

### Choosing capacity when building a layout

When the population is known before the first spawn, use
`players := builder.BuildWithCapacity(1024)` after declaring the slots.
This allocates a new table at the larger of the world default and the requested
total in one step. It avoids allocating the default columns and immediately
replacing them. The entity index remains independent.

Zero works like Build. Existing tables follow the same rules as Layout.Reserve,
including when the same components were declared in a different order.
A larger request can invalidate pointers and checked borrows. Build while unlocked.
