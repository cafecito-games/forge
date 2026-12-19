package ecs

// RangeDispatch schedules a synchronous traversal. Call run exactly once for
// every index in [0, count) on success. Indices are fixed before dispatch and
// identify scratch slots for this invocation, independent of scheduling.
// A serial loop is valid. Never retain run or a cursor. On worker panic,
// stop scheduling, join all workers and re-panic on the dispatching goroutine.
// Direct writes are not rolled back. Keep filters, registration and storage
// stable. Protect indirect shared data and merge tracker marks after joining.
type RangeDispatch func(count int, run func(int))

type rowSpan struct {
	table      *table
	start, end int
}

func planRanges(size, remaining int, next func() *table) []rowSpan {
	if size <= 0 {
		panic("range size must be positive")
	}
	// Use the count to preallocate for a large table and stop before
	// NextTable would close the query. The owner releases it after dispatch.
	if remaining == 0 {
		return nil
	}
	plan := make([]rowSpan, 0, 1+(remaining-1)/size)
	for remaining > 0 {
		t := next()
		remaining -= int(t.len)
		for start := 0; start < int(t.len); {
			end := start + min(size, int(t.len)-start)
			plan = append(plan, rowSpan{t, start, end})
			start = end
		}
	}
	return plan
}

func rangeColumn[T any](s rowSpan, storage *componentStorage) []T {
	data := storage.columns[s.table.id].data.Interface().([]T)
	return data[s.start:s.end:s.end]
}

type rangeRows struct {
	entities []Entity
	row      int
}

func (s rowSpan) rows() rangeRows {
	entities := s.table.entities.data.Interface().([]Entity)
	return rangeRows{entities[s.start:s.end:s.end], -1}
}

// Next advances to the next row in this partition.
func (r *rangeRows) Next() bool {
	if r.row < len(r.entities) {
		r.row++
	}
	return r.row < len(r.entities)
}

// Entity returns the current entity.
func (r *rangeRows) Entity() Entity { return r.entities[r.row] }
