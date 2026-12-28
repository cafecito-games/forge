---
name: forge-ecs
description: Set up github.com/cafecito-games/forge/ecs in Go games and simulations, implement systems and queries, or audit existing Forge ECS projects for lifetime errors, locking, races and performance.
---

# Forge ECS

Work in the Go module that owns the simulation. Check `go version`, `go env GOMOD GOWORK`
and the project's imports. Respect pinned versions, workspace modules and local replacements.
Forge is an independent fork of Ark. Verify signatures against the selected version with
`go doc github.com/cafecito-games/forge/ecs.NewWorld` or the relevant symbol.
The [guide](https://cafecito-games.github.io/forge/) and
[examples](https://github.com/cafecito-games/forge/tree/main/examples) may be newer.

## Set up a project

Use Go 1.27 or later. For a new module, run `go mod init` with the project's module
path. If Forge is missing, run `go get github.com/cafecito-games/forge/ecs`
from that module. Add the import before running `go mod tidy`. Review module changes.

Forge leaves scheduling to the application. Connect systems to its update loop.
For a new project, this standalone smoke test should print `1` after two ticks.

```go
package main

import (
	"fmt"

	"github.com/cafecito-games/forge/ecs"
)

type Position struct{ X float64 }
type Velocity struct{ X float64 }

func main() {
	world := ecs.NewWorld()
	spawn := world.Map2[Position, Velocity]()
	moving := world.Filter2[Position, Velocity]()
	e := spawn.NewEntity(&Position{}, &Velocity{X: 0.5})

	for range 2 {
		q := moving.Query()
		for q.Next() {
			p, v := q.Get()
			p.X += v.X
		}
	}
	p, _ := spawn.Get(e)
	fmt.Println(p.X)
}
```

## Implement systems

- Keep mappers and filters with the system that owns them. Build them once per
  world before iteration. Use a fresh query each pass. A filter matches entities
  with additional components too. Use `With(ecs.C[Tag]())` for a required tag
  you do not read and `Without(ecs.C[Disabled]())` to exclude a tag.
- Use distinct named component types. A Go type alias shares the original
  component ID. Use resources for world-wide state. For efficient lookups by
  parent, embed `ecs.RelationMarker` first in a relation component such as
  `ChildOf` and pass `ecs.Rel[ChildOf](parent)` at creation and query time.
- Creating a query locks the world's structure. Mutate component fields in
  place. Collect handles with `q.Entity()` and apply spawns, removals, component
  additions/removals and relation target changes after **all** queries finish.
  Check callback lock rules too, especially observers triggered by batches.
- Running `Next()` to false closes the query. On early exit, call `q.Close()`
  or defer it in a short helper. A defer in the enclosing update function runs
  too late if structural work follows the loop. Never reuse a closed query.
- Store full `ecs.Entity` values with their owning world. IDs can be recycled.
  After removal or reset, check `world.Alive(e)` before using a retained handle.
  Reacquire component pointers after structural changes or table growth. Check
  for missing components when using a mapper on an arbitrary live entity.
- Store entities in named fields of types saved as JSON (`Target ecs.Entity`).
  Never rely on `MarshalJSON` or `UnmarshalJSON` in a struct that embeds
  `ecs.Entity`. `encoding/json` silently prefers the promoted `MarshalJSONTo`
  and `UnmarshalJSONFrom`, so only the entity is saved and other fields are lost.
- If using change trackers, mark direct pointer writes with `tracker.Mark(e)`
  or use `tracker.Edit`. Keep a cursor per consumer, rebuild the snapshot on
  incomplete history and advance the cursor only after successful processing.
- For parallel work, finish configuration first. Share a configured filter,
  give each worker its own query and partition conflicting reads and writes,
  including shared data behind slices and pointers. Join workers before changing
  structure or filter registration. `World.IsLocked` provides no synchronization
  for component data.

## Audit an existing project

For a review request, report findings before making any unrequested edits.
Trace world creation, system order, callbacks and cleanup across package boundaries.

1. Follow each query through early returns, breaks and nested calls. Identify
   the first structural operation that can run while it is open. Check queued
   operations for duplicate removals or handles invalidated by earlier commands.
2. Trace stored handles, pointers and column slices across ticks, resets and
   table moves. Compare filter requirements with actual component access.
   Check tracker consumers for missed writes and parallel systems for overlap.
3. Search for structs that embed `ecs.Entity`, directly or through another type,
   for example with ``grep -rnE '^[[:space:]]*\*?ecs\.Entity[[:space:]]*(`|//|$)' --include='*.go' .``.
   If such a type can reach JSON encoding, report lost fields as a data-loss bug,
   even when it defines `MarshalJSON`. Fix it with a named field. If embedding must
   stay, define `MarshalJSONTo` and `UnmarshalJSONFrom` on the outer type. Keep the
   existing JSON shape and verify a round trip against an existing save.
4. Inspect hot loops for repeated mapper/filter construction, random mapper
   lookups during iteration and repeated archetype moves. Consider query access,
   combined exchanges or batches. For many archetypes, benchmark registering
   frequently reused filters. Separate measured costs from hypotheses.
5. Run relevant package tests. Exercise early exits followed by a spawn and
   removal followed by ID reuse when testing lifetime fixes. Use
   `go test -tags forge_debug ./...` for extra checks and `go test -race ./...`
   for concurrency where supported. Compare representative benchmarks with
   `go test -bench . -benchmem` before claiming a speedup.

Report findings in severity order with file and line, triggering path, concrete
impact, smallest correction and a way to verify it. State what was tested and
what remains uncertain. If no defects are confirmed, say so.
