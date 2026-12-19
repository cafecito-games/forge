package ecs

import (
	"fmt"
	"math"
	"testing"
)

func TestLayoutBatch(t *testing.T) {
	w := NewWorld(1)
	b := NewLayoutBuilder(w)
	slot := SlotFor[*int](b)
	l := b.Build()
	m := NewMap[*int](w)
	tr := NewChangeTracker[*int](w, 10)
	first := l.NewEntityFn(nil)
	cur := tr.Cursor()
	expectPanics(t, func() { l.NewBatchFn(-1, nil) })
	expectPanics(t, func() { l.NewBatchFn(math.MaxInt, nil) })
	l.NewBatchFn(0, func(int, InitRow) { t.Fatal("empty batch") })
	var stale InitRow
	expectPanics(t, func() {
		l.NewBatchFn(4, func(i int, row InitRow) {
			slot.Set(row, &i)
			stale = row
			if i == 2 {
				w.NewEntity()
			}
		})
	})
	expectPanics(t, func() { slot.Set(stale, nil) })
	expectEqual(t, 1, w.Stats().Entities.Total)
	expectEqual(t, cur, tr.Cursor())
	expectEqual(t, (*int)(nil), *m.Get(first))
	calls := 0
	obs := Observe(OnCreateEntity).Do(func(e Entity) {
		expectEqual(t, 5, w.Stats().Entities.Used)
		if calls%2 == 0 {
			expectEqual(t, calls, **m.Get(e))
		} else {
			expectEqual(t, (*int)(nil), *m.Get(e))
		}
		calls++
	}).Register(w)
	l.NewBatchFn(4, func(i int, row InitRow) {
		expectEqual(t, 1, w.Stats().Entities.Used)
		expectPanics(t, func() { slot.Set(stale, nil) })
		stale = row
		if i%2 == 0 {
			slot.Set(row, &i)
		}
	})
	expectEqual(t, 4, calls)
	expectPanics(t, func() { slot.Set(stale, nil) })
	changes, _, ok := tr.Since(cur, nil)
	expectEqual(t, true, ok)
	expectEqual(t, 4, len(changes))
	obs.Unregister(w)
	w.RemoveEntity(changes[0].Entity)
	l.NewBatchFn(1, nil)
	w.Reset()
	Observe(OnCreateEntity).Do(func(Entity) { panic("observer") }).Register(w)
	expectPanics(t, func() { l.NewBatchFn(3, nil) })
	expectEqual(t, false, w.IsLocked())
	expectEqual(t, 3, w.Stats().Entities.Used)
}

func BenchmarkLayoutBatch(b *testing.B) {
	for _, width := range []int{8, 32, 64} {
		for _, batch := range []bool{false, true} {
			b.Run(fmt.Sprintf("width=%d/batch=%t", width, batch), func(b *testing.B) {
				const count = 1024
				w := NewWorld(count)
				l, setters := benchmarkLayout(w, width)
				init := func(row InitRow) {
					for _, set := range setters {
						set(row)
					}
				}
				initBatch := func(_ int, row InitRow) { init(row) }
				for b.Loop() {
					w.Reset()
					if batch {
						l.NewBatchFn(count, initBatch)
					} else {
						for range count {
							l.NewEntityFn(init)
						}
					}
				}
			})
		}
	}
}
