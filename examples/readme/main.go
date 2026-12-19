// The minimal example from the README,
// for automatic testing by the GitHub CI.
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
	mapper := ecs.NewMap2[Position, Velocity](world)

	for range 1000 {
		_ = mapper.NewEntity(
			&Position{X: rand.Float64() * 100, Y: rand.Float64() * 100},
			&Velocity{DX: rand.NormFloat64(), DY: rand.NormFloat64()},
		)
	}

	// Filters are also built once and reused. Each query is a fresh, single-use iterator.
	filter := ecs.NewFilter2[Position, Velocity](world)

	for range 5000 {
		query := filter.Query()
		for query.Next() {
			position, velocity := query.Get()
			position.X += velocity.DX
			position.Y += velocity.DY
		}
	}
}
