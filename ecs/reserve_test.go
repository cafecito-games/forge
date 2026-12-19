package ecs

import (
	"math"
	"testing"
)

func TestReserve(t *testing.T) {
	w := NewWorld(2)
	m := NewMap2[int, *int](w)
	f := NewFilter2[int, *int](w).Register()
	created := 0
	Observe(OnCreateEntity).Do(func(Entity) { created++ }).Register(w)
	expectPanics(t, func() { m.Reserve(-1) })
	expectPanics(t, func() { m.Reserve(math.MaxInt) })
	NewMap1[int](w).Reserve(0)
	expectEqual(t, 1, len(w.Stats().Archetypes))
	m.Reserve(10)
	expectEqual(t, 0, created)
	stats := w.Stats()
	expectEqual(t, 0, stats.Entities.Total)
	expectEqual(t, 10, stats.Archetypes[1].Capacity)
	expectEqual(t, 0, stats.Archetypes[1].Size)
	value := 42
	p := &value
	e := m.NewEntity(&value, &p)
	NewMap3[int, *int, bool](w).NewEntity(&value, &p, new(bool))
	ptr, _ := m.Get(e)
	m.Reserve(10)
	m.Reserve(4)
	same, _ := m.Get(e)
	expectEqual(t, ptr, same)
	NewMap2[*int, int](w).Reserve(32)
	a, b := m.Get(e)
	expectEqual(t, value, *a)
	expectEqual(t, p, *b)
	stats = w.Stats()
	expectEqual(t, 3, len(stats.Archetypes))
	expectEqual(t, 32, stats.Archetypes[1].Capacity)
	expectEqual(t, 1, stats.Archetypes[1].Size)
	expectEqual(t, 2, stats.Archetypes[2].Capacity)
	q := f.Query()
	expectPanics(t, func() { m.Reserve(64) })
	count := 0
	for q.Next() {
		count++
	}
	expectEqual(t, 2, count)
	expectEqual(t, 2, created)
	expectPanics(t, func() { NewMap[struct{ RelationMarker }](w).Reserve(5) })
	builder := NewLayoutBuilder(w)
	SlotFor[int](builder)
	SlotFor[*int](builder)
	builder.Build().Reserve(45)
	w.Reset()
	expectEqual(t, 45, w.Stats().Archetypes[1].Capacity)
	w.Shrink()
	expectEqual(t, 2, w.Stats().Archetypes[1].Capacity)
}

func BenchmarkReserve(b *testing.B) {
	const count = 10000
	for _, mode := range []string{"small", "large", "targeted"} {
		for _, load := range []string{"batch", "incremental"} {
			b.Run(mode+"/"+load, func(b *testing.B) {
				initial := 32
				if mode == "large" {
					initial = count
				}
				var w *World
				growths := 0
				for b.Loop() {
					w = NewWorld(initial)
					m := NewMap2[int, bool](w)
					NewMap3[int, bool, [512]byte](w).NewEntityFn(nil)
					if mode == "targeted" {
						m.Reserve(count)
					}
					if load == "batch" {
						m.NewBatchFn(count, nil)
					} else {
						growths = 0
						capacity := uint32(initial)
						if mode == "targeted" {
							capacity = count
						}
						for range count {
							e := m.NewEntityFn(nil)
							current := w.storage.tables[w.storage.entities[e.id].table].cap
							if current > capacity {
								growths++
								capacity = current
							}
						}
					}
				}
				stats := w.Stats()
				b.ReportMetric(float64(stats.Archetypes[1].Capacity), "wide-rows")
				b.ReportMetric(float64(stats.Archetypes[2].Capacity), "hot-rows")
				b.ReportMetric(float64(stats.Memory), "retained-B")
				if load == "incremental" {
					b.ReportMetric(float64(growths), "growths")
				}
			})
		}
	}
}

func TestReserveLayout(t *testing.T) {
	w := NewWorld(1)
	b := NewLayoutBuilder(w)
	slot := SlotFor[int](b)
	layout := b.Build()
	m := NewMap[int](w)
	tr := NewChangeTracker[int](w, 1)
	cursor := tr.Cursor()
	expectPanics(t, func() {
		layout.NewEntityFn(func(row InitRow) {
			slot.Set(row, 99)
			layout.Reserve(10)
		})
	})
	e := layout.NewEntityFn(nil)
	ref := m.Borrow(e)
	expectEqual(t, 0, *ref.Get())
	layout.Reserve(10)
	if isDebug {
		expectPanics(t, func() { ref.Get() })
	}
	ref = m.Borrow(e)
	m.Reserve(10)
	m.Reserve(1)
	expectEqual(t, 0, *ref.Get())
	changes, _, ok := tr.Since(cursor, nil)
	expectEqual(t, true, ok)
	expectEqual(t, 1, len(changes))
	expectEqual(t, Change{e, ChangeRefresh}, changes[0])
}
