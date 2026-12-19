package ecs

import "testing"

func TestBorrow(t *testing.T) {
	w := NewWorld(1)
	m := NewMap1[int](w)
	other := NewMap[bool](w)
	single := NewMap[int](w)
	first := m.NewEntity(new(int))
	ref := m.Borrow(first)
	*ref.Get() = 42
	expectEqual(t, 42, *single.Borrow(first).Get())
	expectEqual(t, (*bool)(nil), other.Borrow(first).Get())
	other.NewEntity(new(bool))
	expectEqual(t, 42, *ref.Get())
	second := m.NewEntity(new(int))
	if isDebug {
		expectPanics(t, func() { ref.Get() })
	}
	expectEqual(t, 42, *m.Borrow(first).Get())
	ref = single.Borrow(second)
	*ref.Get() = 17
	w.RemoveEntity(first)
	if isDebug {
		expectPanics(t, func() { ref.Get() })
	}
	ref = m.Borrow(second)
	expectEqual(t, 17, *ref.Get())
	other.Add(second, new(bool))
	if isDebug {
		expectPanics(t, func() { ref.Get() })
	}
	ref = m.Borrow(second)
	expectEqual(t, 17, *ref.Get())
	other.Remove(second)
	if isDebug {
		expectPanics(t, func() { ref.Get() })
	}
	ref = m.Borrow(second)
	expectEqual(t, 17, *ref.Get())
	m.Remove(second)
	if isDebug {
		expectPanics(t, func() { ref.Get() })
	}
	m.Add(second, new(int))
	if isDebug {
		expectPanics(t, func() { ref.Get() })
	}
	ref = m.Borrow(second)
	w.RemoveEntity(second)
	fresh := m.NewEntity(new(int))
	expectEqual(t, second.ID(), fresh.ID())
	expectPanics(t, func() { m.Borrow(second) })
	if isDebug {
		expectPanics(t, func() { ref.Get() })
	}
	ref = m.Borrow(fresh)
	w.Reset()
	if isDebug {
		expectPanics(t, func() { ref.Get() })
	}
}

func BenchmarkBorrow(b *testing.B) {
	w := NewWorld(1)
	m := NewMap1[int](w)
	e := m.NewEntity(new(int))
	b.Run("pointer", func(b *testing.B) {
		p := m.Get(e)
		for b.Loop() {
			*p++
		}
	})
	b.Run("borrow", func(b *testing.B) {
		ref := m.Borrow(e)
		for b.Loop() {
			*ref.Get()++
		}
	})
	b.Run("mapper", func(b *testing.B) {
		for b.Loop() {
			*m.Get(e)++
		}
	})
}

func TestBorrowTableChanges(t *testing.T) {
	if !isDebug {
		t.Skip("requires forge_debug")
	}
	w := NewWorld(1)
	m := NewMap[int](w)
	e := m.NewEntity(new(int))
	extra := m.NewEntity(new(int))
	w.RemoveEntity(extra)
	ref := m.Borrow(e)
	w.Shrink()
	expectPanics(t, func() { ref.Get() })
	ref = m.Borrow(e)
	dump := w.Unsafe().DumpEntities()
	w.Reset()
	w.Unsafe().LoadEntities(&dump)
	m.Add(e, new(int))
	expectPanics(t, func() { ref.Get() })
	expectEqual(t, 0, *m.Borrow(e).Get())
	type parent struct{ RelationMarker }
	rel := NewMap[parent](w)
	child := rel.NewEntity(new(parent), e)
	before := rel.Borrow(child)
	w.RemoveEntity(e)
	expectPanics(t, func() { before.Get() })
	expectNotEqual(t, (*parent)(nil), rel.Borrow(child).Get())
}
