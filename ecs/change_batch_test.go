package ecs

import (
	stdslices "slices"
	"testing"
)

func TestMarkBatch(t *testing.T) {
	w := NewWorld()
	m := NewMap1[int](w)
	a, b := m.NewEntity(new(int)), m.NewEntity(new(int))
	tr := NewChangeTracker[int](w, 3)
	start := tr.Cursor()
	tr.MarkBatch(nil)
	expectEqual(t, start, tr.Cursor())
	tr.MarkBatch([]Entity{a, b, a})
	events, mid, ok := tr.Since(start, nil)
	expectTrue(t, ok)
	expectTrue(t, stdslices.Equal([]Change{{a, ChangeRefresh}, {b, ChangeRefresh}, {a, ChangeRefresh}}, events))
	unique, _, ok := tr.SinceUnique(start, nil)
	expectTrue(t, ok)
	expectTrue(t, stdslices.Equal(events[:2], unique))
	missing := w.NewEntity()
	expectPanics(t, func() { tr.MarkBatch([]Entity{b, missing, a}) })
	_, _, ok = tr.SinceUnique(start, nil)
	expectFalse(t, ok)
	events, after, ok := tr.Since(mid, nil)
	expectTrue(t, ok)
	expectTrue(t, stdslices.Equal([]Change{{b, ChangeRefresh}}, events))
	w.RemoveEntity(a)
	next := m.NewEntity(new(int))
	expectEqual(t, a.ID(), next.ID())
	expectPanics(t, func() { tr.MarkBatch([]Entity{next, a}) })
	events, _, ok = tr.SinceUnique(after, nil)
	expectTrue(t, ok)
	expectTrue(t, stdslices.Equal([]Change{{a, ChangeRemove}, {next, ChangeRefresh}}, events))
	tr.MarkBatch([]Entity{b, b, b, next, b})
	events, _, ok = tr.SinceUnique(after, nil)
	expectFalse(t, ok)
	expectEqual(t, 0, len(events))
	before := tr.Cursor()
	w.Reset()
	_, _, ok = tr.Since(before, nil)
	expectFalse(t, ok)
	tr.MarkBatch([]Entity{m.NewEntity(new(int))})
	tr.Close()
	expectPanics(t, func() { tr.MarkBatch(nil) })
}

func BenchmarkMarkBatch(b *testing.B) {
	w := NewWorld()
	m := NewMap1[int](w)
	rows := make([]Entity, 12000)
	for i := range rows {
		rows[i] = m.NewEntity(new(int))
	}
	tr := NewChangeTracker[int](w, len(rows)+1)
	b.Run("loop", func(b *testing.B) {
		for b.Loop() {
			for _, e := range rows {
				tr.Mark(e)
			}
		}
	})
	b.Run("batch", func(b *testing.B) {
		for b.Loop() {
			tr.MarkBatch(rows)
		}
	})
}
