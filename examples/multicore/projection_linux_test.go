package main

import (
	"fmt"
	"os"
	"testing"

	"github.com/cafecito-games/forge/ecs"
)

type cached struct {
	key        ecs.Entity
	rev, value int
}

type projection struct {
	ring, values, versions []int
	keys                   []ecs.Entity
	memo                   [][]cached
	filter                 *ecs.Filter1[observer]
	groups, observers      []ecs.Entity
	members                *ecs.Map2[observer, group]
	pool                   *team
	isolate                bool
}

func (s *simulation) setup() {
	n := len(s.ids)
	s.ring = make([]int, 2*n)
	for i := range s.ring {
		s.ring[i] = i % n
	}
	s.values = make([]int, n)
	s.versions = make([]int, n)
	s.keys = make([]ecs.Entity, n)
	switch s.mode {
	case "memo":
		s.memo = make([][]cached, s.workers)
		for i := range s.memo {
			s.memo[i] = make([]cached, 8192)
		}
	case "pool":
		s.pool = newTeam(s.workers, false)
		s.d = s.pool.dispatch
	case "ranges", "relations":
		s.filter = ecs.NewFilter1[observer](s.w)
		s.groups = make([]ecs.Entity, s.workers)
		for i := range s.groups {
			s.groups[i] = s.w.NewEntity()
		}
		s.members = ecs.NewMap2[observer, group](s.w)
		for i := range s.views {
			s.observers = append(s.observers, s.members.NewEntity(&observer{i}, &group{}, ecs.Rel[group](s.groups[i%s.workers])))
		}
		if s.mode == "relations" {
			s.filter.With(ecs.C[group]())
		}
	}
}

func (s *simulation) close() {
	if s.pool != nil {
		s.pool.close()
	}
	s.tracker.Close()
}

// Windows advance monotonically in a doubled ring. Visit their union once.
// A public write invalidates its slot. Replacement also changes the full key.
func (s *simulation) demand() {
	end := 0
	for i, v := range s.views {
		start := s.offset(i, len(v))
		for k := max(start, end); k < start+len(v); k++ {
			j := s.ring[k]
			e := s.ids[j]
			if s.keys[j] != e {
				s.values[j] = pack(s.m.all.Get(e)).public()
				s.keys[j] = e
			}
		}
		end = start + len(v)
	}
}

func (s *simulation) offset(i, width int) int {
	stride := width
	if width == len(s.ids)/4 {
		stride = 17
	}
	if s.layout == "hot" {
		stride = 0
	}
	return s.tick%len(s.ids) + i*stride
}

func (s *simulation) scan(i, k int, reuse bool) {
	dst := s.slots[i][:0]
	v := s.views[i]
	switch {
	case reuse:
		for _, j := range v {
			dst = append(dst, s.values[j]^i)
		}
	case s.mode == "memo":
		memo := s.memo[k]
		for _, j := range v {
			e := s.ids[j]
			slot := &memo[e.ID()%uint32(len(memo))]
			if slot.key != e || slot.rev != s.versions[j] {
				*slot = cached{e, s.versions[j], pack(s.m.all.Get(e)).public()}
			}
			dst = append(dst, slot.value^i)
		}
	default:
		for _, j := range v {
			dst = append(dst, pack(s.m.all.Get(s.ids[j])).public()^i)
		}
	}
	s.slots[i] = dst
}

func (s *simulation) project() {
	n, p := len(s.views), s.workers
	work := 0
	for _, v := range s.views {
		work += len(v)
	}
	if s.adaptive && work <= 2*len(s.ids) {
		for i := range n {
			s.scan(i, 0, false)
		}
		return
	}
	reuse := false
	switch s.mode {
	case "ranges":
		s.filter.Ranges((n+p-1)/p, s.d, func(_ int, r ecs.Range1[observer]) {
			for r.Next() {
				s.scan(r.Get().index, 0, false)
			}
		})
		return
	case "relations":
		i := s.tick % n
		s.members.SetRelations(s.observers[i], ecs.Rel[group](s.groups[(i+s.tick/n+1)%p]))
		s.d(p, func(k int) {
			q := s.filter.Query(ecs.Rel[group](s.groups[k]))
			defer q.Close()
			for q.Next() {
				s.scan(q.Get().index, k, false)
			}
		})
		return
	case "eager", "adaptive", "share", "combo", "owner":
		for j, e := range s.ids {
			s.values[j] = pack(s.m.all.Get(e)).public()
		}
		reuse = true
	case "demand", "lazy":
		if s.mode == "demand" || work > 2*len(s.ids) {
			s.demand()
			reuse = true
		}
	}
	if s.mode == "serial" || s.mode == "owner" || p == 1 {
		for i := range n {
			s.scan(i, 0, reuse)
		}
		return
	}
	s.d(p, func(k int) {
		for i := k * n / p; i < (k+1)*n/p; i++ {
			s.scan(i, k, reuse)
		}
	})
}

var projectionModes = []string{"indexed", "serial", "relations", "ranges", "pool", "memo", "eager", "demand"}

func TestProjection(t *testing.T) {
	if os.Getenv("MC_TICKS") == "" {
		t.Skip()
	}
	for _, n := range []int{50, 100, 200} {
		for _, layout := range []string{"crowd", "hot", "far"} {
			for _, mode := range projectionModes {
				runSim(t, fmt.Sprintf("projection/%d/%s/%s", n, layout, mode), n, layout, mode, true)
			}
		}
	}
}

func runSim(t *testing.T, name string, n int, layout, mode string, isolate bool) {
	var s *simulation
	measure(t, name, func() cycle { s = newSim(n, layout, mode); s.isolate = isolate; return cycle{s.step, s.verify} })
	if s != nil {
		s.times.report(name)
		s.close()
	}
}
