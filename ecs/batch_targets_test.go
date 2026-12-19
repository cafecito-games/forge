package ecs

import "testing"

func TestShrinkCachedRelation(t *testing.T) {
	w := NewWorld()
	m := NewMap[ChildOf](w)
	p := w.NewEntity()
	f := NewFilter1[ChildOf](w).Register()
	fixed := NewFilter1[ChildOf](w).Relations(RelIdx(0, p)).Register()
	e := m.NewEntity(&ChildOf{}, p)
	w.RemoveEntity(e)
	w.Shrink()
	m.NewEntity(&ChildOf{}, w.NewEntity())
	q := f.Query()
	expectEqual(t, 1, q.Count())
	q.Close()
	q = fixed.Query()
	expectEqual(t, 0, q.Count())
	q.Close()
}

func TestBatchTargetMutations(t *testing.T) {
	for _, n := range []int{2, 128} {
		for _, mode := range []string{"scan", "cache", "fixed"} {
			w := NewWorld(16, 1)
			a, b := w.NewEntity(), w.NewEntity()
			m := NewMap2[ChildOf, ChildOf2](w)
			tag := NewMap[CompA](w)
			rel := NewMap[ChildOf2](w)
			f := NewFilter2[ChildOf, ChildOf2](w)
			if mode == "fixed" {
				f.Relations(RelIdx(0, a))
			}
			if mode != "scan" {
				f.Register()
			}
			var target, match, other Entity
			for range n {
				target = w.NewEntity()
				match = m.NewEntity(&ChildOf{}, &ChildOf2{}, RelIdx(0, a), RelIdx(1, target))
				other = m.NewEntity(&ChildOf{}, &ChildOf2{}, RelIdx(0, b), RelIdx(1, target))
			}
			batch := func() Batch {
				if mode == "fixed" {
					return f.Batch(RelIdx(1, target))
				}
				return f.Batch(RelIdx(1, target), RelIdx(0, a))
			}
			var seen []Entity
			record := func(e Entity) { seen = append(seen, e) }
			tag.AddBatchFn(batch(), func(e Entity, _ *CompA) { record(e) })
			tag.RemoveBatch(batch(), record)
			next := w.NewEntity()
			rel.SetRelationBatch(batch(), next, record)
			expectEqual(t, next, rel.GetRelation(match))
			expectEqual(t, target, rel.GetRelation(other))
			target = next
			w.RemoveEntities(batch(), record)
			expectSlicesEqual(t, []Entity{match, match, match, match}, seen)
			expectFalse(t, w.Alive(match))
			expectTrue(t, w.Alive(other))
			w.RemoveEntity(a)
			q := f.Query()
			if mode == "fixed" {
				expectEqual(t, 0, q.Count())
			} else {
				expectEqual(t, 2*n-1, q.Count())
			}
			q.Close()
			expectFalse(t, w.IsLocked())
		}
	}
}

func TestShrinkSameTarget(t *testing.T) {
	w := NewWorld()
	m := NewMap[ChildOf](w)
	p := w.NewEntity()
	w.RemoveEntity(m.NewEntity(&ChildOf{}, p))
	w.Shrink()
	child := m.NewEntity(&ChildOf{}, p)
	indexed := NewFilter1[ChildOf](w).Query(RelIdx(0, p))
	expectEqual(t, 1, indexed.Count())
	indexed.Close()
	q := NewFilter1[ChildOf](w).Query()
	expectEqual(t, 1, q.Count())
	q.Close()
	w.RemoveEntity(p)
	expectTrue(t, w.Alive(child))
	expectTrue(t, m.GetRelation(child).IsZero())
}
