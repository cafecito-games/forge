package ecs

import "math/bits"

// ChangeKind describes how to update a consumer's baseline.
type ChangeKind uint8

const (
	// ChangeRefresh means the component is present and should be read again.
	ChangeRefresh ChangeKind = iota
	// ChangeRemove means this entity generation no longer has the component.
	ChangeRemove
)

// Change is a candidate for refreshing or deleting a baseline entry.
type Change struct {
	Entity Entity
	Kind   ChangeKind
}

// ChangeCursor is an independent position in a tracker's bounded history.
type ChangeCursor struct {
	epoch *byte
	next  uint64
}

// ChangeTracker records component events and explicit marks for T.
// Raw pointer writes require Mark. Serialize access with world mutations.
// The world retains the tracker until Close.
type ChangeTracker[T any] struct {
	mapper *Map[T]
	log    *changeLog
}

type changeLog struct {
	cursor     ChangeCursor
	ring       []Entity
	seen       []Entity
	collisions map[Entity]struct{}
	observers  []*Observer
}

func (l *changeLog) record(e Entity) {
	l.ring[l.cursor.next%uint64(len(l.ring))] = e
	l.cursor.next++
}

func (l *changeLog) reset(w *World) {
	l.cursor = ChangeCursor{epoch: new(byte)}
	for _, obs := range l.observers {
		obs.Register(w)
	}
}

// NewChangeTracker starts tracking T in world with space for capacity events.
// Create and close trackers outside queries and observer callbacks.
// Capacity must be positive. Establish a baseline separately after taking a cursor.
// Tracking continues across [World.Reset], which invalidates all prior cursors.
func NewChangeTracker[T any](world *World, capacity int) *ChangeTracker[T] {
	world.checkLocked()
	if capacity <= 0 {
		panic("change tracker capacity must be positive")
	}
	m := NewMap[T](world)
	l := &changeLog{ring: make([]Entity, capacity)}
	if world.storage.registry.IsRelation[m.id.id] {
		l.observers = append(l.observers, Observe(OnAddRelations).For(C[T]()).Do(l.record))
	}
	l.reset(world)
	world.storage.observers.addTracker(m.id, l)
	return &ChangeTracker[T]{mapper: m, log: l}
}

// Close stops tracking and releases the history. Do not use the tracker afterwards.
// Call outside queries and observer callbacks.
func (t *ChangeTracker[T]) Close() {
	w := t.mapper.world
	if t.log.ring == nil {
		return
	}
	w.checkLocked()
	for _, obs := range t.log.observers {
		obs.Unregister(w)
	}
	w.storage.observers.removeTracker(t.mapper.id, t.log)
	*t.log = changeLog{}
}

// Cursor returns a position immediately after the latest event.
func (t *ChangeTracker[T]) Cursor() ChangeCursor {
	if t.log.ring == nil {
		panic("change tracker closed")
	}
	return t.log.cursor
}

// Mark records a possible in-place change. It panics for dead entities or missing T.
func (t *ChangeTracker[T]) Mark(e Entity) {
	if t.log.ring == nil {
		panic("change tracker closed")
	}
	if !t.mapper.Has(e) {
		panic("cannot mark a missing component")
	}
	t.log.record(e)
}

// Edit marks e and calls fn with its component under a structural lock.
// A panic in fn leaves the mark in place.
func (t *ChangeTracker[T]) Edit(e Entity, fn func(*T)) {
	t.Mark(e)
	w := t.mapper.world
	lock := w.lock()
	defer w.unlock(lock)
	fn(t.mapper.GetUnchecked(e))
}

// Since appends candidates to dst in event order, returning a new cursor.
// Entries may repeat. Each describes membership at read time, including after
// removal and re-addition. Read between operations, outside event callbacks.
// On overflow, reset or a foreign cursor, it returns dst unchanged and false.
// Rebuild the baseline before adopting the returned cursor in that case.
func (t *ChangeTracker[T]) Since(from ChangeCursor, dst []Change) ([]Change, ChangeCursor, bool) {
	return t.since(from, dst, false)
}

// SinceUnique is like Since, but appends each full entity handle only once,
// in first-event order. It reports membership at read time. Repeated events
// still consume history. It reuses a set bounded by the ring capacity, so
// serialize calls on the same tracker. The prefix already in dst is ignored.
func (t *ChangeTracker[T]) SinceUnique(from ChangeCursor, dst []Change) ([]Change, ChangeCursor, bool) {
	return t.since(from, dst, true)
}

func (t *ChangeTracker[T]) since(from ChangeCursor, dst []Change, unique bool) ([]Change, ChangeCursor, bool) {
	end := t.Cursor()
	size := uint64(len(t.log.ring))
	if from.epoch != end.epoch || end.next-from.next > size {
		return dst, end, false
	}
	var seen []Entity
	if n := int(end.next - from.next); unique && n > 1 {
		if cap(t.log.seen) < n {
			t.log.seen = make([]Entity, min(len(t.log.ring), max(n, 2*cap(t.log.seen))))
		}
		seen = t.log.seen[:n]
		clear(seen)
		if len(t.log.collisions) > 4*n {
			t.log.collisions = nil
		} else {
			clear(t.log.collisions)
		}
	}
	for i := from.next; i != end.next; i++ {
		e := t.log.ring[i%size]
		if seen != nil {
			// Fibonacci hashing spreads regularly spaced IDs across the
			// interval. The high product maps the hash into [0, len(seen)).
			index, _ := bits.Mul64(uint64(e.id)*0x9e3779b97f4a7c15, uint64(len(seen)))
			slot := &seen[index]
			if *slot == e {
				continue
			}
			if slot.IsZero() {
				*slot = e
			} else if !t.log.firstCollision(e) {
				continue
			}
		}
		kind := ChangeRefresh
		if !t.mapper.world.Alive(e) || !t.mapper.HasUnchecked(e) {
			kind = ChangeRemove
		}
		dst = append(dst, Change{Entity: e, Kind: kind})
	}
	return dst, end, true
}

// Keep colliding IDs and recycled generations distinct without probing.
func (l *changeLog) firstCollision(e Entity) bool {
	if l.collisions == nil {
		l.collisions = make(map[Entity]struct{})
	}
	if _, ok := l.collisions[e]; ok {
		return false
	}
	l.collisions[e] = struct{}{}
	return true
}

// MarkBatch records entities in order, including duplicates, like successive
// calls to Mark. Serialize with all tracker operations after workers join.
// A dead entity or missing component panics after recording the valid prefix.
// An empty batch is a no-op unless the tracker is closed, which always panics.
func (t *ChangeTracker[T]) MarkBatch(entities []Entity) {
	log := t.log
	if log.ring == nil {
		panic("change tracker closed")
	}
	// Wrap by comparison inside the batch instead of dividing for each event.
	slot := int(log.cursor.next % uint64(len(log.ring)))
	for _, e := range entities {
		if !t.mapper.Has(e) {
			panic("cannot mark a missing component")
		}
		log.ring[slot] = e
		log.cursor.next++
		slot++
		if slot == len(log.ring) {
			slot = 0
		}
	}
}
