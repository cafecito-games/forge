package ecs

import (
	"math"
	"testing"
)

func TestBuildWithCapacity(t *testing.T) {
	w := NewWorld(4)
	created := 0
	Observe(OnCreateEntity).Do(func(Entity) { created++ }).Register(w)
	b := NewLayoutBuilder(w)
	s := SlotFor[string](b)
	expectPanics(t, func() { b.BuildWithCapacity(-1) })
	expectPanics(t, func() { b.BuildWithCapacity(math.MaxInt) })
	p := SlotFor[*int](b)
	q := NewFilter0(w).Query()
	expectPanics(t, func() { b.BuildWithCapacity(12) })
	q.Close()
	expectEqual(t, 1, len(w.Stats().Archetypes))
	layout := b.BuildWithCapacity(12)
	expectPanics(t, func() { SlotFor[bool](b) })
	expectEqual(t, 12, w.Stats().Archetypes[1].Capacity)
	expectEqual(t, 0, w.Stats().Entities.Total)
	expectEqual(t, 0, created)
	value := 42
	e := layout.NewEntityFn(func(r InitRow) { p.Set(r, &value); s.Set(r, "first") })
	m := NewMap[string](w)
	ref := m.Borrow(e)
	ptr := ref.Get()
	b.Build()
	b.BuildWithCapacity(0)
	b.BuildWithCapacity(8)
	b.BuildWithCapacity(12)
	expectEqual(t, ptr, ref.Get())
	reversed := NewLayoutBuilder(w)
	SlotFor[*int](reversed)
	SlotFor[string](reversed)
	reversed.BuildWithCapacity(24)
	if isDebug {
		expectPanics(t, func() { ref.Get() })
	}
	expectEqual(t, 24, w.Stats().Archetypes[1].Capacity)
	b.BuildWithCapacity(48)
	expectEqual(t, 2, len(w.Stats().Archetypes))
	expectEqual(t, 48, w.Stats().Archetypes[1].Capacity)
	expectEqual(t, 1, w.Stats().Archetypes[1].Size)
	expectEqual(t, "first", *m.Get(e))
	expectEqual(t, &value, *NewMap[*int](w).Get(e))
	expectEqual(t, 1, created)
	expectEqual(t, 1, w.Stats().Observers)
	other := NewLayoutBuilder(w)
	SlotFor[bool](other)
	other.BuildWithCapacity(1)
	expectEqual(t, 4, w.Stats().Archetypes[2].Capacity)
}

type capacityField[T any] struct {
	Payload [64]byte
	Name    string
}

func BenchmarkBuildWithCapacity(b *testing.B) {
	for _, mode := range []string{"build-then-reserve", "build-with-capacity"} {
		b.Run(mode, func(b *testing.B) {
			for b.Loop() {
				w := NewWorld(32)
				builder := NewLayoutBuilder(w)
				SlotFor[capacityField[[0]byte]](builder)
				SlotFor[capacityField[[1]byte]](builder)
				SlotFor[capacityField[[2]byte]](builder)
				SlotFor[capacityField[[3]byte]](builder)
				SlotFor[capacityField[[4]byte]](builder)
				SlotFor[capacityField[[5]byte]](builder)
				SlotFor[capacityField[[6]byte]](builder)
				SlotFor[capacityField[[7]byte]](builder)
				SlotFor[capacityField[[8]byte]](builder)
				SlotFor[capacityField[[9]byte]](builder)
				SlotFor[capacityField[[10]byte]](builder)
				SlotFor[capacityField[[11]byte]](builder)
				SlotFor[capacityField[[12]byte]](builder)
				SlotFor[capacityField[[13]byte]](builder)
				SlotFor[capacityField[[14]byte]](builder)
				SlotFor[capacityField[[15]byte]](builder)
				SlotFor[capacityField[[16]byte]](builder)
				SlotFor[capacityField[[17]byte]](builder)
				SlotFor[capacityField[[18]byte]](builder)
				SlotFor[capacityField[[19]byte]](builder)
				SlotFor[capacityField[[20]byte]](builder)
				SlotFor[capacityField[[21]byte]](builder)
				SlotFor[capacityField[[22]byte]](builder)
				SlotFor[capacityField[[23]byte]](builder)
				SlotFor[capacityField[[24]byte]](builder)
				SlotFor[capacityField[[25]byte]](builder)
				SlotFor[capacityField[[26]byte]](builder)
				SlotFor[capacityField[[27]byte]](builder)
				SlotFor[capacityField[[28]byte]](builder)
				SlotFor[capacityField[[29]byte]](builder)
				SlotFor[capacityField[[30]byte]](builder)
				SlotFor[capacityField[[31]byte]](builder)
				var layout *Layout
				if mode == "build-then-reserve" {
					layout = builder.Build()
					layout.Reserve(1024)
				} else {
					layout = builder.BuildWithCapacity(1024)
				}
				layout.NewEntityFn(nil)
			}
		})
	}
}
