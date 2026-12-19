package main

import (
	"sync"
	"sync/atomic"
	"testing"

	"github.com/cafecito-games/forge/ecs"
)

// Single owner closes after all submissions. Busy or nested calls run inline.
type team struct {
	queue    chan *batch
	busy     atomic.Bool
	workers  sync.WaitGroup
	delegate bool
	spin     bool
}

type batch struct {
	run     func(int)
	n       int
	next    atomic.Int64
	failed  atomic.Bool
	failure any
	left    atomic.Int32
	done    sync.WaitGroup
}

func (b *batch) work() {
	defer func() {
		if v := recover(); v != nil && b.failed.CompareAndSwap(false, true) {
			b.failure = v
		}
	}()
	for !b.failed.Load() {
		i := int(b.next.Add(1)) - 1
		if i >= b.n {
			return
		}
		b.run(i)
	}
}

func newTeam(p int, delegate bool) *team {
	n := p - 1
	if delegate && p > 1 {
		n++
	}
	t := &team{queue: make(chan *batch, n), delegate: delegate}
	for range n {
		t.workers.Go(func() {
			for b := range t.queue {
				b.work()
				if t.spin {
					b.left.Add(-1)
				}
				b.done.Done()
			}
		})
	}
	return t
}

func (t *team) close() { close(t.queue); t.workers.Wait() }

func (t *team) dispatch(n int, run func(int)) {
	if n == 0 {
		return
	}
	if cap(t.queue) == 0 || !t.busy.CompareAndSwap(false, true) {
		inline(n, run)
		return
	}
	defer t.busy.Store(false)
	b := &batch{n: n, run: run}
	if !t.delegate {
		n--
	}
	k := min(n, cap(t.queue))
	if t.spin {
		b.left.Store(int32(k))
	}
	b.done.Add(k)
	for range k {
		t.queue <- b
	}
	if !t.delegate {
		b.work()
	}
	if t.spin {
		for range 4096 {
			if b.left.Load() == 0 {
				break
			}
		}
	}
	b.done.Wait()
	b.run = nil
	if b.failed.Load() {
		panic(b.failure)
	}
}

func TestTeam(t *testing.T) {
	for _, p := range []int{1, 4} {
		for _, delegate := range []bool{false, true} {
			a := newTeam(p, delegate)
			var calls atomic.Int32
			a.dispatch(13, func(i int) { a.dispatch(i, func(int) { calls.Add(1) }) })
			if calls.Load() != 78 {
				t.Fatal(calls.Load())
			}
			w := ecs.NewWorld()
			m := ecs.NewMap1[int](w)
			m.NewBatch(41, new(int))
			var inside atomic.Int32
			func() {
				defer func() {
					if recover() != "stop" || inside.Load() != 0 {
						t.Fatal("join")
					}
				}()
				ecs.NewFilter1[int](w).Ranges(3, a.dispatch, func(i int, r ecs.Range1[int]) {
					inside.Add(1)
					defer inside.Add(-1)
					if i == 2 {
						panic("stop")
					}
					for r.Next() {
						*r.Get()++
					}
				})
			}()
			m.NewEntity(new(int))
			a.dispatch(7, func(int) { calls.Add(1) })
			a.close()
			if calls.Load() != 85 || len(a.queue) != 0 {
				t.Fatal("reuse")
			}
		}
	}
}
