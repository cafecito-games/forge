package main

import (
	"fmt"
	"math/rand/v2"
	"os"
	"runtime"
	"slices"
	"testing"
	"time"

	"github.com/cafecito-games/forge/ecs"
)

// Only valid for fixed disjoint blocks, immutable costs, and no external claims.
// Stable sorting preserves row-major tie breaking.
type choices [64][256]int

func (c *choices) build(p *pipeline) {
	for i := range c {
		for j := range c[i] {
			c[i][j] = i*1024 + j/16*32 + j%16
		}
		slices.SortStableFunc(c[i][:], func(a, b int) int { return p.cells[a].cost - p.cells[b].cost })
	}
}

func (c *choices) claim(p *pipeline) {
	var used [64]int
	for _, k := range p.order {
		i := k.ref.target / 1024
		best := c[i][used[i]]
		used[i]++
		p.cells[best].reserved = true
		f := p.actors.Get(k.ref.actor)
		f.Path = [2]int{f.Path[1], best}
		f.Timer = p.cells[best].cost
		f.Revision++
	}
}

type simulation struct {
	grid                        *grid
	rows                        *ecs.Filter1[follower]
	exchange, adaptive, preRank bool
	partition                   int
	projection
	w               *ecs.World
	m               bindings
	p               *pipeline
	ranked          choices
	ids             []ecs.Entity
	views           [][]int
	slots, baseline [][]int
	events          []int
	tracker         *ecs.ChangeTracker[revision]
	cursor          ecs.ChangeCursor
	changes         []ecs.Change
	replica         []int
	tick, rebuilds  int
	d               ecs.RangeDispatch
	workers         int
	mode, layout    string
	times           phases
}

func newSim(n int, layout, mode string) *simulation {
	w := ecs.NewWorld()
	size := min(n*120, 12000)
	workers := runtime.GOMAXPROCS(0)
	s := &simulation{
		w: w, m: bind(w), p: pipelineIn(w),
		ids: make([]ecs.Entity, size), views: make([][]int, n),
		slots: make([][]int, n), baseline: make([][]int, n), replica: make([]int, size),
		mode: mode, layout: layout, workers: workers, d: make(dispatcher, workers-1).dispatch,
	}
	s.rows = ecs.NewFilter1[follower](w)
	s.exchange = mode == "swap" || mode == "share" || mode == "combo" || mode == "lazy" || mode == "owner"
	s.adaptive = mode == "adaptive" || mode == "share" || mode == "combo" || mode == "lazy" || mode == "owner"
	s.preRank = mode == "rank" || mode == "combo" || mode == "rebuild"
	if mode == "workers" {
		s.partition = 1024
	}
	if s.preRank {
		s.ranked.build(s.p)
	}
	for i := range s.ids {
		s.ids[i] = s.m.all.NewEntity(&subject{i}, &badge{i % 7}, &revision{})
	}
	s.tracker = ecs.NewChangeTracker[revision](w, size/2)
	s.cursor = s.tracker.Cursor()
	if layout == "grid" {
		s.grid = newGrid(size, mode)
	}
	s.setup()
	return s
}

func (s *simulation) inputs() {
	s.tick++
	count := len(s.ids) / 100
	if s.tick%16 == 1 {
		count = len(s.ids)
	}
	if s.tick%16 == 2 {
		old := s.ids[37]
		s.w.RemoveEntity(old)
		s.ids[37] = s.m.all.NewEntity(&subject{37}, &badge{s.tick}, &revision{})
		despawn(s.w, []ecs.Entity{old})
	}
	for j := range count {
		i := (s.tick*37 + j) % len(s.ids)
		e := s.ids[i]
		s.m.c.Get(e).v++
		if s.mode == "memo" {
			s.versions[i]++
		}
		if s.mode == "demand" || s.mode == "lazy" {
			s.keys[i] = ecs.Entity{}
		}
		s.tracker.Mark(e)
	}
}

func (s *simulation) move() {
	p := s.p
	// Each follower owns its timer. No gameplay decisions in this pass.
	q := s.rows.Query()
	for q.Next() {
		f := q.Get()
		if f.Timer > 0 {
			f.Timer--
		}
	}
	p.collect(s.partition, s.d)
	p.sort(p.parts)
	if s.mode == "rebuild" {
		s.ranked.build(p)
	}
	if s.preRank {
		s.ranked.claim(p)
	} else {
		p.claim()
	}
	s.events = s.events[:0]
	for _, k := range p.order {
		s.events = append(s.events, k.id)
	}
	p.release()
}

func (s *simulation) deliver() {
	if s.tick%4 != 0 {
		return
	}
	changes, next, ok := s.tracker.SinceUnique(s.cursor, s.changes[:0])
	s.changes = changes
	s.cursor = next
	if !ok {
		s.rebuilds++
		for i, e := range s.ids {
			s.replica[i] = s.m.c.Get(e).v
		}
		return
	}
	for _, v := range changes {
		if v.Kind == ecs.ChangeRefresh {
			s.replica[s.m.a.Get(v.Entity).Value] = s.m.c.Get(v.Entity).v
		}
	}
}

