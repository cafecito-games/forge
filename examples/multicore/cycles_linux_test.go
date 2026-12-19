package main

import (
	"fmt"
	"os"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/cafecito-games/forge/ecs"
)

// Opt-in whole-cycle measurements. Each fixture supplies an untimed oracle.
type cycle struct {
	step   func()
	verify func()
}

func cpuTime() time.Duration {
	var u syscall.Rusage
	if err := syscall.Getrusage(syscall.RUSAGE_SELF, &u); err != nil {
		panic(err)
	}
	return time.Duration(u.Utime.Nano() + u.Stime.Nano())
}

func measure(t *testing.T, name string, build func() cycle) {
	t.Helper()
	if !strings.Contains(name, os.Getenv("MC_FILTER")) {
		return
	}
	c := build()
	c.step()
	c.verify()
	if os.Getenv("MC_TICKS") == "" {
		if strings.HasPrefix(name, "dirty/") {
			for range 4 {
				c.step()
				c.verify()
			}
		}
		return
	}
	n, err := strconv.Atoi(os.Getenv("MC_TICKS"))
	if err != nil || n < 1 {
		t.Fatal("invalid MC_TICKS")
	}
	for range 20 {
		c.step()
	}
	samples := make([]time.Duration, n)
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	cpu := cpuTime()
	late := 0
	for i := range samples {
		start := time.Now()
		c.step()
		samples[i] = time.Since(start)
		if samples[i] > 50*time.Millisecond {
			late++
		}
	}
	cpu = cpuTime() - cpu
	runtime.ReadMemStats(&after)
	c.verify()
	slices.Sort(samples)
	us := func(p int) float64 { return float64(samples[(p*n-1)/100]) / 1e3 }
	fmt.Printf("MC %d %s %.2f %.2f %.2f %d %.2f %.1f %.2f %d\n", runtime.GOMAXPROCS(0), name, us(50), us(95), us(99), late, float64(cpu)/1e3/float64(n), float64(after.TotalAlloc-before.TotalAlloc)/float64(n), float64(after.Mallocs-before.Mallocs)/float64(n), after.NumGC-before.NumGC)
}

type group struct{ ecs.RelationMarker }
type observer struct{ index int }

func visibility(n, mobs int, crowded bool, mode string) cycle {
	w := ecs.NewWorld()
	subjects := ecs.NewMap2[subject, badge](w)
	ids := make([]ecs.Entity, mobs)
	for i := range ids {
		ids[i] = subjects.NewEntity(&subject{i}, &badge{i % 7})
	}
	p := runtime.GOMAXPROCS(0)
	d := make(dispatcher, p-1)
	f := ecs.NewFilter1[observer](w)
	views := make([][]ecs.Entity, n)
	out := make([][]int, n)
	width := mobs / n
	if crowded {
		width = mobs / 4
	}
	for i := range views {
		start := i * width
		if crowded {
			start = (i * 17) % (mobs - width)
		}
		views[i] = ids[start : start+width]
	}
	scan := func(i int) { out[i] = project(subjects, views[i], out[i]) }
	var compute func()
	switch mode {
	case "serial":
		compute = func() {
			for i := range n {
				scan(i)
			}
		}
	case "indexed":
		compute = func() {
			d.dispatch(p, func(k int) {
				for i := k * n / p; i < (k+1)*n/p; i++ {
					scan(i)
				}
			})
		}
	case "ranges":
		m := ecs.NewMap1[observer](w)
		for i := range n {
			m.NewEntity(&observer{i})
		}
		compute = func() {
			f.Ranges((n+p-1)/p, d.dispatch, func(_ int, r ecs.Range1[observer]) {
				for r.Next() {
					scan(r.Get().index)
				}
			})
		}
	case "relations":
		groups := make([]ecs.Entity, p)
		for i := range groups {
			groups[i] = w.NewEntity()
		}
		m := ecs.NewMap2[observer, group](w)
		f.With(ecs.C[group]())
		observers := make([]ecs.Entity, n)
		for i := range n {
			observers[i] = m.NewEntity(&observer{i}, &group{}, ecs.Rel[group](groups[i%p]))
		}
		tick := 0
		compute = func() {
			// Rotate one membership per cycle, including the structural cost.
			i := tick % n
			m.SetRelations(observers[i], ecs.Rel[group](groups[(i+tick/n+1)%p]))
			tick++
			d.dispatch(p, func(k int) {
				q := f.Query(ecs.Rel[group](groups[k]))
				defer q.Close()
				for q.Next() {
					scan(q.Get().index)
				}
			})
		}
	}
	published := make([]int, 0, n*width)
	return cycle{func() {
		for i := range out {
			out[i] = out[i][:0]
		}
		compute()
		published = published[:0]
		for _, slot := range out {
			published = append(published, slot...)
		}
	}, func() {
		if len(published) != n*width {
			panic("short projection")
		}
		for i, view := range views {
			if !slices.Equal(published[i*width:(i+1)*width], project(subjects, view, nil)) {
				panic("observer order or values")
			}
		}
	}}
}

