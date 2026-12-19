package main

import (
	"slices"

	"github.com/cafecito-games/forge/ecs"
)

// buffers retains per-partition capacity across successful and failed phases.
// Values in this example hold no pointers to world storage.
type buffers[T any] [][]T

func (b *buffers[T]) reset(n int) {
	if n > cap(*b) {
		*b = slices.Grow(*b, n-len(*b))
	}
	*b = (*b)[:n]
	for i := range *b {
		(*b)[i] = (*b)[i][:0]
	}
}

type dirty struct {
	local  buffers[ecs.Entity]
	seen   map[ecs.Entity]struct{}
	merged []ecs.Entity
}

// unique runs on the owner. The order is partition index, then emission order.
func (d *dirty) unique() []ecs.Entity {
	if d.seen == nil {
		d.seen = make(map[ecs.Entity]struct{})
	}
	clear(d.seen)
	d.merged = d.merged[:0]
	for _, slot := range d.local {
		for _, e := range slot {
			if _, ok := d.seen[e]; ok {
				continue
			}
			d.seen[e] = struct{}{}
			d.merged = append(d.merged, e)
		}
	}
	return d.merged
}

func (d *dirty) update(f *ecs.Filter1[subject], tracker *ecs.ChangeTracker[subject], dispatch ecs.RangeDispatch) {
	f.Ranges(256, func(n int, run func(int)) {
		d.local.reset(n)
		dispatch(n, run)
	}, func(i int, r ecs.Range1[subject]) {
		for r.Next() {
			r.Get().Value++
			d.local[i] = append(d.local[i], r.Entity())
		}
	})
	// The traversal joined successfully. Rows are disjoint and each emitted
	// once, so skip deduplication. For repeated emissions use d.unique().
	for _, slot := range d.local {
		tracker.MarkBatch(slot)
	}
}
