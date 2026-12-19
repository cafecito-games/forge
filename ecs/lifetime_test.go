package ecs

import "testing"

func TestQueryAcrossUnregister(t *testing.T) {
	w := NewWorld()
	NewMap1[CompA](w).NewEntity(&CompA{})
	m := NewMap1[CompB](w)
	first, second := m.NewEntity(&CompB{}), m.NewEntity(&CompB{})
	a := NewFilter1[CompA](w).Register()
	b := NewFilter1[CompB](w).Register()
	q := b.Query()
	expectEqual(t, 2, q.Count())
	a.Unregister()
	expectEqual(t, 2, q.Count())
	expectEqual(t, first, q.EntityAt(0))
	expectTrue(t, q.Next())
	expectEqual(t, first, q.Entity())
	b.Unregister()
	for range 200 {
		NewFilter1[CompA](w).Register()
	}
	expectEqual(t, 2, q.Count())
	expectEqual(t, second, q.EntityAt(1))
	expectTrue(t, q.Next())
	expectEqual(t, second, q.Entity())
	expectFalse(t, q.Next())
	q.Close()
	expectFalse(t, w.IsLocked())
	b.Register()
	q = b.Query()
	expectTrue(t, q.Next())
	b.Unregister()
	q.Close()
	expectFalse(t, w.IsLocked())
}

func TestRegistrationLifetime(t *testing.T) {
	w := NewWorld()
	c := &w.storage.cache
	a := NewFilter0(w)
	for range 1000 {
		a.Register()
		a.Unregister()
	}
	expectEqual(t, 1, len(c.intPool.pool))
	a.Register()
	stale := a.filter
	a.Unregister()
	b := NewFilter0(w).Register()
	expectPanics(t, func() { c.unregister(&stale) })
	o := Observe(OnCreateEntity).Do(func(Entity) { _ = b.world }).Register(w)
	obs := w.storage.observers.observers[OnCreateEntity]
	o.Unregister(w)
	expectTrue(t, obs[0] == nil)
	o.Register(w)
	active, slots := c.filters, c.byID
	w.Reset()
	expectTrue(t, active[0] == nil && slots[0] == nil)
	expectTrue(t, obs[0] == nil)
	expectEqual(t, 0, len(c.intPool.pool))
	expectEqual(t, maxCacheID, b.filter.cache)
	NewFilter0(w).Register()
	expectPanics(t, func() { c.unregister(&stale) })
}

func TestObserverResetHighestEvent(t *testing.T) {
	w := NewWorld()
	o := Observe(OnRemoveRelations).Do(func(Entity) { t.Fatal("stale observer fired") }).Register(w)
	retained := w.storage.observers.observers[OnRemoveRelations]
	stale := *o
	w.Reset()
	expectTrue(t, retained[0] == nil)
	expectEqual(t, maxObserverID, o.id)
	other := Observe(OnRemoveRelations).Do(func(Entity) {}).Register(w)
	expectPanics(t, func() { stale.Unregister(w) })
	other.Unregister(w)
}

func TestCacheOutOfOrder(t *testing.T) {
	w := NewWorld()
	c := &w.storage.cache
	filters := make([]*Filter0, 129)
	for range 8 {
		for i := range filters {
			filters[i] = NewFilter0(w).Register()
		}
		for i := range filters {
			f := filters[(i*17)%len(filters)]
			id := f.filter.cache
			expectTrue(t, c.getEntry(id).filter == &f.filter)
			f.Unregister()
			expectTrue(t, c.byID[id] == nil)
		}
		expectEqual(t, len(filters), len(c.intPool.pool))
		expectEqual(t, 0, len(c.filters))
	}
}
