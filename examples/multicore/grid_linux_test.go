package main

import (
	"fmt"
	"os"
	"slices"
	"testing"
	"time"
)

const side = 32
const cells = side * side

type grid struct {
	mode      string
	pos, flat []int
	bins      [cells][]int
	offsets   [cells + 1]int
}

func newGrid(n int, mode string) *grid {
	g := &grid{mode: mode, pos: make([]int, n), flat: make([]int, n)}
	for i := range g.pos {
		g.pos[i] = i % cells
		if i%4 == 0 {
			g.pos[i] = cells/2 + side/2
		}
	}
	g.build()
	return g
}

func (g *grid) build() {
	if g.mode == "flat" {
		clear(g.offsets[:])
		for _, c := range g.pos {
			g.offsets[c+1]++
		}
		for i := range cells {
			g.offsets[i+1] += g.offsets[i]
		}
		next := g.offsets
		for i, c := range g.pos {
			g.flat[next[c]] = i
			next[c]++
		}
		for c := range cells {
			g.bins[c] = g.flat[g.offsets[c]:g.offsets[c+1]]
		}
		return
	}
	for c := range g.bins {
		g.bins[c] = g.bins[c][:0]
	}
	for i, c := range g.pos {
		g.bins[c] = append(g.bins[c], i)
	}
}

func (g *grid) update(tick, count int) {
	for j := range count {
		i := (tick*37 + j) % len(g.pos)
		a := g.pos[i]
		b := (a + 1 + i%3) % cells
		if i%4 == 0 {
			b = cells/2 + side/2 + tick%2
		}
		g.pos[i] = b
		if g.mode == "edit" && a != b {
			k, ok := slices.BinarySearch(g.bins[a], i)
			if !ok {
				panic("missing")
			}
			g.bins[a] = slices.Delete(g.bins[a], k, k+1)
			k, _ = slices.BinarySearch(g.bins[b], i)
			g.bins[b] = slices.Insert(g.bins[b], k, i)
		}
	}
	if g.mode != "edit" {
		g.build()
	}
}

func center(i, tick int) int {
	switch i % 8 {
	case 0:
		return 0
	case 1:
		return cells - 1
	case 2, 3, 4, 5:
		return cells/2 + side/2
	}
	return (i*37 + tick) % cells
}

// The owner cannot touch bins again until all readers have returned.
func (s *simulation) neighbors() {
	s.d(s.workers, func(k int) {
		for i := k; i < len(s.views); i += s.workers {
			c := center(i, s.tick)
			x, y := c%side, c/side
			v := s.views[i][:0]
			for row := max(0, y-1); row <= min(side-1, y+1); row++ {
				for col := max(0, x-1); col <= min(side-1, x+1); col++ {
					v = append(v, s.grid.bins[row*side+col]...)
				}
			}
			s.views[i] = v
		}
	})
}

func (s *simulation) brute() {
	for i, v := range s.views {
		c := center(i, s.tick)
		x, y := c%side, c/side
		var want []int
		for j, b := range s.grid.pos {
			if b%side >= x-1 && b%side <= x+1 && b/side >= y-1 && b/side <= y+1 {
				want = append(want, j)
			}
		}
		got := slices.Clone(v)
		slices.Sort(got)
		if !slices.Equal(got, want) {
			panic("neighbors")
		}
	}
}

func TestSpatial(t *testing.T) {
	for _, count := range []int{120, 12000} {
		for _, mode := range []string{"bins", "flat", "edit"} {
			name := fmt.Sprintf("grid/%d/%s", count, mode)
			var a phases
			measure(t, name, func() cycle {
				s := newSim(200, "grid", mode)
				return cycle{func() {
					s.tick++
					start := time.Now()
					s.grid.update(s.tick, count)
					built := time.Now()
					s.neighbors()
					a.add(start, built, time.Now())
				}, s.brute}
			})
			if os.Getenv("MC_TICKS") != "" {
				a.report(name)
			}
		}
	}
}
