# Forge

Forge is an archetype-based Entity Component System (ECS) for Go games and simulations.
Store components in typed tables, query matching entities, and run systems in your own update loop.
The core library uses only the Go standard library.

[Quickstart](#usage) · [Examples](examples/) · [API reference](https://pkg.go.dev/github.com/cafecito-games/forge/ecs) · [Changelog](CHANGELOG.md)

## Installation

```sh
go get github.com/cafecito-games/forge/ecs
```

## Usage

This example creates 1,000 entities and updates their positions using their velocities.

```go
package main

import (
	"math/rand/v2"
	"github.com/cafecito-games/forge/ecs"
)

// Position component
type Position struct {
	X, Y float64
}

// Velocity component
type Velocity struct {
	DX, DY float64
}

func main() {
	// Create a new World
	world := ecs.NewWorld()

	// Create a component mapper
	// Save mappers permanently and re-use them for best performance
	mapper := ecs.NewMap2[Position, Velocity](world)

	// Create entities with components
	for range 1000 {
		_ = mapper.NewEntity(
			&Position{X: rand.Float64() * 100, Y: rand.Float64() * 100},
			&Velocity{DX: rand.NormFloat64(), DY: rand.NormFloat64()},
		)
	}

	// Create a filter
	// Save filters permanently and re-use them for best performance
	filter := ecs.NewFilter2[Position, Velocity](world)

	// Time loop
	for range 5000 {
		// Get a fresh query and iterate it
		query := filter.Query()
		for query.Next() {
			// Component access through the Query
			pos, vel := query.Get()
			// Update component fields
			pos.X += vel.DX
			pos.Y += vel.DY
		}
	}
}
```

## Migrating from Ark

Replace `github.com/mlange-42/ark/ecs` with `github.com/cafecito-games/forge/ecs` in your imports.
The package name stays `ecs`, so calls such as `ecs.NewWorld()` stay the same.
Use the build tags `forge_debug` and `forge_tiny` in place of `ark_debug` and `ark_tiny`.
Update any integrations that depend on Ark types before passing them Forge values.

## Development

Use Go 1.26.x, Task 3 and golangci-lint 2.11 to match CI. The library supports Go 1.24 and later.
On Linux the Ebitengine example also requires the X11, OpenGL and ALSA development packages listed in [PR Checks](.github/workflows/pr-checks.yml).

- `task ci` runs the Go checks used on pull requests and pushes to main.
- `task generate` updates the generated ECS code after editing templates.
- `task bench` runs benchmarks locally. Use `task bench -- -tags forge_tiny` for the tiny build.
- `goreleaser release --snapshot --clean` builds a local source archive and checksums.

## Releases

Run **Actions → Release** and choose patch, minor or major. The workflow increments the latest published stable release, starting at `v0.0.0`, and tags the verified commit from main. Pushing a Forge version tag directly also starts verification and publication. The Go module is available by tag. GitHub Releases also includes a source archive and checksums.

This fork shares its history with Ark. Push individual Forge tags only. A bulk tag push would publish Ark's version history under Forge.

Run **Actions → Documentation** to build the guide with fresh benchmark results. Runs from main also update the `gh-pages` branch.

## Origins and licensing

Forge is an independent fork of [Ark v0.8.4](https://github.com/mlange-42/ark/tree/v0.8.4)
by Martin Lange and contributors ([original publication](https://doi.org/10.5281/zenodo.14994239)).
The source and documentation are available under your choice of the
[MIT license](LICENSE-MIT) or [Apache License 2.0](LICENSE-APACHE).
