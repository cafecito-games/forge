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
	local      buffers[ecs.Entity]
	seen       []ecs.Entity
	collisions map[ecs.Entity]struct{}
	merged     []ecs.Entity
}

// unique runs on the owner. The order is partition index, then emission order.
func (d *dirty) unique() []ecs.Entity {
	// Bound scratch by emissions, even for a sparse world with large IDs.
	n := 0
	for _, slot := range d.local {
		n += len(slot)
	}
	if cap(d.seen) < n {
		d.seen = make([]ecs.Entity, n)
	}
	seen := d.seen[:n]
	clear(seen)
	clear(d.collisions)
	d.merged = d.merged[:0]
	for _, slot := range d.local {
		for _, e := range slot {
			cell := &seen[uint(e.ID())%uint(n)]
			if !e.IsZero() && *cell == e {
				continue
			}
			if !e.IsZero() && cell.IsZero() {
				*cell = e
			} else {
				// Preserve recycled generations, collisions and invalid zero handles
				// (which the tracker must reject instead of silently skipping).
				if d.collisions == nil {
					d.collisions = make(map[ecs.Entity]struct{})
				}
				if _, ok := d.collisions[e]; ok {
					continue
				}
				d.collisions[e] = struct{}{}
			}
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
