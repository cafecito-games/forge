package ecs

import (
	"fmt"
	stdslices "slices"
	"testing"
)

func TestSinceUnique(t *testing.T) {
	w := NewWorld(2)
	tr := NewChangeTracker[int](w, 8)
	m := NewMap[int](w)
	start := tr.Cursor()
	a := m.NewEntity(new(int))
	b := m.NewEntity(new(int))
	tr.Mark(a)
	mid := tr.Cursor()
	tr.Mark(b)
	m.Remove(b)
	w.RemoveEntity(a)
	fresh := m.NewEntity(new(int))
	m.Add(b, new(int))
	expectEqual(t, a.ID(), fresh.ID())
	prefix := Change{a, ChangeRefresh}
	for range 2 {
		got, next, ok := tr.SinceUnique(start, []Change{prefix})
		want := []Change{prefix, {a, ChangeRemove}, {b, ChangeRefresh}, {fresh, ChangeRefresh}}
		if !ok || next != tr.Cursor() || !stdslices.Equal(got, want) {
			t.Fatalf("unexpected changes %v", got)
		}
	}
	got, _, ok := tr.SinceUnique(mid, nil)
	if !ok || !stdslices.Equal(got, []Change{{b, ChangeRefresh}, {a, ChangeRemove}, {fresh, ChangeRefresh}}) {
		t.Fatalf("unexpected changes %v", got)
	}
	all, _, _ := tr.Since(start, nil)
	expectEqual(t, 8, len(all))
	tr.Mark(fresh)
	got, _, ok = tr.SinceUnique(start, []Change{prefix})
	expectEqual(t, false, ok)
	expectEqual(t, 1, len(got))
	w.Reset()
	_, _, ok = tr.SinceUnique(mid, nil)
	expectEqual(t, false, ok)
}

func BenchmarkUniqueChanges(b *testing.B) {
	const count = 512
	for _, stride := range []int{1, 16} {
		for _, writes := range []int{1, 5, 20} {
			for _, unique := range []bool{false, true} {
				b.Run(fmt.Sprintf("stride=%d/writes=%d/unique=%t", stride, writes, unique), func(b *testing.B) {
					w := NewWorld(count * stride)
					m := NewMap[[32]int](w)
					entities := make([]Entity, count)
					baseline := make(map[Entity][32]int, count)
					for i := range entities {
						entities[i] = m.NewEntity(new([32]int))
						baseline[entities[i]] = [32]int{}
						for range stride - 1 {
							w.NewEntity()
						}
					}
					tr := NewChangeTracker[[32]int](w, count*writes)
					from := tr.Cursor()
					for range writes {
						for _, e := range entities {
							tr.Mark(e)
						}
					}
					read := tr.Since
					if unique {
						read = tr.SinceUnique
					}
					scratch := make([]Change, 0, count*writes)
					changes, _, _ := read(from, scratch)
					for b.Loop() {
						changes, _, _ = read(from, scratch)
						for _, change := range changes {
							baseline[change.Entity] = *m.Get(change.Entity)
						}
					}
					b.ReportMetric(float64(len(changes)), "updates")
				})
			}
		}
	}

}

func TestUniqueCollisions(t *testing.T) {
	w := NewWorld(10)
	m := NewMap[int](w)
	a := m.NewEntity(new(int))
	w.NewEntities(2, nil)
	b := m.NewEntity(new(int))
	tr := NewChangeTracker[int](w, 4)
	for range 3 {
		start := tr.Cursor()
		for _, e := range []Entity{a, b, b, a} {
			tr.Mark(e)
		}
		changes, _, ok := tr.SinceUnique(start, nil)
		if !ok || !stdslices.Equal(changes, []Change{{a, ChangeRefresh}, {b, ChangeRefresh}}) {
			t.Fatalf("collisions changed results %v", changes)
		}
		expectEqual(t, 1, len(tr.log.collisions))
	}
}

func TestUniqueRelationAfterReset(t *testing.T) {
	type parent struct{ RelationMarker }
	w := NewWorld(1)
	tr := NewChangeTracker[parent](w, 4)
	m := NewMap[parent](w)
	w.Reset()
	target := w.NewEntity()
	before := tr.Cursor()
	child := m.NewEntity(new(parent), target)
	created, _, valid := tr.SinceUnique(before, nil)
	if !valid || !stdslices.Equal(created, []Change{{child, ChangeRefresh}}) {
		t.Fatalf("missing creation %v", created)
	}
	start := tr.Cursor()
	w.RemoveEntity(target)
	changes, _, ok := tr.SinceUnique(start, nil)
	if !ok || !stdslices.Equal(changes, []Change{{child, ChangeRefresh}}) {
		t.Fatalf("missing target change %v", changes)
	}
	tr.Close()
}
