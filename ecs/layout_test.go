package ecs

import (
	"fmt"
	"testing"
)

func TestLayout(t *testing.T) {
	w := NewWorld(1)
	b := NewLayoutBuilder(w)
	p := SlotFor[*int](b)
	expectPanics(t, func() { SlotFor[*int](b) })
	expectPanics(t, func() { SlotFor[struct{ RelationMarker }](b) })
	layoutGroup[[0]byte](b)
	layoutGroup[[1]byte](b)
	l := b.Build()
	expectPanics(t, func() { SlotFor[int](b) })
	foreign := SlotFor[*int](NewLayoutBuilder(w))
	m := NewMap1[*int](w)
	calls := 0
	var want *int
	Observe(OnCreateEntity).Do(func(e Entity) {
		calls++
		expectEqual(t, want, *m.Get(e))
	}).Register(w)
	var stale InitRow
	expectPanics(t, func() {
		l.NewEntityFn(func(r InitRow) {
			stale = r
			p.Set(r, new(int))
			w.NewEntity()
		})
	})
	expectEqual(t, 0, calls)
	expectEqual(t, 0, w.storage.tables[l.state.table].Len())
	expectPanics(t, func() { p.Set(stale, nil) })
	e := l.NewEntityFn(func(r InitRow) {
		expectPanics(t, func() { p.Set(stale, nil) })
		expectPanics(t, func() { foreign.Set(r, nil) })
	})
	w.RemoveEntity(e)
	for i := range 100 {
		want = &i
		e = l.NewEntityFn(func(r InitRow) { p.Set(r, want) })
	}
	w.RemoveEntity(e)
	want = nil
	l.NewEntityFn(nil)
	expectEqual(t, 102, calls)
	w.Reset()
	expectEqual(t, (*int)(nil), *m.Get(l.NewEntityFn(nil)))
}

type layoutValue[T any] struct {
	_ [0]T
	X int
}

func layoutSetter[T any](b *LayoutBuilder) func(InitRow) {
	s := SlotFor[layoutValue[T]](b)
	return func(r InitRow) { s.Set(r, layoutValue[T]{X: 1}) }
}

func layoutGroup[T any](b *LayoutBuilder) []func(InitRow) {
	return []func(InitRow){
		layoutSetter[[0]T](b), layoutSetter[[1]T](b), layoutSetter[[2]T](b), layoutSetter[[3]T](b),
		layoutSetter[[4]T](b), layoutSetter[[5]T](b), layoutSetter[[6]T](b), layoutSetter[[7]T](b),
	}
}

func benchmarkLayout(w *World, n int) (*Layout, []func(InitRow)) {
	builder := NewLayoutBuilder(w)
	var setters []func(InitRow)
	for _, group := range []func(*LayoutBuilder) []func(InitRow){
		layoutGroup[[0]byte], layoutGroup[[1]byte], layoutGroup[[2]byte], layoutGroup[[3]byte],
		layoutGroup[[4]byte], layoutGroup[[5]byte], layoutGroup[[6]byte], layoutGroup[[7]byte],
	} {
		setters = append(setters, group(builder)...)
		if len(setters) == n {
			break
		}
	}
	return builder.Build(), setters
}

func BenchmarkLayout(b *testing.B) {
	for _, n := range []int{8, 32, 64} {
		b.Run(fmt.Sprintf("build/%d", n), func(b *testing.B) {
			w := NewWorld(1)
			for b.Loop() {
				benchmarkLayout(w, n)
			}
		})
		for _, kind := range []string{"layout", "dynamic", "map"} {
			if kind == "map" && n != 8 {
				continue
			}
			b.Run(fmt.Sprintf("%s/%d", kind, n), func(b *testing.B) {
				w := NewWorld(1024)
				l, setters := benchmarkLayout(w, n)
				ids := l.state.ids
				u := w.Unsafe()
				initRow := func(r InitRow) {
					for _, set := range setters {
						set(r)
					}
				}
				spawn := func() { l.NewEntityFn(initRow) }
				switch kind {
				case "dynamic":
					spawn = func() {
						e := u.NewEntity(ids...)
						for _, id := range ids {
							*(*int)(u.Get(e, id)) = 1
						}
					}
				case "map":
					m := NewMap8[layoutValue[[0][0]byte], layoutValue[[1][0]byte], layoutValue[[2][0]byte], layoutValue[[3][0]byte], layoutValue[[4][0]byte], layoutValue[[5][0]byte], layoutValue[[6][0]byte], layoutValue[[7][0]byte]](w)
					spawn = func() {
						m.NewEntityFn(func(a *layoutValue[[0][0]byte], b *layoutValue[[1][0]byte], c *layoutValue[[2][0]byte], d *layoutValue[[3][0]byte], e *layoutValue[[4][0]byte], f *layoutValue[[5][0]byte], g *layoutValue[[6][0]byte], h *layoutValue[[7][0]byte]) {
							a.X, b.X, c.X, d.X, e.X, f.X, g.X, h.X = 1, 1, 1, 1, 1, 1, 1, 1
						})
					}
				}
				for i := 0; b.Loop(); i++ {
					if i%1024 == 0 {
						b.StopTimer()
						w.Reset()
						b.StartTimer()
					}
					spawn()
				}
				b.ReportMetric(float64(len(w.storage.archetypes)), "archetypes")
			})
		}
	}
}
