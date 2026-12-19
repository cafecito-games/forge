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
	w.checkReservation(ids, total)
	if total > 0 {
		w.storage.reserveTable(ids, total)
	}
}

func (w *World) checkReservation(ids []ID, total int) {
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
}

// reserveTable resolves the exact table, applying the minimum on first allocation.
func (s *storage) reserveTable(ids []ID, total int) tableID {
	t, _ := s.findOrCreateTableAdd(&s.tables[0], ids, nil, &bitMask{}, 0, total)
	if uint32(total) > t.cap {
		t.adjustCapacity(uint32(total))
	}
	return t.id
}

// ReserveEntities ensures index space for total live entities across all tables.
// It does not create entities or resize tables. Existing component pointers and
// borrows stay valid. Reset and Shrink retain the space. Like other structural
// operations it requires an unlocked world. Negative or overflowing totals panic.
func (w *World) ReserveEntities(total int) {
	w.checkLocked()
	if total < 0 || uint64(total) > math.MaxUint32-reservedEntities || total > math.MaxInt/int(entityIndexSize)-reservedEntities {
		panic("invalid entity index capacity")
	}
	s := &w.storage
	capacity := total + reservedEntities
	if capacity > cap(s.entities) {
		// Reset keeps generation history beyond len. Preserve it so an ID
		// recycled after growth cannot make a pre-reset handle live again.
		n := max(len(s.entities), s.entityPool.highWater)
		entries := make([]entityIndex, n, capacity)
		copy(entries, s.entities[:n])
		s.entities = entries[:len(s.entities)]
	}
	if capacity > cap(s.isTarget) {
		targets := make([]bool, len(s.isTarget), capacity)
		copy(targets, s.isTarget)
		s.isTarget = targets
	}
}
