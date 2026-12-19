package ecs

import "testing"

func TestResetGenerationHistory(t *testing.T) {
	w := NewWorld(2)
	m := NewMap1[CompA](w)
	r := NewMap1[ChildOf](w)
	var dead []Entity
	for _, n := range []int{10, 1, 0, 5, 100} {
		previous := len(dead)
		for range n {
			e := m.NewEntity(&CompA{})
			w.RemoveEntity(e)
			dead = append(dead, e)
			expectFalse(t, w.Alive(Entity{e.id, e.gen + 1}))
			e = m.NewEntity(&CompA{})
			expectTrue(t, w.Alive(e))
			dead = append(dead, e)
		}
		for _, e := range dead[:previous] {
			expectFalse(t, w.Alive(e))
			expectPanics(t, func() { m.Get(e) })
		}
		w.Reset()
	}
	for range 100 {
		m.NewEntity(&CompA{})
	}
	for _, e := range dead {
		expectFalse(t, w.Alive(e))
		expectPanics(t, func() { m.Get(e) })
		expectPanics(t, func() { w.CopyEntity(e) })
		expectPanics(t, func() { w.RemoveEntity(e) })
		expectPanics(t, func() { r.NewEntity(&ChildOf{}, RelIdx(0, e)) })
	}
	for _, id := range []entityID{0, 1, ^entityID(0)} {
		expectFalse(t, w.Alive(Entity{id, ^uint32(0)}))
	}
}
