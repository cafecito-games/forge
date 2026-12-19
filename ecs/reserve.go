package ecs

import "math"

// Reserve ensures space for total rows in this layout, including existing rows.
// Growth invalidates pointers into this table. See [Map.Reserve].
func (l *Layout) Reserve(total int) {
	l.state.world.reserve(l.state.ids, total)
}

// Reserve ensures space for total rows with exactly the mapped components,
// including live rows. Growth invalidates pointers and borrows into this table.
// Reset retains capacity and Shrink can release it. Panics for a locked world,
// relations, negative counts or sizes beyond the table's growth range.
func (m *Map[T]) Reserve(total int) {
	m.world.reserve(m.ids[:], total)
}

func (w *World) reserve(ids []ID, total int) {
	w.checkLocked()
	// Normal growth rounds up to a power of two in a uint32.
	if total < 0 || uint64(total) > 1<<31 {
		panic("invalid table capacity")
	}
	s := &w.storage
	bytes := uint64(entitySize)
	for _, id := range ids {
		if s.registry.IsRelation[id.id] {
			panic("cannot reserve a relation table")
		}
		bytes += uint64(s.registry.Types[id.id].Size())
	}
	if uint64(total) > math.MaxInt/bytes {
		panic("table size overflow")
	}
	if total == 0 {
		return
	}
	t, _ := s.findOrCreateTableAdd(&s.tables[0], ids, nil, &bitMask{}, 0, total)
	if uint32(total) > t.cap {
		t.adjustCapacity(uint32(total))
	}
}
