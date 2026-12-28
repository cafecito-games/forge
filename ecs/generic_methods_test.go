package ecs

import "testing"

func TestWorldGenericMethods(t *testing.T) {
	w := NewWorld()
	mapper := w.Map2[Position, Velocity]()
	entity := mapper.NewEntity(&Position{X: 1}, &Velocity{X: 2})
	other := w.Map[Position]().NewEntity(&Position{X: 3})

	query := w.Filter2[Position, Velocity]().Query()
	expectEqual(t, 1, query.Count())
	expectTrue(t, query.Next())
	expectEqual(t, entity, query.Entity())
	query.Close()

	all := w.Filter0().Query()
	expectEqual(t, 2, all.Count())
	all.Close()

	w.Exchange1[Heading]().Removes(C[Velocity]()).Exchange(entity, &Heading{})
	expectFalse(t, w.Map[Velocity]().Has(entity))
	expectTrue(t, w.Map[Heading]().Has(entity))
	expectTrue(t, w.Map[Position]().Has(other))
}

func TestWorldGenericResourceMethods(t *testing.T) {
	w := NewWorld()
	expectTrue(t, w.GetResource[Position]() == nil)

	position := &Position{X: 1}
	expectEqual(t, ResourceID[Position](w), w.AddResource(position))
	expectTrue(t, w.GetResource[Position]() == position)

	resource := w.Resource[Position]()
	expectTrue(t, resource.Get() == position)
	expectPanics(t, func() { w.AddResource(&Position{}) })
}

func TestLayoutBuilderSlotForMethod(t *testing.T) {
	w := NewWorld()
	builder := NewLayoutBuilder(w)
	slot := builder.SlotFor[Position]()
	expectPanics(t, func() { builder.SlotFor[Position]() })

	entity := builder.Build().NewEntityFn(func(row InitRow) {
		slot.Set(row, Position{X: 4})
	})
	expectEqual(t, 4.0, w.Map[Position]().Get(entity).X)
}
