package ecs

import (
	"sync"
	"testing"
)

func TestParallelSharedFilter(t *testing.T) {
	w := NewWorld(8)
	m := NewMap1[ChildOf](w)
	var targets, children []Entity
	for range 8 {
		p := w.NewEntity()
		targets = append(targets, p)
		children = append(children, m.NewEntity(&ChildOf{}, RelIdx(0, p)))
	}
	for _, cached := range []bool{false, true} {
		f := NewFilter1[ChildOf](w)
		if cached {
			f.Register()
		}
		var wg sync.WaitGroup
		for i, p := range targets {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for range 100 {
					q := f.Query(RelIdx(0, p))
					if !w.IsLocked() || q.Count() != 1 || q.EntityAt(0) != children[i] || !q.Next() || q.Entity() != children[i] || q.GetRelation(0) != p || q.Next() {
						t.Error("wrong query result")
					}
					q.Close()
				}
			}()
		}
		wg.Wait()
		expectFalse(t, w.IsLocked())
	}
}

func TestQueryDiagnostics(t *testing.T) {
	w := NewWorld()
	m := NewMap1[ChildOf](w)
	m.NewEntity(&ChildOf{}, RelIdx(0, w.NewEntity()))
	q := NewFilter1[ChildOf](w).Query()
	expectPanics(t, func() { w.Shrink() })
	expectPanics(t, func() { w.Reset() })
	if isDebug {
		expectPanics(t, func() { q.GetRelation(0) })
	}
	q.Close()
	q.Close()
	if !isDebug {
		return
	}
	expectPanics(t, func() { q.NextTable() })
	expectPanics(t, func() { q.Count() })
	expectPanics(t, func() { q.EntityAt(0) })
	u := NewUnsafeFilter(w).Query()
	expectPanics(t, func() { u.IDs() })
	u.Close()
	expectPanics(t, func() { u.Count() })
	expectPanics(t, func() { u.EntityAt(0) })
}
