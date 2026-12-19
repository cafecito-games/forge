//go:build forge_debug

package ecs

import (
	"fmt"
	"reflect"
)

type tableRevision struct{ value uint64 }

func (r *tableRevision) invalidate() { r.value++ }

// Borrow checks a temporary component reference without retaining old columns.
type Borrow[T any] struct {
	_        [0]*T
	world    *World
	entity   Entity
	id       ID
	table    tableID
	row      uint32
	revision uint64
}

func borrow[T any](w *World, e Entity, id ID, ptr *T) Borrow[T] {
	if ptr == nil {
		return Borrow[T]{}
	}
	idx := w.storage.entities[e.id]
	return Borrow[T]{world: w, entity: e, id: id, table: idx.table, row: idx.row, revision: w.storage.tables[idx.table].revision.value}
}

// Get returns nil for an initially missing component and panics for stale
// borrows. Resizing or removing any row in the same table invalidates a borrow.
func (b Borrow[T]) Get() *T {
	if b.world == nil {
		return nil
	}
	if !b.world.Alive(b.entity) {
		b.stale("entity is dead or recycled")
	}
	s := &b.world.storage
	idx := s.entities[b.entity.id]
	t := &s.tables[idx.table]
	if !t.Has(b.id) {
		b.stale("component removed")
	}
	if idx.table != b.table || idx.row != b.row {
		b.stale("entity moved")
	}
	if t.revision.value != b.revision {
		b.stale("table resized or rows removed")
	}
	return (*T)(t.Get(b.id, uintptr(idx.row)))
}

func (b Borrow[T]) stale(reason string) {
	panic(fmt.Sprintf("stale borrow of %v for entity %d (generation %d): %s", reflect.TypeFor[T](), b.entity.id, b.entity.gen, reason))
}
