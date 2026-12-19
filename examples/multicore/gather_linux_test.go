package main

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/cafecito-games/forge/ecs"
)

type revision struct{ v int }

type record struct{ value, points, rev int }

func pack(s *subject, b *badge, r *revision) record {
	x := record{s.Value, 0, r.v}
	if b != nil {
		x.points = b.Points
	}
	return x
}

func (x record) public() int { return x.value*31 + x.points*7 + x.rev }

type bindings struct {
	a   *ecs.Map1[subject]
	b   *ecs.Map1[badge]
	c   *ecs.Map1[revision]
	ab  *ecs.Map2[subject, badge]
	all *ecs.Map3[subject, badge, revision]
}

func bind(w *ecs.World) bindings {
	return bindings{ecs.NewMap1[subject](w), ecs.NewMap1[badge](w), ecs.NewMap1[revision](w), ecs.NewMap2[subject, badge](w), ecs.NewMap3[subject, badge, revision](w)}
}

func gatherFixture(layout, mode string, tables int) cycle {
	const n = 12000
	w := ecs.NewWorld()
	m := bind(w)
	ids := make([]ecs.Entity, n)
	full := ecs.NewMap4[subject, badge, revision, group](w)
	partial := ecs.NewMap3[subject, revision, group](w)
	targets := make([]ecs.Entity, tables)
	for i := range targets {
		targets[i] = w.NewEntity()
	}
	for i := range ids {
		rel := ecs.Rel[group](targets[i%tables])
		if tables > 1 && i%7 == 0 {
			ids[i] = partial.NewEntity(&subject{i}, &revision{1}, &group{}, rel)
		} else {
			ids[i] = full.NewEntity(&subject{i}, &badge{i % 9}, &revision{1}, &group{}, rel)
		}
	}
	rng := rand.New(rand.NewPCG(10, 20))
	view := make([]ecs.Entity, n)
	for i := range view {
		j := i
		switch layout {
		case "random":
			j = rng.IntN(n)
		case "repeat":
			j = i % 64
		case "stride":
			j = i * 7919 % n
		}
		view[i] = ids[j]
	}
	dst, want := make([]int, n), make([]int, n)
	for i, e := range view {
		want[i] = pack(m.a.Get(e), m.b.Get(e), m.c.Get(e)).public()
	}
	tmp := make([]record, n)
	order := make([]int, n)
	type entry struct {
		e ecs.Entity
		v int
	}
	memo := make([]entry, 256)
	return cycle{func() {
		switch mode {
		case "one":
			for i, e := range view {
				dst[i] = pack(m.a.Get(e), m.b.Get(e), m.c.Get(e)).public()
			}
		case "two":
			for i, e := range view {
				a, b := m.ab.Get(e)
				dst[i] = pack(a, b, m.c.Get(e)).public()
			}
		case "direct":
			for i, e := range view {
				dst[i] = pack(m.all.Get(e)).public()
			}
		case "setup":
			mapper := ecs.NewMap3[subject, badge, revision](w)
			for i, e := range view {
				dst[i] = pack(mapper.Get(e)).public()
			}
		case "batch":
			for i, e := range view {
				tmp[i] = pack(m.all.Get(e))
			}
			for i, r := range tmp {
				dst[i] = r.public()
			}
		case "group":
			var counts [64]int
			for _, e := range view {
				counts[e.ID()>>8]++
			}
			start := 0
			for i, v := range counts {
				counts[i] = start
				start += v
			}
			for i, e := range view {
				k := e.ID() >> 8
				order[counts[k]] = i
				counts[k]++
			}
			for _, i := range order {
				dst[i] = pack(m.all.Get(view[i])).public()
			}
		case "memo":
			clear(memo)
			for i, e := range view {
				x := &memo[e.ID()%256]
				if x.e != e {
					*x = entry{e, pack(m.all.Get(e)).public()}
				}
				dst[i] = x.v
			}
		}
	}, func() {
		if !slices.Equal(dst, want) {
			panic("gather order or values")
		}
	}}
}

func TestGather(t *testing.T) {
	for _, tables := range []int{1, 64} {
		for _, layout := range []string{"random", "cluster", "stride", "repeat"} {
			for _, mode := range []string{"one", "two", "direct", "setup", "batch", "group", "memo"} {
				measure(t, fmt.Sprintf("get/%d/%s/%s", tables, layout, mode), func() cycle { return gatherFixture(layout, mode, tables) })
			}
		}
	}
}

func TestStaleRead(t *testing.T) {
	w := ecs.NewWorld()
	m := bind(w)
	e := m.all.NewEntity(&subject{}, &badge{}, &revision{})
	w.RemoveEntity(e)
	fresh := m.all.NewEntity(&subject{}, &badge{}, &revision{})
	if e.ID() != fresh.ID() || e == fresh {
		t.Fatal("generation")
	}
	for _, get := range []func(){func() { m.a.Get(e) }, func() { m.ab.Get(e) }, func() { m.all.Get(e) }} {
		func() {
			defer func() {
				if recover() == nil {
					t.Fatal("accepted stale")
				}
			}()
			get()
		}()
	}
}
