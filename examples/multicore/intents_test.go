package main

import (
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/cafecito-games/forge/ecs"
)

func TestReservations(t *testing.T) {
	rng := rand.New(rand.NewPCG(10, 20))
	ids := []int{10, 20}
	for range 32 {
		rng.Shuffle(len(ids), func(i, j int) { ids[i], ids[j] = ids[j], ids[i] })
		w := ecs.NewWorld()
		m := followers(w, ids)
		m.actors.NewEntity(&follower{NetworkID: 1})
		// Reference in fixed priority order, independent of ECS iteration.
		want := [2]follower{{NetworkID: 10, Active: true}, {NetworkID: 20, Active: true}}
		shuffled := func(n int, run func(int)) {
			for _, i := range rng.Perm(n) {
				run(i)
			}
		}
		parallel := make(dispatcher, 2)
		for tick := range 20 {
			leader := 100 + tick
			dispatch := shuffled
			if tick%2 == 0 {
				dispatch = parallel.dispatch
			}
			events := m.tick(leader, 1+rng.IntN(4), dispatch, nil)
			if !slices.Equal(events, []int{10, 20}) {
				t.Fatal(events)
			}
			for i, cell := range []int{leader - 1, leader + 1} {
				f := &want[i]
				f.Path = [2]int{f.Path[1], cell}
				f.Timer = 1 + 2*i
				f.Revision = tick + 1
				if got := *m.actors.Get(m.ordered[i].entity); got != *f {
					t.Fatalf("got %+v, want %+v", got, *f)
				}
			}
		}
	}
}

func TestDiscardAndDespawn(t *testing.T) {
	w := ecs.NewWorld()
	m := followers(w, []int{20, 10})
	func() {
		defer func() {
			if recover() != "discard" {
				t.Fatal("expected failure")
			}
		}()
		m.tick(5, 1, func(_ int, run func(int)) { run(0); panic("discard") }, nil)
	}()
	if events := m.tick(6, 2, make(dispatcher).dispatch, nil); !slices.Equal(events, []int{10, 20}) {
		t.Fatal(events)
	}
	a, b := m.ordered[0].entity, m.ordered[1].entity
	if m.actors.Get(a).Revision != 1 || m.actors.Get(b).Revision != 1 {
		t.Fatal("partial playback")
	}
	w.RemoveEntity(a)
	fresh := w.NewEntity()
	despawn(w, []ecs.Entity{a, b, b})
	if !w.Alive(fresh) || w.Alive(b) {
		t.Fatal("stale removal")
	}
}
