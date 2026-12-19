package main

import (
	"cmp"
	"os"
	"runtime"
	"slices"
	"testing"
	"time"

	"github.com/cafecito-games/forge/ecs"
)

// Exercise the serial consumer of a sparse scan. Rows are grouped by
// activity, while stable IDs interleave groups in the resolution order.
type goal struct{ cell int }

type request struct {
	actor      ecs.Entity
	id, target int
}

type priority struct {
	id  int
	ref *request
}

type tile struct {
	cost     int
	reserved bool
}

type pipeline struct {
	filter *ecs.Filter2[follower, goal]
	actors *ecs.Map1[follower]
	parts  buffers[request]
	order  []priority
	cells  []tile
}

const (
	population = 13000
	active     = 1560
)

func newPipeline() *pipeline {
	return pipelineIn(ecs.NewWorld())
}

func pipelineIn(w *ecs.World) *pipeline {
	m := ecs.NewMap2[follower, goal](w)
	p := &pipeline{
		filter: ecs.NewFilter2[follower, goal](w),
		actors: ecs.NewMap1[follower](w),
		cells:  make([]tile, 1<<16),
	}
	for i := range p.cells {
		p.cells[i].cost = (i*37 + i/13) % 97
	}
	for i := range population {
		f, g := initialActor(i)
		m.NewEntity(&f, &g)
	}
	return p
}

func initialActor(i int) (follower, goal) {
	// One dense cluster and seven smaller groups.
	enabled := i < 1000 || (i >= 2048 && (i-2048)/1500 < 7 && (i-2048)%1500 < 80)
	id := i*7919%population + 1
	return follower{NetworkID: id, Active: enabled}, goal{(id % 64) * 1024}

}

func (p *pipeline) collect(size int, dispatch ecs.RangeDispatch) {
	if size == 0 {
		p.parts.reset(1)
		q := p.filter.Query()
		for q.Next() {
			f, g := q.Get()
			if f.Active {
				p.parts[0] = append(p.parts[0], request{q.Entity(), f.NetworkID, g.cell})
			}
		}
		return
	}
	p.filter.Ranges(size, func(n int, run func(int)) {
		p.parts.reset(n)
		dispatch(n, run)
	}, func(i int, r ecs.Range2[follower, goal]) {
		dst := p.parts[i]
		for r.Next() {
			f, g := r.Get()
			if f.Active {
				dst = append(dst, request{r.Entity(), f.NetworkID, g.cell})
			}
		}
		p.parts[i] = dst
	})
}

func (p *pipeline) sort(parts buffers[request]) {
	p.keys(parts)
	p.rank()
}

func (p *pipeline) keys(parts buffers[request]) {
	p.order = p.order[:0]
	for _, part := range parts {
		for i := range part {
			r := &part[i]
			p.order = append(p.order, priority{r.id, r})
		}
	}
}

func (p *pipeline) rank() {
	slices.SortFunc(p.order, func(a, b priority) int { return cmp.Compare(a.id, b.id) })
}

// Resolve against the live reservations. Each follower chooses the cheapest
// unclaimed tile in a 16x16 neighborhood within its target's 32x32 block.
func (p *pipeline) resolve() {
	p.claim()
	p.release()
}

func (p *pipeline) claim() {
	for _, key := range p.order {
		r := key.ref
		actor := p.actors.Get(r.actor)
		best, cost := -1, 100
		for y := range 16 {
			start := r.target + y*32
			for x := range 16 {
				cell := p.cells[start+x]
				if !cell.reserved && cell.cost < cost {
					best, cost = start+x, cell.cost
				}
			}
		}
		if best < 0 {
			panic("exhausted neighborhood")
		}
		p.cells[best].reserved = true
		actor.Path = [2]int{actor.Path[1], best}
		actor.Revision++
		actor.Timer = cost
	}
}

func (p *pipeline) release() {
	for _, key := range p.order {
		actor := p.actors.Get(key.ref.actor)
		p.cells[actor.Path[1]].reserved = false
	}
	clear(p.order)
}

func inline(n int, run func(int)) {
	for i := range n {
		run(i)
	}
}

type scanMode struct {
	name     string
	size     int
	dispatch ecs.RangeDispatch
}

func scanModes() []scanMode {
	d := make(dispatcher, runtime.GOMAXPROCS(0)-1)
	return []scanMode{
		{"serial", 0, nil},
		{"inline1024", 1024, inline},
		{"workers1024", 1024, d.dispatch},
		{"inline128", 128, inline},
		{"workers128", 128, d.dispatch},
	}
}

func TestIntentConsumption(t *testing.T) {
	var want []follower
	for _, mode := range scanModes() {
		p := newPipeline()
		var got []follower
		for range 3 {
			p.collect(mode.size, mode.dispatch)
			p.sort(p.parts)
			if len(p.order) != active {
				t.Fatal(mode.name, len(p.order))
			}
			actors := make([]ecs.Entity, 0, active)
			for _, key := range p.order {
				actors = append(actors, key.ref.actor)
			}
			p.resolve()
			used := make(map[int]bool)
			last := 0
			for _, e := range actors {
				actor := p.actors.Get(e)
				cell := actor.Path[1]
				if actor.NetworkID <= last || used[cell] || p.cells[cell].reserved {
					t.Fatal(mode.name, "order, conflict or cleanup")
				}
				last = actor.NetworkID
				used[cell] = true
				got = append(got, *actor)
			}
		}
		if want == nil {
			want = got
		} else if !slices.Equal(got, want) {
			t.Fatal(mode.name, "different playback")
		}
	}
}

func BenchmarkIntentConsumption(b *testing.B) {
	for _, mode := range scanModes() {
		b.Run(mode.name, func(b *testing.B) { benchPipeline(b, mode, false) })
	}
}

// Diagnostic control only. Because the active set and destinations are
// fixed, replay equivalent owner-built requests after doing the full scan.
// This breaks the dependency on freshly written partition buffers.
func BenchmarkOwnerReplay(b *testing.B) {
	for _, mode := range scanModes() {
		b.Run(mode.name, func(b *testing.B) { benchPipeline(b, mode, true) })
	}
}

func benchPipeline(b *testing.B, mode scanMode, replay bool) {
	if os.Getenv("LOCK_OWNER") == "1" {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
	}
	p := newPipeline()
	p.collect(mode.size, inline)
	frozen := make(buffers[request], len(p.parts))
	for i, part := range p.parts {
		frozen[i] = slices.Clone(part)
	}
	step := func() (time.Duration, time.Duration, time.Duration) {
		start := time.Now()
		p.collect(mode.size, mode.dispatch)
		collected := time.Now()
		parts := p.parts
		if replay {
			parts = frozen
		}
		p.sort(parts)
		ordered := time.Now()
		p.resolve()
		end := time.Now()
		return collected.Sub(start), ordered.Sub(collected), end.Sub(ordered)
	}
	for range 40 {
		step()
	}
	var scan, sort, resolve time.Duration
	b.ReportAllocs()
	for b.Loop() {
		a, order, c := step()
		scan += a
		sort += order
		resolve += c
	}
	b.ReportMetric(float64(scan)/float64(b.N), "ns/collect")
	b.ReportMetric(float64(sort)/float64(b.N), "ns/order")
	b.ReportMetric(float64(resolve)/float64(b.N), "ns/resolve")
	for i, part := range p.parts {
		if !slices.Equal(part, frozen[i]) {
			b.Fatal("replay input differs")
		}
	}
}
