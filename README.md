<div align="center">

<img src="docs/static/images/logo.svg" width="120" alt="Forge logo">

# Forge

**A fast, type-safe Entity Component System for Go games and simulations.**

[![Go Reference](https://pkg.go.dev/badge/github.com/cafecito-games/forge/ecs.svg)](https://pkg.go.dev/github.com/cafecito-games/forge/ecs)
[![PR Checks](https://github.com/cafecito-games/forge/actions/workflows/pr-checks.yml/badge.svg?branch=main)](https://github.com/cafecito-games/forge/actions/workflows/pr-checks.yml)
[![Go 1.27+](https://img.shields.io/badge/Go-1.27%2B-00ADD8?logo=go&logoColor=white)](go.mod)
[![License: MIT or Apache 2.0](https://img.shields.io/badge/license-MIT%20%7C%20Apache--2.0-blue)](#origins-and-licensing)

[User guide](https://cafecito-games.github.io/forge/) ·
[Quickstart](#quickstart) ·
[Differences from Ark](#differences-from-ark) ·
[Examples](examples/) ·
[API reference](https://pkg.go.dev/github.com/cafecito-games/forge/ecs) ·
[Changelog](CHANGELOG.md)

</div>

Forge stores components in typed archetype tables, so a query walks tightly packed memory instead of chasing pointers.
You define components as plain Go structs, query the entities that have them, and run your systems in your own update loop.

## Features

- **Type-safe generic API.** Component types are checked at compile time, with no reflection and no type assertions.
- **Archetype storage.** Entities with the same components sit together in memory, which keeps iteration cache-friendly.
- **[Entity relationships](https://cafecito-games.github.io/forge/relations/).** Model hierarchies and links between entities, and query by relation target.
- **[Batch operations](https://cafecito-games.github.io/forge/batch/).** Create, change or remove many entities in one call.
- **[Events and observers](https://cafecito-games.github.io/forge/events/).** React to entity and component changes, or emit your own event types.
- **[Resources](https://cafecito-games.github.io/forge/resources/).** Keep world-wide singletons such as the current tick or a spatial grid.
- **[Unsafe API](https://cafecito-games.github.io/forge/unsafe/).** Work with component IDs when types are only known at runtime, as in serialization.
- **Deterministic iteration.** Queries visit entities in a reproducible order.
- **No dependencies.** The core library uses only the Go standard library.

Forge has no built-in systems or scheduler. It is the data store and query engine, and the update loop stays yours.

## Installation

```sh
go get github.com/cafecito-games/forge/ecs
```

Forge requires Go 1.27 or later.

## AI agent skill

The [Forge ECS skill](skills/forge-ecs/SKILL.md) helps coding agents set up Forge,
write systems and review existing Go projects for correctness and performance.

From your project's root, install it with [Vercel Skills](https://github.com/vercel-labs/skills) and select your agent when prompted.

```sh
npx skills add cafecito-games/forge --skill forge-ecs
```

For example, ask your agent to “Use forge-ecs to audit our update loop for open queries and stale component pointers. Show the affected lines and suggest fixes.”

## Quickstart

This program creates 1,000 entities and moves each one by its velocity for 5,000 steps.

```go
package main

import (
	"math/rand/v2"

	"github.com/cafecito-games/forge/ecs"
)

type Position struct {
	X, Y float64
}

type Velocity struct {
	DX, DY float64
}

func main() {
	world := ecs.NewWorld()

	// Mappers create entities and access their components.
	// Create a mapper once and reuse it.
	mapper := world.Map2[Position, Velocity]()

	for range 1000 {
		_ = mapper.NewEntity(
			&Position{X: rand.Float64() * 100, Y: rand.Float64() * 100},
			&Velocity{DX: rand.NormFloat64(), DY: rand.NormFloat64()},
		)
	}

	// Filters are also built once and reused. Each query is a fresh, single-use iterator.
	filter := world.Filter2[Position, Velocity]()

	for range 5000 {
		query := filter.Query()
		for query.Next() {
			position, velocity := query.Get()
			position.X += velocity.DX
			position.Y += velocity.DY
		}
	}
}
```

## Learn more

| To do this | Read |
| --- | --- |
| Understand worlds, entities and components | [Concepts](https://cafecito-games.github.io/forge/concepts/) |
| Filter and iterate entities | [Filters and queries](https://cafecito-games.github.io/forge/queries/) |
| Add, remove and exchange components | [Component operations](https://cafecito-games.github.io/forge/operations/) |
| Get the most speed out of Forge | [Performance tips](https://cafecito-games.github.io/forge/performance/) |
| See what typical operations cost | [Benchmarks](https://cafecito-games.github.io/forge/benchmarks/) |
| Look something up quickly | [Cheat sheet](https://cafecito-games.github.io/forge/cheatsheet/) |
| Learn how Forge works inside | [Architecture](https://cafecito-games.github.io/forge/architecture/) |

The [examples](examples/) are runnable programs. They include a [system scheduler](examples/systems/main.go), [parallel queries](examples/parallel_queries/main.go) and a small [Ebitengine game](examples/ebitengine/).

## Differences from Ark

Forge is an independent fork of [Ark v0.8.4](https://github.com/mlange-42/ark/tree/v0.8.4).
It keeps Ark's archetype storage and generic ECS API while changing how it handles entity lifetimes, queries and saved worlds.

- **Entity lifetime.** After `World.Reset`, reusing an ID gives it a new generation, so old handles stay dead.
  `World.Alive` rejects reserved, free and out-of-range IDs. `World.CopyEntity` panics on a dead handle.
- **Query lifetime.** Open queries keep their matching tables even if you unregister their filter.
  Finish iteration or call `Close` before `World.Shrink`, which now panics while a query is open.
- **Parallel queries.** `World.IsLocked` reads the lock state atomically. Separate queries can share a configured filter.
  You still need to coordinate writes and structural changes.
- **Serialization.** Entity JSON must contain exactly two unsigned 32-bit integers.
  `Unsafe.LoadEntities` validates the entire dump before changing the world and intentionally restores saved generations.
  Store entities in named fields of types you save as JSON. If a struct embeds `ecs.Entity`, `encoding/json` ignores
  the struct's own `MarshalJSON` and `UnmarshalJSON`, and its other fields are silently lost.
  See [Saving entities as JSON](https://cafecito-games.github.io/forge/unsafe/#saving-entities-as-json).
- **Performance.** Forge stores generations in the entity index, recycles filter and observer IDs, and uses
  relation indexes to narrow large cached queries and batches. Queries with one dynamic target avoid a heap allocation.

See the [changelog](CHANGELOG.md) for individual fixes and the [benchmark report](benchmark/forge-pass.md)
for measurements against an earlier Forge revision.

## Migrating from Ark

Change the import path and the build tags. The package name stays `ecs`, so calls such as `ecs.NewWorld()` do not change.

| | Ark v0.8.4 | Forge |
| --- | --- | --- |
| Minimum Go version | 1.24 | 1.27 |
| Import path | `github.com/mlange-42/ark/ecs` | `github.com/cafecito-games/forge/ecs` |
| Debug build tag | `ark_debug` | `forge_debug` |
| Tiny build tag | `ark_tiny` | `forge_tiny` |

Tools and integrations built for Ark use Ark's types. Update them before you pass them Forge values.

## Contributing

[Open an issue](https://github.com/cafecito-games/forge/issues) to report a bug or suggest an improvement.
To work on Forge itself, see [CONTRIBUTING.md](CONTRIBUTING.md) for the toolchain, the `task` commands and the release process.

## Origins and licensing

Forge is an independent fork of [Ark v0.8.4](https://github.com/mlange-42/ark/tree/v0.8.4)
by Martin Lange and contributors ([original publication](https://doi.org/10.5281/zenodo.14994239)).
The source and documentation are available under your choice of the
[MIT license](LICENSE-MIT) or [Apache License 2.0](LICENSE-APACHE).
