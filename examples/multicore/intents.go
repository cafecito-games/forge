package main

import (
	"cmp"
	"slices"

	"github.com/cafecito-games/forge/ecs"
)

// The game assigns unique, stable NetworkIDs. Each tick the leader moves
// to a new cell. Followers prefer the cell to its left, then its right.
type follower struct {
	NetworkID       int
	Active          bool
	Path            [2]int
	Timer, Revision int
}
type intent struct {
	id     int
	entity ecs.Entity
}
type movement struct {
	filter  *ecs.Filter1[follower]
	actors  *ecs.Map1[follower]
	local   buffers[intent]
	ordered []intent
}

func (m *movement) tick(leader, size int, dispatch ecs.RangeDispatch, events []int) []int {
	// A panic skips playback. The next dispatch resets all active slots.
	m.filter.Ranges(size, func(n int, run func(int)) {
		m.local.reset(n)
		dispatch(n, run)
	}, func(i int, rows ecs.Range1[follower]) {
		for rows.Next() {
			if f := rows.Get(); f.Active {
				m.local[i] = append(m.local[i], intent{f.NetworkID, rows.Entity()})
			}
		}
	})
	m.ordered = m.ordered[:0]
	for _, slot := range m.local {
		m.ordered = append(m.ordered, slot...)
	}
	slices.SortFunc(m.ordered, func(a, b intent) int { return cmp.Compare(a.id, b.id) })
	// Only two adjacent cells are available. Decide against this tick's reservations.
	next := leader - 1
	for _, cmd := range m.ordered {
		if next > leader+1 {
			break
		}
		f := m.actors.Get(cmd.entity)
		f.Path = [2]int{f.Path[1], next}
		f.Timer = 1 + next - (leader - 1)
		f.Revision++
		events = append(events, cmd.id)
		next += 2
	}
	return events
}

// Apply structural requests on the owner after all readers join. Skip
// stale generations and duplicates. Normal removal observers fire here.
func despawn(w *ecs.World, requests []ecs.Entity) {
	for _, e := range requests {
		if w.Alive(e) {
			w.RemoveEntity(e)
		}
	}
}

func followers(w *ecs.World, ids []int) *movement {
	m := &movement{filter: ecs.NewFilter1[follower](w), actors: ecs.NewMap1[follower](w)}
	for _, id := range ids {
		m.actors.NewEntity(&follower{NetworkID: id, Active: true})
	}
	return m
}
