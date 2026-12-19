package main

import (
	"fmt"
	"os"
	"runtime"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/cafecito-games/forge/ecs"
)

type phases struct {
	sum [12]time.Duration
	n   int
}

func (a *phases) add(ts ...time.Time) {
	a.n++
	for i := 1; i < len(ts); i++ {
		a.sum[i-1] += ts[i].Sub(ts[i-1])
	}
}

func (a *phases) report(name string) {
	if a.n == 0 {
		return
	}
	fmt.Print("means ", name)
	for _, v := range a.sum {
		fmt.Printf(" %.2f", float64(v)/1e3/float64(a.n))
	}
	fmt.Println()
}

func TestSchedule(t *testing.T) {
	if os.Getenv("MC_TICKS") == "" {
		t.Skip()
	}
	p := runtime.GOMAXPROCS(0)
	for _, lock := range []bool{false, true} {
		if lock {
			runtime.LockOSThread()
			defer runtime.UnlockOSThread()
		}
		modes := scanModes()
		for _, delegate := range []bool{false, true} {
			a := newTeam(p, delegate)
			for _, size := range []int{1024, 128} {
				modes = append(modes, scanMode{fmt.Sprintf("team%t%d", delegate, size), size, a.dispatch})
			}
			defer a.close()
		}
		spin := newTeam(p, false)
		spin.spin = true
		defer spin.close()
		modes = append(modes, scanMode{"spin1024", 1024, spin.dispatch})
		for _, m := range modes {
			if m.dispatch != nil {
				measure(t, fmt.Sprintf("empty/%t/%s", lock, m.name), func() cycle {
					return cycle{func() { m.dispatch((population+m.size-1)/m.size, func(int) {}) }, func() {}}
				})
			}
			for _, replay := range []bool{false, true} {
				name := fmt.Sprintf("scan/%t/%t/%s", lock, replay, m.name)
				var a phases
				measure(t, name, func() cycle {
					x := newPipeline()
					x.collect(m.size, inline)
					frozen := make(buffers[request], len(x.parts))
					for i, v := range x.parts {
						frozen[i] = slices.Clone(v)
					}
					var last atomic.Int64
					var start time.Time
					// Record completion once per range in this diagnostic.
					var dispatch ecs.RangeDispatch = func(n int, run func(int)) {
						start = time.Now()
						m.dispatch(n, func(i int) {
							run(i)
							v := time.Since(start).Nanoseconds()
							for old := last.Load(); v > old; old = last.Load() {
								if last.CompareAndSwap(old, v) {
									break
								}
							}
						})
					}
					sum := 0
					return cycle{func() {
						last.Store(0)
						s := time.Now()
						x.collect(m.size, dispatch)
						j := time.Now()
						end := j
						if m.size == 0 {
							start = s
						} else {
							end = start.Add(time.Duration(last.Load()))
						}
						parts := x.parts
						if replay {
							parts = frozen
						}
						x.keys(parts)
						k := time.Now()
						x.rank()
						r := time.Now()
						x.claim()
						c := time.Now()
						x.release()
						u := time.Now()
						for _, part := range frozen {
							for _, v := range part {
								sum += x.actors.Get(v.actor).Timer
							}
						}
						a.add(s, start, end, j, k, r, c, u, time.Now())
					}, func() {
						for i, v := range frozen {
							if !slices.Equal(v, x.parts[i]) {
								panic("input")
							}
						}
						runtime.KeepAlive(sum)
					}}
				})
				a.report(name)
			}
		}
	}
}
