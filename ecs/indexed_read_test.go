package ecs

import (
	"sync"
	"testing"
)

func TestSharedCheckedReads(t *testing.T) {
	w := NewWorld()
	one := NewMap1[[]int](w)
	two := NewMap2[[]int, map[int]int](w)
	values := []int{1, 2, 3}
	e := one.NewEntity(new(values[:2]))
	other := two.NewEntity(new(values[1:]), &map[int]int{2: 3})
	ref := one.Borrow(e)
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			for range 1000 {
				a, b := two.Get(e)
				c, d := two.Get(other)
				if a != one.Get(e) || b != nil || (*a)[1] != (*c)[0] || (*d)[2] != 3 {
					t.Error("inconsistent shared read")
					return
				}
			}
		})
	}
	wg.Wait()
	values[1]++
	w.RemoveEntity(e)
	next := one.NewEntity(&values)
	if next.ID() != e.ID() || next == e {
		t.Fatal("expected recycled handle")
	}
	expectPanics(t, func() { one.Get(e) })
	expectPanics(t, func() { two.Get(e) })
	if isDebug {
		expectPanics(t, func() { ref.Get() })
	}
}
