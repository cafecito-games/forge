package main

import (
	"github.com/cafecito-games/forge/ecs"
	"runtime"
	"sync/atomic"
	"testing"
)

func TestJoinBeforePanic(t *testing.T) {
	d := make(dispatcher, 1)
	var active atomic.Int32
	started := make(chan struct{})
	release := make(chan struct{})
	func() {
		defer func() {
			if recover() != "worker" || active.Load() != 0 || len(d) != 0 {
				t.Fatal("dispatch did not join")
			}
		}()
		d.dispatch(2, func(i int) {
			active.Add(1)
			defer active.Add(-1)
			if i == 0 {
				close(started)
				<-release
				return
			}
			<-started
			close(release)
			panic("worker")
		})
	}()
	d.dispatch(1, func(int) {})
}

func TestNested(t *testing.T) {
	defer runtime.GOMAXPROCS(runtime.GOMAXPROCS(1))
	w := ecs.NewWorld()
	ecs.NewMap1[int](w).NewBatch(129, new(int))
	f := ecs.NewFilter1[int](w)
	d := make(dispatcher, 1)
	// Saturate the shared budget before a nested traversal.
	d <- struct{}{}
	d.dispatch(2, func(int) {
		f.Ranges(1, d.dispatch, func(_ int, r ecs.Range1[int]) {
			for r.Next() {
				*r.Get()++
			}
		})
	})
	<-d
	func() {
		defer func() {
			if recover() != "failure" {
				t.Fatal("missing panic")
			}
		}()
		f.Ranges(1, d.dispatch, func(i int, _ ecs.Range1[int]) {
			if i == 13 {
				panic("failure")
			}
		})
	}()
	w.NewEntity()
	var total atomic.Int64
	f.Ranges(1, d.dispatch, func(_ int, r ecs.Range1[int]) {
		for r.Next() {
			total.Add(int64(*r.Get()))
		}
	})
	if total.Load() != 258 || len(d) != 0 {
		t.Fatal("lost work")
	}
}

func TestDirty(t *testing.T) {
	w := ecs.NewWorld()
	m := ecs.NewMap1[subject](w)
	a, b := m.NewEntity(&subject{}), m.NewEntity(&subject{})
	tr := ecs.NewChangeTracker[subject](w, 2)
	cursor := tr.Cursor()
	d := dirty{local: buffers[ecs.Entity]{{b, b}, {a, b}}}
	tr.MarkBatch(d.unique())
	events, _, ok := tr.Since(cursor, nil)
	if !ok || len(events) != 2 || events[0].Entity != b || events[1].Entity != a {
		t.Fatal(events)
	}
	w.RemoveEntity(a)
	next := m.NewEntity(&subject{})
	d.local[0] = append(d.local[0], next)
	if got := d.unique(); len(got) != 3 || got[1] != next || got[2] != a {
		t.Fatal("generation lost")
	}
	d.local.reset(1)
	if len(d.unique()) != 0 {
		t.Fatal("retained dirty handles")
	}
}
