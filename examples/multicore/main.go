// Demonstrates overlapping indexed reads with application-owned scheduling.
package main

import (
	"fmt"
	"runtime"
	"slices"
	"sync"
	"sync/atomic"

	"github.com/cafecito-games/forge/ecs"
)

// dispatcher shares a bounded helper budget across nested calls.
// The caller always participates, even when all slots are taken.
type dispatcher chan struct{}

func (d dispatcher) dispatch(count int, run func(int)) {
	if count == 0 {
		return
	}
	var wg sync.WaitGroup
	var next atomic.Int64
	var failed atomic.Bool
	var failure any
	work := func() {
		defer func() {
			if p := recover(); p != nil && failed.CompareAndSwap(false, true) {
				failure = p
			}
		}()
		for !failed.Load() {
			i := int(next.Add(1) - 1)
			if i >= count {
				return
			}
			run(i)
		}
	}
helpers:
	for range min(count-1, cap(d)) {
		select {
		case d <- struct{}{}:
			wg.Go(func() { defer func() { <-d }(); work() })
		default:
			break helpers
		}
	}
	work()
	wg.Wait()
	if failed.Load() {
		panic(failure)
	}
}

type subject struct{ Value int }
type badge struct{ Points int }

func project(m *ecs.Map2[subject, badge], visible []ecs.Entity, dst []int) []int {
	dst = dst[:0]
	for _, e := range visible {
		s, b := m.Get(e)
		value := s.Value
		if b != nil {
			value += b.Points
		}
		dst = append(dst, value)
	}
	return dst
}

func main() {
	w := ecs.NewWorld()
	m := ecs.NewMap2[subject, badge](w)
	shared := m.NewEntity(&subject{7}, &badge{3})
	other := ecs.NewMap1[subject](w).NewEntity(&subject{5})
	visible := [][]ecs.Entity{{shared, other}, {shared}, {other, shared}}
	candidates := make([][]int, len(visible))
	d := make(dispatcher, runtime.GOMAXPROCS(0)-1)
	d.dispatch(len(visible), func(i int) {
		candidates[i] = project(m, visible[i], candidates[i])
	})
	// Only the owner publishes. A worker panic skips this entire step.
	for i, ids := range visible {
		if !slices.Equal(candidates[i], project(m, ids, nil)) {
			panic("projection mismatch")
		}
		fmt.Println(i, candidates[i])
	}

	tracker := ecs.NewChangeTracker[subject](w, 16)
	defer tracker.Close()
	start := tracker.Cursor()
	var changes dirty
	changes.update(ecs.NewFilter1[subject](w), tracker, d.dispatch)
	events, _, ok := tracker.Since(start, nil)
	if !ok || len(events) != 2 {
		panic("missing changes")
	}
	fmt.Println("changed", len(events))
	movers := followers(w, []int{20, 10})
	fmt.Println("movement order", movers.tick(10, 1, d.dispatch, nil))
}
