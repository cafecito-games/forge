package ecs

// LayoutBuilder collects typed slots for one world. Copies share the same declarations.
type LayoutBuilder struct{ state *layoutState }

type layoutState struct {
	world *World
	ids   []ID
	mask  bitMask
	table tableID
	epoch uint64 // odd only while the next row is being initialized
	row   uint32
	built bool
}

// NewLayoutBuilder starts a relation-free layout for world.
func NewLayoutBuilder(world *World) *LayoutBuilder {
	return &LayoutBuilder{state: &layoutState{world: world}}
}

// Slot identifies a component in exactly one layout.
type Slot[T any] struct {
	_     [0]*T // prevent conversions between different slot types
	state *layoutState
	id    ID
}

// SlotFor declares T. It panics for duplicates, relations or a finalized builder.
func SlotFor[T any](b *LayoutBuilder) Slot[T] {
	s := b.state
	if s.built {
		panic("layout already built")
	}
	id := ComponentID[T](s.world)
	if s.mask.Get(id.id) {
		panic("duplicate layout component")
	}
	if s.world.storage.registry.IsRelation[id.id] {
		panic("layouts do not support relations")
	}
	s.mask.Set(id.id)
	s.ids = append(s.ids, id)
	return Slot[T]{state: s, id: id}
}

// SlotFor declares T in this layout. It panics for duplicates, relations or a finalized builder.
// It is equivalent to the function [SlotFor].
func (b *LayoutBuilder) SlotFor[T any]() Slot[T] {
	return SlotFor[T](b)
}

// Layout creates entities with a fixed component set. It survives [World.Reset].
type Layout struct{ state *layoutState }

// Build finalizes the declarations and resolves the exact table. The world must be unlocked.
func (b *LayoutBuilder) Build() *Layout {
	return b.BuildWithCapacity(0)
}

// BuildWithCapacity finalizes the layout with room for at least total rows,
// including existing entities. A zero total is equivalent to [LayoutBuilder.Build].
// Repeated calls may grow the same table, invalidating component pointers and
// checked borrows. See [Map.Reserve] for limits and locking requirements.
func (b *LayoutBuilder) BuildWithCapacity(total int) *Layout {
	s := b.state
	if total == 0 {
		s.world.checkLocked()
	} else {
		s.world.checkReservation(s.ids, total)
	}
	if !s.built || total > 0 {
		s.table = s.world.storage.reserveTable(s.ids, total)
		s.built = true
	}
	return &Layout{state: s}
}

// InitRow is valid only during its own [Layout.NewEntityFn], [Layout.NewBatchFn]
// or [Layout.AppendBatchFn] callback.
type InitRow struct {
	state *layoutState
	epoch uint64
}

// Set assigns value to this slot. It panics for expired or foreign rows.
func (slot Slot[T]) Set(row InitRow, value T) {
	s := slot.state
	if s == nil || s != row.state || s.epoch != row.epoch || row.epoch%2 == 0 {
		panic("invalid layout row")
	}
	t := &s.world.storage.tables[s.table]
	*(*T)(t.Get(slot.id, uintptr(s.row))) = value
}

// NewEntityFn initializes a zeroed row under a structural lock, then creates
// the entity and fires creation observers. A nil callback leaves all values zero.
// If fn panics, the row is cleared and the panic propagates without creating an entity.
func (l *Layout) NewEntityFn(fn func(InitRow)) Entity {
	s := l.state
	w := s.world
	w.checkLocked()
	t := &w.storage.tables[s.table]
	if fn != nil {
		t.Extend(1)
		s.initialize(t, fn)
	}
	e, _ := w.storage.createEntity(s.table)
	w.storage.observers.FireCreateEntityIfHas(e, &s.mask)
	return e
}

func (s *layoutState) initialize(t *table, fn func(InitRow)) {
	lock := s.world.lock()
	s.row = t.len
	s.epoch++
	done := false
	defer func() {
		s.epoch++
		s.world.unlock(lock)
		if !done {
			t.zeroAllColumns(uintptr(t.len))
		}
	}()
	fn(InitRow{state: s, epoch: s.epoch})
	done = true
}

// NewBatchFn initializes count zeroed rows in order under a structural lock.
// A nil callback leaves all components zero. Rows and IDs become visible together
// after initialization. An initializer panic discards the whole batch, retaining
// any capacity growth. Creation observers run under the lock after commit.
// A panic in an observer leaves the batch committed. Invalid counts panic.
func (l *Layout) NewBatchFn(count int, fn func(int, InitRow)) {
	s := l.state
	w := s.world
	w.checkLocked()
	if count == 0 {
		return
	}
	storage := &w.storage
	t := &storage.tables[s.table]
	if count < 0 || uint64(count) > 1<<31-uint64(t.len) {
		panic("invalid layout batch size")
	}
	start := t.Len()
	t.Extend(uint32(count))
	lock := w.lock()
	defer w.unlock(lock)
	if fn != nil {
		s.initializeBatch(t, count, fn)
	}
	storage.createEntities(t, count)
	if storage.observers.HasObservers(OnCreateEntity) {
		storage.observers.FireCreateEntityBatch(t, start, &s.mask)
	}
}

// AppendBatchFn creates a batch like [Layout.NewBatchFn] and appends the
// committed entities to dst in initializer order, including recycled IDs.
// It reuses available capacity in dst. A zero count leaves dst unchanged.
// If the initializer panics, no entities are created. If a creation observer
// panics, the batch stays committed. In either case no handles are appended.
func (l *Layout) AppendBatchFn(dst []Entity, count int, fn func(int, InitRow)) []Entity {
	s := l.state
	l.NewBatchFn(count, fn)
	if count == 0 {
		return dst
	}

	// Creation observers run under the structural lock, so the new rows
	// still occupy the tail of the table in initializer order.
	t := &s.world.storage.tables[s.table]
	end := t.Len()
	return append(dst, t.entities.data.Interface().([]Entity)[end-count:end]...)
}

func (s *layoutState) initializeBatch(t *table, count int, fn func(int, InitRow)) {
	defer func() {
		// An odd epoch means the callback did not return. Clear even the
		// unfinished row so a later spawn cannot inherit partially written data.
		if s.epoch%2 != 0 {
			s.epoch++
			for i := range t.columns {
				t.columns[i].ZeroRange(t.len, s.row-t.len+1)
			}
		}
	}()
	for i := range count {
		s.row = t.len + uint32(i)
		s.epoch++
		fn(i, InitRow{state: s, epoch: s.epoch})
		s.epoch++
	}
}
