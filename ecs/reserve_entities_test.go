package ecs

import (
	"math"
	"testing"
)

func TestReserveEntities(t *testing.T) {
	w := NewWorld(1)
	m := NewMap[int](w)
	m.Reserve(20)
	w.ReserveEntities(0)
	expectPanics(t, func() { w.ReserveEntities(-1) })
	expectPanics(t, func() { w.ReserveEntities(math.MaxInt) })
	first := m.NewEntity(new(int))
	ref := m.Borrow(first)
	*ref.Get() = 42
	second := w.NewEntity()
	w.RemoveEntity(second)
	type parent struct{ RelationMarker }
	rel := NewMap[parent](w)
	child := rel.NewEntity(new(parent), first)
	free := w.NewEntity()
	w.RemoveEntity(free)
	total := w.Stats().Entities.Total
	w.ReserveEntities(100)
	expectEqual(t, total, w.Stats().Entities.Total)
	expectEqual(t, 100+reservedEntities, w.Stats().Entities.Capacity)
	expectEqual(t, 42, *ref.Get())
	expectEqual(t, free.ID(), w.NewEntity().ID())
	w.RemoveEntity(first)
	expectEqual(t, Entity{}, rel.GetRelation(child))
	q := NewFilter0(w).Query()
	expectPanics(t, func() { w.ReserveEntities(200) })
	q.Close()
	w.Reset()
	w.ReserveEntities(150)
	expectEqual(t, 0, w.Stats().Entities.Total)
	w.NewEntity()
	w.ReserveEntities(200)
	w.NewEntity()
	expectEqual(t, false, w.Alive(child))
	expectEqual(t, false, w.Alive(second))
	w.Reset()
	w.Shrink()
	w.ReserveEntities(10)
	expectEqual(t, 200+reservedEntities, cap(w.storage.entities))
	expectEqual(t, 200+reservedEntities, cap(w.storage.isTarget))
}

func BenchmarkReserveEntities(b *testing.B) {
	const count = 10000
	for _, mode := range []string{"table", "table-and-index"} {
		b.Run(mode, func(b *testing.B) {
			var w *World
			for b.Loop() {
				w = NewWorld(32)
				m := NewMap[int](w)
				m.Reserve(count)
				if mode == "table-and-index" {
					w.ReserveEntities(count)
				}
				m.NewBatchFn(count, nil)
			}
			b.ReportMetric(float64(w.Stats().Entities.Capacity-reservedEntities), "index-slots")
		})
	}
}
