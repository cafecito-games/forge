package ecs

import (
	"fmt"
	stdslices "slices"
	"testing"
)

func TestLayoutAppendBatch(t *testing.T) {
	w := NewWorld(1)
	builder := NewLayoutBuilder(w)
	slot := SlotFor[int](builder)
	l := builder.Build()
	m := NewMap[int](w)
	prefix := l.NewEntityFn(nil)
	a, b := l.NewEntityFn(nil), l.NewEntityFn(nil)
	w.RemoveEntity(a)
	w.RemoveEntity(b)
	dst := make([]Entity, 1, 6)
	dst[0] = prefix
	values := []int{37, 11, 24, 95, 76}
	var observed []Entity
	Observe(OnCreateEntity).Do(func(e Entity) {
		expectEqual(t, true, w.IsLocked())
		expectEqual(t, 1+len(values), w.Stats().Entities.Used)
		expectEqual(t, values[len(observed)], *m.Get(e))
		observed = append(observed, e)
	}).Register(w)
	empty := l.AppendBatchFn(dst, 0, func(int, InitRow) { t.Fatal("empty batch") })
	expectEqual(t, len(dst), len(empty))
	expectEqual(t, cap(dst), cap(empty))
	expectEqual(t, &dst[0], &empty[0])
	got := l.AppendBatchFn(dst, len(values), func(i int, row InitRow) {
		expectEqual(t, 0, len(observed))
		slot.Set(row, values[i])
	})
	expectEqual(t, &dst[0], &got[0])
	expectEqual(t, prefix, got[0])
	expectEqual(t, len(values)+1, len(got))
	if !stdslices.Equal(observed, got[1:]) {
		t.Fatal("creation order differs from returned order")
	}
	for i, e := range got[1:] {
		expectEqual(t, values[i], *m.Get(e))
	}
	for i, old := range []Entity{b, a} {
		expectEqual(t, old.ID(), got[i+1].ID())
		expectNotEqual(t, old.Gen(), got[i+1].Gen())
	}
}

func TestLayoutAppendBatchFailure(t *testing.T) {
	w := NewWorld(1)
	builder := NewLayoutBuilder(w)
	slot := SlotFor[int](builder)
	l := builder.Build()
	first := l.NewEntityFn(nil)
	buf := [3]Entity{first, first, first}
	original := buf
	calls := 0
	obs := Observe(OnCreateEntity).Do(func(Entity) { calls++; panic("observer") }).Register(w)
	expectPanics(t, func() {
		l.AppendBatchFn(buf[:1], 2, func(i int, row InitRow) {
			slot.Set(row, i+1)
			if i == 1 {
				panic("initializer")
			}
		})
	})
	expectEqual(t, original, buf)
	expectEqual(t, 0, calls)
	expectEqual(t, 1, w.Stats().Entities.Total)
	expectPanics(t, func() { l.AppendBatchFn(buf[:1], 2, nil) })
	expectEqual(t, original, buf)
	expectEqual(t, 1, calls)
	expectEqual(t, 3, w.Stats().Entities.Used)
	expectEqual(t, false, w.IsLocked())
	obs.Unregister(w)
	got := l.AppendBatchFn(nil, 2, nil)
	expectEqual(t, 2, len(got))
	for _, e := range got {
		expectEqual(t, true, w.Alive(e))
	}
}

func TestLayoutAppendBatchAllocations(t *testing.T) {
	const count = 128
	w := NewWorld(count)
	b := NewLayoutBuilder(w)
	slot := SlotFor[int](b)
	l := b.Build()
	dst := make([]Entity, 0, count)
	allocs := testing.AllocsPerRun(100, func() {
		w.Reset()
		dst = l.AppendBatchFn(dst[:0], count, func(i int, row InitRow) { slot.Set(row, i) })
	})
	expectEqual(t, 0.0, allocs)
	expectEqual(t, count, len(dst))
}

func BenchmarkLayoutAppendBatch(b *testing.B) {
	const count = 1024
	for _, width := range []int{32, 64} {
		for _, mode := range []string{"single", "observer", "append"} {
			b.Run(fmt.Sprintf("%d/%s", width, mode), func(b *testing.B) {
				w := NewWorld(count)
				l, setters := benchmarkLayout(w, width)
				init := func(row InitRow) {
					for _, set := range setters {
						set(row)
					}
				}
				batch := func(_ int, row InitRow) { init(row) }
				dst := make([]Entity, 0, count)
				if mode == "observer" {
					Observe(OnCreateEntity).Do(func(e Entity) { dst = append(dst, e) }).Register(w)
				}
				all := NewFilter0(w).Batch()
				for b.Loop() {
					dst = dst[:0]
					switch mode {
					case "single":
						for range count {
							dst = append(dst, l.NewEntityFn(init))
						}
					case "observer":
						l.NewBatchFn(count, batch)
					case "append":
						dst = l.AppendBatchFn(dst, count, batch)
					}
					b.StopTimer()
					if len(dst) != count {
						b.Fatal("missing handles")
					}
					w.RemoveEntities(all, nil)
					b.StartTimer()
				}
			})
		}
	}
}
