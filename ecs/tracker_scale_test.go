package ecs

import (
	"fmt"
	"testing"
)

func trackGroup[T any](w *World) {
	NewChangeTracker[[0]T](w, 64)
	NewChangeTracker[[1]T](w, 64)
	NewChangeTracker[[2]T](w, 64)
	NewChangeTracker[[3]T](w, 64)
	NewChangeTracker[[4]T](w, 64)
	NewChangeTracker[[5]T](w, 64)
	NewChangeTracker[[6]T](w, 64)
	NewChangeTracker[[7]T](w, 64)
}

func BenchmarkTrackedTypes(b *testing.B) {
	for _, n := range []int{0, 1, 8, 32, 64} {
		w := NewWorld(1)
		m := NewMap[[1][1]byte](w)
		if n == 1 {
			NewChangeTracker[[1][1]byte](w, 64)
		}
		for i, group := range []func(*World){trackGroup[[1]byte], trackGroup[[2]byte], trackGroup[[3]byte], trackGroup[[4]byte], trackGroup[[5]byte], trackGroup[[6]byte], trackGroup[[7]byte], trackGroup[[8]byte]} {
			if (i+1)*8 > n {
				break
			}
			group(w)
		}
		v := [1][1]byte{}
		b.Run(fmt.Sprintf("set/%d", n), func(b *testing.B) {
			e := m.NewEntity(&v)
			for b.Loop() {
				m.Set(e, &v)
			}
			w.RemoveEntity(e)
		})
		b.Run(fmt.Sprintf("spawn-remove/%d", n), func(b *testing.B) {
			for b.Loop() {
				e := m.NewEntity(&v)
				w.RemoveEntity(e)
			}
		})
	}
}

func TestTrackerDispatch(t *testing.T) {
	w := NewWorld(2)
	a := NewChangeTracker[int](w, 12)
	b := NewChangeTracker[int](w, 12)
	other := NewChangeTracker[bool](w, 12)
	m := NewMap[int](w)
	first, second, third := a.Cursor(), b.Cursor(), other.Cursor()
	calls := 0
	o := Observe(OnSetComponents).Do(func(Entity) { calls++ }).Register(w)
	e := m.NewEntity(new(int))
	m.Set(e, new(int))
	o.Unregister(w)
	m.Set(e, new(int))
	expectEqual(t, 1, calls)
	for _, pair := range []struct {
		tr  *ChangeTracker[int]
		cur ChangeCursor
	}{{a, first}, {b, second}} {
		got, _, ok := pair.tr.Since(pair.cur, nil)
		expectEqual(t, true, ok)
		expectEqual(t, 3, len(got))
	}
	expectEqual(t, third, other.Cursor())
	a.Close()
	w.Reset()
	after := b.Cursor()
	e = m.NewEntity(new(int))
	o.Register(w)
	m.Set(e, new(int))
	got, _, ok := b.Since(after, nil)
	expectEqual(t, true, ok)
	expectEqual(t, 2, len(got))
	b.Close()
	other.Close()
	m.Set(e, new(int))
	expectEqual(t, 3, calls)
	o.Unregister(w)
	expectEqual(t, false, w.storage.observers.HasObservers(OnSetComponents))
}

func TestTrackerHighID(t *testing.T) {
	if maskTotalBits <= 64 {
		t.Skip("one mask word")
	}
	w := NewWorld(1)
	for _, group := range []func(*World){trackGroup[[1]byte], trackGroup[[2]byte], trackGroup[[3]byte], trackGroup[[4]byte], trackGroup[[5]byte], trackGroup[[6]byte], trackGroup[[7]byte], trackGroup[[8]byte]} {
		group(w)
	}
	tr := NewChangeTracker[int](w, 2)
	cur := tr.Cursor()
	m := NewMap[int](w)
	m.NewBatch(2, new(int))
	got, _, ok := tr.Since(cur, nil)
	expectEqual(t, true, ok)
	expectEqual(t, 2, len(got))
}
