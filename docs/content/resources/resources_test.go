package resources

import (
	"testing"

	"github.com/cafecito-games/forge/ecs"
)

var world = ecs.NewWorld()

type Grid struct{}

func NewGrid(sx, sy int) Grid {
	return Grid{}
}

func TestAddResource(t *testing.T) {
	// Create a resource.
	var worldGrid Grid = NewGrid(100, 100)
	// Add it to the world.
	world.AddResource(&worldGrid)
}

func TestResourceWorld(t *testing.T) {
	// Get a resource from the world.
	grid := world.GetResource[Grid]()
	_ = grid
}

func TestResourceMapper(t *testing.T) {
	// In your system, create a resource mapper.
	// Store it permanently and reuse it for best performance.
	gridRes := world.Resource[Grid]()

	// Access the resource.
	grid := gridRes.Get()
	_ = grid
}

func TestResourceMapperAddRemove(t *testing.T) {
	// In your system, create a resource mapper.
	// Store it permanently and reuse it for best performance.
	gridRes := world.Resource[Grid]()

	// Check for existence of the resource.
	if gridRes.Has() {
		// Remove the resource if it exists.
		gridRes.Remove()
	} else {
		// Add a new one otherwise.
		grid := NewGrid(100, 100)
		gridRes.Add(&grid)
	}
}
