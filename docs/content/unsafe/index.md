+++
title = 'Unsafe API'
type = "docs"
weight = 90
description = "Forge's unsafe, ID-based API."
+++
So far, we used the type-safe, generic API of Forge throughout.
However, there may be use cases where component types are not known at compile-time,
like serialization and de-serializations.
For these cases, Forge offers an unsafe, ID-based API.
It is accessible via {{< api ecs World.Unsafe >}}.

## Component IDs

Internally, each component type is mapped to an {{< api ecs ID >}}.
We don't see it in the generic API, but we can use it for more flexibility in the ID-based API.
IDs can be obtained by the function {{< api ecs ComponentID >}}.
If a component is not yet registered, it gets registered upon first use.

{{< code-func unsafe_test.go TestUnsafeIDs 0 4 >}}

## Creating entities

Entities are created with {{< api ecs Unsafe.NewEntity >}}, giving the desired component IDs:

{{< code-func unsafe_test.go TestUnsafeNewEntity 0 1 >}}

## Filters and queries

Filters and queries work similar to the generic API, but also component IDs instead of generics:

{{< code-func unsafe_test.go TestUnsafeQuery >}}

> [!IMPORTANT]
> Note the type casts! These are required because {{< api ecs UnsafeQuery.Get >}} returns an `unsafe.Pointer`
> to the underlying component storage.
> Extra care should be taken here, because this is a common source of bugs and the cast is not checked for the correct type.

## Component access

Components of entities can be accessed outside queries using {{< api ecs Unsafe.Get >}}/{{< api ecs Unsafe.Has >}}:

{{< code-func unsafe_test.go TestUnsafeGet 0 3 >}}

> [!IMPORTANT]
> Again, note the type cast! See above for details.

## Component operations

Components can be added and removed using methods of {{< api ecs Unsafe >}}:

{{< code-func unsafe_test.go TestUnsafeComponents >}}

## Restoring entities

Use `world.Unsafe().DumpEntities()` to save entity IDs, generations, live order and the recycling list.
Load the dump into a fresh or reset world with `world.Unsafe().LoadEntities(&dump)`, then restore components separately.
This deliberately restores saved handles, including relation targets. Discard handles from unrelated snapshots.
An empty dump is valid. Inconsistent counts, invalid reserved entries, duplicate IDs and broken free lists
cause a panic before the world changes.

The JSON representation of an entity must contain exactly two unsigned 32-bit integers in an array.
The binary format uses exactly eight bytes, with the ID followed by the generation in big-endian order.
Decoding errors leave the receiver unchanged. Decoding a handle does not establish that it is alive.

### Saving entities as JSON

Store entities in named fields of the types you save:

```go
type Targeting struct {
    Target ecs.Entity
    Range  float64
}
```

Avoid embedding {{< api ecs Entity >}} in a type that is saved as JSON.
The embedded entity promotes its {{< api ecs Entity.MarshalJSONTo >}} and {{< api ecs Entity.UnmarshalJSONFrom >}} methods,
which `encoding/json` prefers over `MarshalJSON` and `UnmarshalJSON`:

```go
type NamedEntity struct {
    ecs.Entity
    Name string
}

// Never called by encoding/json. NamedEntity is saved as [2,3] and Name is lost without an error.
func (n NamedEntity) MarshalJSON() ([]byte, error) { /* ... */ }
```

If a type must embed an entity, define `MarshalJSONTo` and `UnmarshalJSONFrom` on it instead.

## Limitations

Besides not being type-safe (i.e. you can cast to anything without an immediate error), the unsafe API has a few limitations:

- It is slower than the type-safe API.
- Newly added components can't be initialized directly.  
  {{< api ecs Unsafe.Get >}} must be used for initialization.
- There are currently no batch operations provided for the unsafe API.