type position struct{ x, y float64 }
type velocity struct{ x, y float64 }

func linear(n, tables int, parallel bool) cycle {
	w := ecs.NewWorld()
	m := ecs.NewMap3[position, velocity, group](w)
	for i := range tables {
		m.NewBatch((i+1)*n/tables-i*n/tables, &position{}, &velocity{1, 2}, &group{}, ecs.Rel[group](w.NewEntity()))
	}
	f := ecs.NewFilter2[position, velocity](w)
	d := make(dispatcher, runtime.GOMAXPROCS(0)-1)
	tick := 0
	return cycle{func() {
		tick++
		if !parallel {
			q := f.Query()
			for q.Next() {
				p, v := q.Get()
				p.x += v.x
				p.y += v.y
			}
			return
		}
		f.Ranges(8192, d.dispatch, func(_ int, r ecs.Range2[position, velocity]) {
			for r.Next() {
				p, v := r.Get()
				p.x += v.x
				p.y += v.y
			}
		})
	}, func() {
		count := 0
		q := f.Query()
		for q.Next() {
			p, _ := q.Get()
			if p.x != float64(tick) || p.y != float64(2*tick) {
				panic("wrong position")
			}
			count++
		}
		if count != n {
			panic("missing rows")
		}
	}}
}

func TestCycles(t *testing.T) {
	if os.Getenv("MC_TICKS") == "" && testing.Short() {
		t.Skip("synthetic fixtures")
	}
	modes := []string{"serial", "indexed", "ranges", "relations"}
	movementModes := []bool{false, true}
	marks := []string{"all", "batch", "unique", "bulk"}
	if os.Getenv("MC_REVERSE") != "" {
		slices.Reverse(modes)
		slices.Reverse(movementModes)
		slices.Reverse(marks)
	}
	for _, n := range []int{50, 100, 200} {
		for _, layout := range []string{"crowd", "far"} {
			for _, mode := range modes {
				measure(t, fmt.Sprintf("%s/%d/%s", layout, n, mode), func() cycle { return visibility(n, min(n*120, 12000), layout == "crowd", mode) })
			}
		}
	}
	for _, n := range []int{100000, 1000000} {
		for _, tables := range []int{1, 128} {
			for _, parallel := range movementModes {
				measure(t, fmt.Sprintf("linear/%d/%d/%t", n, tables, parallel), func() cycle { return linear(n, tables, parallel) })
			}
		}
	}
	for _, work := range []string{"sparse", "dense", "repeat"} {
		for _, mode := range marks {
			measure(t, "dirty/"+work+"/"+mode, func() cycle { return dirtyCycle(work, mode) })
		}
	}
}

func dirtyCycle(work, mode string) cycle {
	const n = 12000
	w := ecs.NewWorld()
	m := ecs.NewMap1[int](w)
	ids := make([]ecs.Entity, n)
	for i := range ids {
		ids[i] = m.NewEntity(new(int))
	}
	f := ecs.NewFilter1[int](w)
	tracker := ecs.NewChangeTracker[int](w, n*2)
	var d dirty
	d.local.reset(4)
	count, repeats := n, 1
	if work == "sparse" {
		count = 120
	}
	if work == "repeat" {
		count, repeats = 1500, 8
	}
	for i := range count {
		for j := range repeats {
			d.local[(i+j)%4] = append(d.local[(i+j)%4], ids[i])
		}
	}
	type reader struct {
		cursor   ecs.ChangeCursor
		baseline map[ecs.Entity]int
		events   []ecs.Change
	}
	newReader := func() reader {
		r := reader{cursor: tracker.Cursor(), baseline: make(map[ecs.Entity]int, n)}
		for _, e := range ids {
			r.baseline[e] = 0
		}
		return r
	}
	fast, slow := newReader(), newReader()
	read := func(r *reader) {
		events, next, ok := tracker.SinceUnique(r.cursor, r.events[:0])
		r.events = events
		if ok {
			for _, event := range events {
				r.baseline[event.Entity] = *m.Get(event.Entity)
			}
		} else {
			clear(r.baseline)
			q := f.Query()
			for q.Next() {
				r.baseline[q.Entity()] = *q.Get()
			}
		}
		r.cursor = next
	}
	tick := 0
	return cycle{func() {
		tick++
		for _, slot := range d.local {
			for _, e := range slot {
				*m.Get(e)++
			}
		}
		switch mode {
		case "all":
			for _, slot := range d.local {
				for _, e := range slot {
					tracker.Mark(e)
				}
			}
		case "batch":
			for _, slot := range d.local {
				tracker.MarkBatch(slot)
			}
		case "unique":
			for _, e := range d.unique() {
				tracker.Mark(e)
			}
		case "bulk":
			tracker.MarkBatch(d.unique())
		}
		read(&fast)
		if tick%4 == 0 {
			read(&slow)
		}
	}, func() {
		for i, e := range ids {
			want := 0
			if i < count {
				want = tick * repeats
			}
			if fast.baseline[e] != want || slow.baseline[e] != want/tick*(tick/4*4) {
				panic("baseline divergence")
			}
		}
	}}
}
