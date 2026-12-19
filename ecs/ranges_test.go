package ecs

import (
	stdslices "slices"
	"sync"
	"testing"
)

func serialRanges(n int, run func(int)) {
	for i := range n {
		run(i)
	}
}

func TestRangeCoverage(t *testing.T) {
	w := NewWorld()
	m := NewMap2[int, ChildOf](w)
	first := w.NewEntity()
	for i := range 9 {
		target := first
		if i != 0 {
			target = w.NewEntity()
		}
		m.NewBatch(211+i, new(int), &ChildOf{}, RelIdx(1, target))
	}
	for _, cached := range []bool{false, true} {
		f := NewFilter2[int, ChildOf](w)
		if cached {
			f.Register()
		}
		var scratch [][]Entity
		dispatch := func(n int, run func(int)) {
			if n <= 64 || !w.IsLocked() {
				t.Fatal("expected many partitions under lock")
			}
			if cap(scratch) < n {
				scratch = make([][]Entity, n)
			}
			scratch = scratch[:n]
			var wg sync.WaitGroup
			for i := n - 1; i >= 0; i-- {
				wg.Go(func() { run(i) })
			}
			wg.Wait()
		}
		for _, rel := range [][]Relation{nil, {RelIdx(1, first)}, {RelIdx(1, first)}} {
			var want []Entity
			q := f.Query(rel...)
			for q.Next() {
				want = append(want, q.Entity())
			}
			f.Ranges(3, dispatch, func(i int, r Range2[int, ChildOf]) {
				slot := scratch[i][:0]
				for r.Next() {
					value, _ := r.Get()
					*value++
					slot = append(slot, r.Entity())
				}
				if len(slot) < 1 || len(slot) > 3 {
					t.Error("bad partition size")
				}
				scratch[i] = slot
			}, rel...)
			if !stdslices.Equal(want, stdslices.Concat(scratch...)) || w.IsLocked() {
				t.Fatal("coverage mismatch")
			}
		}
	}
}

func TestRangeLifetime(t *testing.T) {
	w := NewWorld()
	f := NewFilter0(w)
	f.Ranges(1, serialRanges, func(int, Range0) { t.Fatal("empty") })
	NewMap1[int](w).NewBatch(7, new(int))
	expectPanics(t, func() { f.Ranges(0, serialRanges, nil) })
	expectPanics(t, func() { f.Ranges(2, serialRanges, func(int, Range0) { panic("stop") }) })
	w.NewEntity()
	count := 0
	f.Ranges(3, serialRanges, func(_ int, r Range0) {
		expectPanics(t, func() { r.Entity() })
		if r.Next() {
			count++
		}
	})
	expectEqual(t, 4, count)
	wide := NewMap8[int, uint, float64, float32, bool, string, int8, int16](w)
	e := wide.NewEntity(new(int), new(uint), new(float64), new(float32), new(bool), new(string), new(int8), new(int16))
	calls := 0
	NewFilter8[int, uint, float64, float32, bool, string, int8, int16](w).Ranges(1, serialRanges, func(_ int, r Range8[int, uint, float64, float32, bool, string, int8, int16]) {
		calls++
		if !r.Next() || r.Entity() != e {
			t.Fatal("wrong wide row")
		}
		_, _, _, _, _, _, _, last := r.Get()
		*last = 42
		if r.Next() {
			t.Fatal("extra row")
		}
		expectPanics(t, func() { r.Get() })
	})
	expectEqual(t, 1, calls)
	expectEqual(t, int16(42), *NewMap1[int16](w).Get(e))
}

func TestRangeFixedRelations(t *testing.T) {
	w := NewWorld()
	m := NewMap2[int, ChildOf](w)
	first, second := w.NewEntity(), w.NewEntity()
	m.NewBatch(5, new(int), &ChildOf{}, RelIdx(1, first))
	m.NewBatch(7, new(int), &ChildOf{}, RelIdx(1, second))
	filter := NewFilter1[int](w).With(C[ChildOf]()).Relations(Rel[ChildOf](first)).Register()
	count := 0
	filter.Ranges(2, serialRanges, func(_ int, r Range1[int]) {
		for r.Next() {
			count++
		}
	})
	expectEqual(t, 5, count)
}
