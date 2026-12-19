package ecs

// LayoutBuilder collects typed slots for one world. Copies share the same declarations.
type LayoutBuilder struct{ state *layoutState }

type layoutState struct {
	world *World
	ids   []ID
	mask  bitMask
	table tableID
	epoch uint64 // odd only while the next row is being initialized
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

// Layout creates entities with a fixed component set. It survives [World.Reset].
type Layout struct{ state *layoutState }

// Build finalizes the declarations and resolves the exact table. The world must be unlocked.
func (b *LayoutBuilder) Build() *Layout {
	s := b.state
	s.world.checkLocked()
	if !s.built {
		storage := &s.world.storage
		t, _ := storage.findOrCreateTableAdd(&storage.tables[0], s.ids, nil, &bitMask{}, 0, 0)
		s.table = t.id
		s.built = true
	}
	return &Layout{state: s}
}

// InitRow is valid only during its [Layout.NewEntityFn] callback.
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
	*(*T)(t.Get(slot.id, uintptr(t.len))) = value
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
