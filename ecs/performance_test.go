package ecs

import (
	"fmt"
	"math/rand/v2"
	"testing"
)

func BenchmarkBatchTargets(b *testing.B) {
	for _, n := range []int{4, 1024} {
		for _, mode := range []string{"scan", "cache", "fixed"} {
			for count := range 3 {
				if mode == "fixed" && count == 0 {
					continue
				}
				b.Run(fmt.Sprintf("%d/%s/%d", n, mode, count), func(b *testing.B) {
					w := NewWorld(16, 1)
					m := NewMap2[ChildOf, ChildOf2](w)
					p := w.NewEntity()
					var last Entity
					for range n {
						last = w.NewEntity()
						m.NewEntity(&ChildOf{}, &ChildOf2{}, RelIdx(0, p), RelIdx(1, last))
					}
					f := NewFilter2[ChildOf, ChildOf2](w)
					rel := []Relation{RelIdx(1, last), RelIdx(0, p)}[:count]
					if mode == "fixed" {
						f.Relations(rel[count-1])
						rel = rel[:count-1]
					}
					if mode != "scan" {
						f.Register()
					}
					batch := f.Batch(rel...)
					for b.Loop() {
						tabs := w.storage.getBatchTables(&batch)
						w.storage.slices.tables = tabs[:0]
					}
				})
			}
		}
	}
}

var readSum float64

func BenchmarkReads(b *testing.B) {
	for _, n := range []int{128, 10000, 1000000} {
		for _, shuffle := range []bool{false, true} {
			b.Run(fmt.Sprintf("%d/shuffle=%t", n, shuffle), func(b *testing.B) {
				w := NewWorld(n)
				m := NewMap1[CompA](w)
				es := make([]Entity, n)
				for i := range es {
					es[i] = m.NewEntity(&CompA{X: float64(i)})
				}
				if shuffle {
					rand.New(rand.NewPCG(1, 2)).Shuffle(n, func(i, j int) { es[i], es[j] = es[j], es[i] })
				}
				var sum float64
				for b.Loop() {
					for _, e := range es {
						sum += m.Get(e).X
					}
				}
				readSum = sum
			})
		}
	}
}

func BenchmarkLifetime(b *testing.B) {
	w := NewWorld(1024)
	e := w.NewEntity()
	b.Run("alive", func(b *testing.B) {
		for b.Loop() {
			if !w.Alive(e) {
				b.Fatal()
			}
		}
	})
	b.Run("reuse", func(b *testing.B) {
		for b.Loop() {
			w.RemoveEntity(e)
			e = w.NewEntity()
		}
	})
	b.Run("bulkReset", func(b *testing.B) {
		m := NewMap1[CompA](w)
		v := CompA{}
		for b.Loop() {
			w.Reset()
			m.NewBatch(1000, &v)
		}
	})
}

func BenchmarkIndexLookup(b *testing.B) {
	for _, n := range []int{8, 1024, 65536} {
		for _, stride := range []int{1, 32} {
			m := make(map[int]int, n)
			dense := make([]int, n*stride)
			for i := range n {
				m[i*stride] = i + 1
				dense[i*stride] = i + 1
			}
			for _, kind := range []string{"map", "dense"} {
				b.Run(fmt.Sprintf("%d/stride=%d/%s", n, stride, kind), func(b *testing.B) {
					sum := 0
					index := 0
					if kind == "map" {
						for b.Loop() {
							index = (index + 7919) & (n - 1)
							sum += m[index*stride]
						}
					} else {
						for b.Loop() {
							index = (index + 7919) & (n - 1)
							sum += dense[index*stride]
						}
					}
					readSum = float64(sum)
				})
			}
		}
	}
}

func BenchmarkTargetCleanup(b *testing.B) {
	for _, n := range []int{4, 1024} {
		b.Run(fmt.Sprint(n), func(b *testing.B) {
			w := NewWorld(16, 1)
			m := NewMap2[ChildOf, ChildOf2](w)
			others := make([]Entity, n)
			for i := range others {
				others[i] = w.NewEntity()
			}
			for b.Loop() {
				p := w.NewEntity()
				for _, target := range others {
					m.NewEntity(&ChildOf{}, &ChildOf2{}, RelIdx(0, p), RelIdx(1, target))
				}
				w.RemoveEntity(p)
				w.RemoveEntities(NewFilter1[ChildOf](w).Batch(), nil)
			}
		})
	}
}

func BenchmarkRelationQueries(b *testing.B) {
	for _, mode := range []string{"dynamic", "cached", "fixed"} {
		b.Run(mode, func(b *testing.B) {
			w := NewWorld()
			p, q := w.NewEntity(), w.NewEntity()
			m := NewMap2[ChildOf, ChildOf2](w)
			rel := []Relation{RelIdx(0, p), RelIdx(1, q)}
			m.NewEntity(&ChildOf{}, &ChildOf2{}, rel...)
			f := NewFilter2[ChildOf, ChildOf2](w)
			if mode == "fixed" {
				f.Relations(rel[0])
				rel = rel[1:]
			}
			if mode != "dynamic" {
				f.Register()
			}
			for b.Loop() {
				x := f.Query(rel...)
				y := f.Query(rel...)
				x.Close()
				y.Close()
			}
		})
	}
}
