+++
title = 'Batch operations'
type = "docs"
weight = 70
description = "Forge's queries and filters."
+++

In an [archetype](../architecture)-based ECS, creation and removal of entities or components are relatively costly operations.
For these operations, Forge provides batched versions.
This allows to create or manipulate a large number of entities much faster than one by one.
Most batch methods come in two flavors. A "normal" one, and one that runs a callback function on each affected entity.

## Creating entities

Entity creation is probably the most common use case for batching.
When the number of similar entities that are to be created is known,
creation can be batched with {{< api ecs Map2.NewBatch >}} et al.:

{{< code-func batch_test.go TestNewBatch >}}

{{< api ecs Map2.NewBatchFn >}} can be used for more flexible initialization:

{{< code-func batch_test.go TestNewBatchFn >}}

The callback is called for each created entity, allowing to set individual values.

## Components

Components can be added, removed or exchanged in batch operations.
For these operations, {{< api ecs Map2 >}}, {{< api ecs Exchange2 >}} etc.
provide batch versions of the respective methods.
Component batch operations take an {{< api ecs Batch >}} filter as an argument to determine the affected entities:

{{< code-func batch_test.go TestBatchComponents >}}

## Removing entities

Entities can be removed in batches using {{< api ecs World.RemoveEntities >}}:

{{< code-func batch_test.go TestRemoveEntities >}}

## Batch spawning with a layout

Declare slots once and initialize the final table directly.

{{< code-func batch_test.go TestLayoutBatch >}}

Each row is valid only for its own callback. The world stays structurally locked.
Until all callbacks return, queries see only the old population. An initializer
panic clears pending rows, consumes no IDs and fires no events. Capacity growth
and side effects in your own code remain. Creation observers see the whole batch.
If an observer panics, the entities stay committed and later observers may not run.

### Collecting committed handles

Use {{< api ecs Layout.AppendBatchFn >}} to match input records to their entities
without installing an observer or running another query.

{{< code-func batch_test.go TestAppendBatch >}}

The new handles follow input order, even when Forge reuses IDs. Pass a slice
with enough spare capacity to reuse its backing array. To preserve an existing
prefix, pass the full slice and read the new handles starting at its previous length.
Forge appends only after all creation observers return. A panic leaves the
destination untouched by Forge, with the same commit rules as NewBatchFn.
