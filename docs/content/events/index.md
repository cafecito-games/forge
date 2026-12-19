+++
title = 'Event system'
type = "docs"
weight = 80
description = "Forge's event system and observers."
+++
Forge provides an event system with observers that allow an application to react on events,
such as adding and removing components and entities.

Observers can [filter](#filters) for the events they are interested in, in several ways.
A callback function is executed for the affected entity whenever an observer's filter matches.

In addition to built-in lifecycle events like `OnCreateEntity` or `OnAddComponents`,
Forge supports [custom event types](#custom-events) that enable domain-specific triggers.
These events can be emitted manually and observed with the same filtering and callback mechanisms,
making them ideal for modeling interactions such as user input, synchronization, or game logic.

Observers are lightweight, composable, and follow the same declarative patterns as Forge’s [query](../queries/) system.
They provide fine-grained control over when and how logic is executed.
This design encourages a declarative, data-driven approach while maintaining performance and flexibility.

## Example

{{< code-func events_test.go TestEventsBasic >}}

## Event types

Observers are specific for different event types, and each observer can react only to one type.
See [below](#combining-multiple-types) for how to react on multiple different types.

- **OnCreateEntity** &mdash; Emitted after a new entity is created.  
- **OnRemoveEntity** &mdash; Emitted before an entity is removed.
- **OnAddComponents** &mdash; Emitted after components are added to an existing entity.
- **OnRemoveComponents** &mdash; Emitted before components are removed from an entity.
- **OnSetComponents** &mdash; Emitted after existing components are set from an entity.
- **OnAddRelations** &mdash; Emitted after relation targets are added to an entity.*
- **OnRemoveRelations** &mdash; Emitted before relation targets are removed from an entity.*

If multiple components are added/removed/set for an entity,
one event is emitted for the entire operation.

\* *Relation events are emitted when entities with relations are created or removed, when relation components are added or removed, as well as when targets are set without changing components.*

## Combining multiple types

Observers can be combined to react to multiple event types in a single callback function.
Below is a combination of observers to react on component addition as well as removal.
The callback is set up to be able to distinguish between these event types (if needed).

{{< code-func events_test.go TestCombineObservers >}}

## Filters

Observers filter for the components specified by their generic parameters.
Additional components can be specified using {{< api ecs Observer.For >}},
but these are not directly accessible in the callback.

Observers only trigger when all specified components (in parameters and in `For`)
are affected in a single operation.
For example, if an observer watches `Position` and `Velocity`,
both must be added or removed together for the observer to activate

Further, events can be filtered by the composition of the affected entity via
{{< api ecs Observer.With >}}, {{< api ecs Observer.Without >}} and {{< api ecs Observer.Exclusive >}}, just like [queries](../queries/).

**Examples** (leaving out observer registration):

Both observers are triggered when an entity with `Position` is created.
The first one has direct access to the component in the callback while the second does not:

{{< code-func events_test.go TestObserveCreate >}}

Both observers are triggered when an entity with `Position` as well as `Velocity` is created:

{{< code-func events_test.go TestObserve2Create >}}

An observer that is triggered when any entity is created, irrespective of its components:

{{< code-func events_test.go TestObserveCreateEmpty >}}

An observer that is triggered when a `Position` component is added to an existing entity:

{{< code-func events_test.go TestObserveAdd >}}

An observer that is triggered when a `Position` component is added to an entity
that has `Velocity`, but not `Altitude` (or rather, had before the operation):

{{< code-func events_test.go TestObserveAddWith >}}

## Event timing

The time an event is emitted relative to the operation it is related to depends on the event's type.
The observer callbacks are executed immediately by any emitted event.

Events for entity creation and for adding or setting components are emitted after the operation.
Hence, the new or changed components can be inspected in the observer's callback.
If emitted from individual operations, the world is in an [unlocked](../queries#world-lock) state when the callback is executed. Contrary, when emitted from a batch operation, the world is [locked](../queries#world-lock).

Events for entity or component removal are emitted before the operation.
This way, the entity or component to be removed can be inspected in the observer's callback.
In this case, the world is [locked](../queries#world-lock) when the callback is executed.

For [batch operations](../batch), all events are emitted before or after the entire batch, respectively.
For batch creation or addition, events are emitted after the potential batch callback
is executed for all entities, allowing to inspect the result.

Note that observer order is undefined. Observers are not necessarily triggered
in the same order as they were registered.

## Custom events

Custom events in Forge allow developers to define and emit their own event types,
enabling application-specific logic such as UI interactions, game state changes,
or other domain-specific triggers.
These events support the same filtering and observer mechanisms as built-in events.

Define custom event types using {{< api ecs EventRegistry.NewEventType >}}:

{{< code-func events_test.go TestNewEventType 0 8 >}}

Ideally, custom event types are stored as global variables of the applications.

Alteratively, if all custom events are defined in one place, constants can be used like this:

{{< code-func events_test.go TestNewEventTypeIota 0 6 >}}

Use custom events like this:

{{< code-func events_test.go TestEventEmit >}}

Observers might not be interested in components, or in more than one component.
This is also supported by custom events:

{{< code-func events_test.go TestEventClick >}}

Here, the event is created and emitted in a single expression.
However, it is recommended to store events after construction and to reuse them for `Emit`.
Reusing event instances is especially important for events with components,
as it avoids repeated lookups and improves runtime efficiency.
The overhead for component ID lookup is &approx;20ns per component.

For custom events, observer [filters](#filters) work exactly the same as for predefined events.
The components in the generic parameters of the observer, as well as those defined by `For`,
are matched against the components of the event.
`With`, `Without` and `Exclusive` are matched against the entity for which the event is emitted.

Note that custom events can also be emitted for the zero entity:

{{< code-func events_test.go TestEventZeroEntity >}}

## Tracking component changes

**Raw pointer writes are invisible until you call Mark.** Create a tracker once per
component of interest. Creation, addition, Set, removal and destruction use Forge's
existing events. Relation trackers also record target changes, including automatic
clearing when the target dies. Creating a relation can produce two events.

```go
positions := ecs.NewChangeTracker[Position](world, 4096)
defer positions.Close()
network, save := positions.Cursor(), positions.Cursor()
// Take both initial snapshots here.
positions.Edit(e, func(p *Position) { p.X++ })
// Alternatively, call positions.Mark(e) after writing through a mapper or query.
changes, next, complete := positions.Since(network, scratch[:0])
if !complete {
    rebuildNetworkSnapshot()
} else {
    for _, c := range changes {
        updateNetworkSnapshot(c.Entity, c.Kind)
    }
}
network = next // only after success, leaving save independent
```

Read between operations. Each mark or matching event consumes one ring entry
(8 bytes per entity handle). Repeated handles appear in event order with the
same current status. Re-read on ChangeRefresh and delete the full handle,
including generation, on ChangeRemove. Retry from the old cursor after failure.
Overflow or Reset requires a fresh snapshot. Tracking resumes automatically on Reset.
Serialize writes and reads, and create or close trackers outside observers and queries.

Keep visibility and ownership in your application. Newly visible entities need a snapshot
even when unchanged. For dense changes, scanning a query can cost less than tracking.

### Reading each changed entity once

If several systems mark the same entities before replication, use
`changes, next, complete := positions.SinceUnique(network, scratch[:0])`.
For each full entity handle it appends one change in first-event order, with
membership evaluated when you read. An old generation and a new occupant of
the same ID stay separate. A retry or a second reader can still use Since
to retrieve all events. Prefix entries already in scratch are left alone.

Every event still consumes ring space. SinceUnique reuses up to one additional
entity slot per ring entry plus a map for colliding IDs. Serialize calls on
the same tracker. Prefer Since for mostly distinct changes or cheap consumers.

Forge indexes component change logs by type. These internal subscriptions
do not count toward Stats().Observers. Relation targets still use an observer.

## Batched change marks

After workers join, call `tracker.MarkBatch(handles)` on the owner before
removing entities. This records each handle in order, including duplicates.
An empty batch is valid on an open tracker. A closed tracker panics. A dead
handle or missing component panics after recording the valid prefix.

`SinceUnique` reduces output, but repeated marks still consume history.
For final-state consumers that never sample within the phase, merge worker
slices in partition order and keep the first occurrence of each full handle
per tracker. Skip that work for disjoint, single-emission rows. Rebuild the
consumer baseline when history overflows. See `examples/multicore/dirty.go`.