func (s *simulation) discover() {
	if s.grid != nil {
		count := len(s.ids) / 100
		if s.tick%16 == 1 {
			count = len(s.ids)
		}
		s.grid.update(s.tick, count)
		s.neighbors()
		return
	}
	n := len(s.ids)
	width := n / 4
	if s.layout == "far" || s.layout == "burst" && s.tick%16 != 1 {
		width = n / len(s.views)
	}
	for i := range s.views {
		start := s.offset(i, width)
		if s.mode == "original" {
			v := s.views[i][:0]
			for j := range width {
				v = append(v, (start+j)%n)
			}
			s.views[i] = v
		} else {
			s.views[i] = s.ring[start : start+width]
		}
	}
}

func (s *simulation) step() {
	a := time.Now()
	s.inputs()
	b := time.Now()
	if !s.isolate {
		s.move()
	}
	c := time.Now()
	s.discover()
	d := time.Now()
	s.project()
	e := time.Now()
	for i, v := range s.slots {
		if i != 0 || s.tick%4 == 0 {
			if s.exchange {
				// The consumer has released its previous snapshot at this point.
				s.baseline[i], s.slots[i] = v, s.baseline[i]
			} else {
				s.baseline[i] = append(s.baseline[i][:0], v...)
			}
		}
	}
	s.deliver()
	s.times.add(a, b, c, d, e, time.Now())
}

func (s *simulation) verify() {
	for i, v := range s.views {
		out := s.slots[i]
		if s.exchange && (i != 0 || s.tick%4 == 0) {
			out = s.baseline[i]
		}
		if len(out) != len(v) {
			panic("missing entries")
		}
		for k, j := range v {
			e := s.ids[j]
			if out[k] != pack(s.m.a.Get(e), s.m.b.Get(e), s.m.c.Get(e)).public()^i {
				panic("privacy or value")
			}
		}
		if (i != 0 || s.tick%4 == 0) && !slices.Equal(out, s.baseline[i]) {
			panic("baseline")
		}
	}
	if s.tick%4 == 0 {
		for i, e := range s.ids {
			if s.replica[i] != s.m.c.Get(e).v {
				panic("delivery")
			}
		}
	}
}

func TestMixed(t *testing.T) {
	if os.Getenv("MC_TICKS") == "" {
		t.Skip()
	}
	for _, layout := range []string{"crowd", "far", "burst"} {
		for _, mode := range []string{"original", "indexed", "serial", "workers", "rank", "rebuild", "demand", "eager", "swap", "adaptive", "share", "lazy", "owner", "combo"} {
			name := fmt.Sprintf("mixed/%s/%s", layout, mode)
			runSim(t, name, 200, layout, mode, false)
		}
	}
}

func TestEquivalent(t *testing.T) {
	for seed, mode := range []string{"combo", "share", "lazy", "owner", "workers", "rank", "swap", "adaptive"} {
		a, b := newSim(50, "burst", "indexed"), newSim(50, "burst", mode)
		rng := rand.New(rand.NewPCG(uint64(seed+1), 20))
		// Permute row contents independently of stable identity.
		order := rng.Perm(population)
		q := b.p.filter.Query()
		for q.Next() {
			f, g := q.Get()
			i := order[0]
			order = order[1:]
			*f, *g = initialActor(i)
		}
		if mode == "workers" {
			b.partition = 128
		}

		for range 20 {
			a.step()
			b.step()
			a.verify()
			b.verify()
			if !slices.Equal(a.events, b.events) || !slices.Equal(a.replica, b.replica) {
				t.Fatal("events or tracker")
			}
			for i, v := range a.baseline {
				if !slices.Equal(v, b.baseline[i]) {
					t.Fatal("observer")
				}
			}
			if !slices.Equal(a.state(), b.state()) {
				t.Fatal("decision")
			}

		}
		a.close()
		b.close()
		if b.rebuilds != 2 {
			t.Fatal("overflow")
		}
	}
}

func TestProjectionOracle(t *testing.T) {
	for _, mode := range append(projectionModes, "share", "lazy", "owner", "combo") {
		s := newSim(50, "crowd", mode)
		s.isolate = true
		if mode == "memo" {
			for i := range s.memo {
				s.memo[i] = make([]cached, 13)
			}
		}
		for range 18 {
			s.step()
			s.verify()
		}
		s.close()
	}
}

func TestGridTick(t *testing.T) {
	if os.Getenv("MC_TICKS") == "" {
		t.Skip()
	}
	for _, mode := range []string{"bins", "flat", "edit", "eager", "share", "owner", "combo"} {
		runSim(t, "mixed/grid/"+mode, 200, "grid", mode, false)
	}
}

func (s *simulation) state() []follower {
	state := make([]follower, population+1)
	q := s.rows.Query()
	for q.Next() {
		f := q.Get()
		state[f.NetworkID] = *f
	}
	for _, cell := range s.p.cells {
		if cell.reserved {
			panic("reservation leaked")
		}
	}
	return state
}
