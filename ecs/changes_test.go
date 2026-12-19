package ecs

import (
	"fmt"
	"maps"
	"math/rand/v2"
	stdslices "slices"
	"testing"
	"unsafe"
)

func TestChangeTracker(t *testing.T) {
	w := NewWorld(1)
	m := NewMap[int](w)
	expectPanics(t, func() { NewChangeTracker[int](w, 0) })
	tr := NewChangeTracker[int](w, 4)
	start := tr.Cursor()
	e := m.NewEntity(new(int))
	tr.Edit(e, func(v *int) { *v++ })
	mid := tr.Cursor()
	m.Remove(e)
	expectPanics(t, func() { tr.Mark(e) })
	m.Add(e, new(int))
	changes, next, ok := tr.Since(start, nil)
	expectEqual(t, true, ok)
	expectEqual(t, 4, len(changes))
	for _, c := range changes {
		expectEqual(t, Change{e, ChangeRefresh}, c)
	}
	w.RemoveEntity(e)
	fresh := m.NewEntity(new(int))
	expectEqual(t, e.ID(), fresh.ID())
	changes, _, ok = tr.Since(mid, nil)
	expectEqual(t, true, ok)
	expectEqual(t, 4, len(changes))
	expectEqual(t, Change{e, ChangeRemove}, changes[2])
	expectEqual(t, Change{fresh, ChangeRefresh}, changes[3])
	changes, _, ok = tr.Since(start, nil)
	expectEqual(t, false, ok)
	expectEqual(t, 0, len(changes))
	w.Reset()
	_, after, ok := tr.Since(next, nil)
	expectEqual(t, false, ok)
	m.NewBatch(3, new(int))
	changes, _, ok = tr.Since(after, nil)
	expectEqual(t, true, ok)
	expectEqual(t, 3, len(changes))
	tr.Close()
	expectPanics(t, func() { tr.Cursor() })
	w.Reset()
	expectEqual(t, (*changeIndex)(nil), w.storage.observers.changes)
}

func TestChangeTrackerReaders(t *testing.T) {
	w := NewWorld(1)
	m := NewMap[int](w)
	other := NewMap[bool](w)
	tr := NewChangeTracker[int](w, 16)
	filter := NewFilter1[int](w)
	scan := func() map[Entity]int {
		values := map[Entity]int{}
		q := filter.Query()
		for q.Next() {
			values[q.Entity()] = *q.Get()
		}
		return values
	}
	readers := [2]ChangeCursor{tr.Cursor(), tr.Cursor()}
	baselines := [2]map[Entity]int{{}, {}}
	rng := rand.New(rand.NewPCG(23, 71))
	var entities []Entity
	for i := range 2000 {
		if i%233 == 232 {
			w.Reset()
			entities = nil
		}
		if len(entities) == 0 || rng.IntN(5) == 0 {
			entities = append(entities, w.NewEntity())
		}
		j := rng.IntN(len(entities))
		e := entities[j]
		switch rng.IntN(7) {
		case 0:
			w.RemoveEntity(e)
			entities = stdslices.Delete(entities, j, j+1)
		case 1:
			if other.Has(e) {
				other.Remove(e)
			} else {
				other.Add(e, new(bool))
			}
		default:
			if !m.Has(e) {
				m.Add(e, &i)
			} else {
				switch rng.IntN(3) {
				case 0:
					m.Remove(e)
				case 1:
					m.Set(e, &i)
				default:
					*m.Get(e) = i
					tr.Mark(e)
				}
			}
		}
		for r, period := range []int{3, 29} {
			if i%period != 0 {
				continue
			}
			changes, next, ok := tr.Since(readers[r], nil)
			retry, again, complete := tr.Since(readers[r], nil)
			unique, pos, full := tr.SinceUnique(readers[r], nil)
			seen := map[Entity]bool{}
			var expected []Change
			for _, c := range changes {
				if !seen[c.Entity] {
					seen[c.Entity] = true
					expected = append(expected, c)
				}
			}
			if !stdslices.Equal(unique, expected) || next != pos || ok != full {
				t.Fatalf("unique reader %d at step %d", r, i)
			}
			if !stdslices.Equal(changes, retry) || next != again || ok != complete {
				t.Fatal("retry changed")
			}
			if !ok {
				baselines[r] = scan()
			} else {
				for _, c := range changes {
					if c.Kind == ChangeRemove {
						delete(baselines[r], c.Entity)
					} else {
						baselines[r][c.Entity] = *m.Get(c.Entity)
					}
				}
				if !maps.Equal(scan(), baselines[r]) {
					t.Fatalf("reader %d at step %d", r, i)
				}
			}
			readers[r] = next
		}
	}
}

var changeSum int

func BenchmarkChanges(b *testing.B) {
	const count = 10000
	for _, percent := range []int{0, 1, 10, 100} {
		for _, mode := range []string{"disabled", "scan", "tracked"} {
			b.Run(fmt.Sprintf("%s/%d", mode, percent), func(b *testing.B) {
				w := NewWorld(count)
				m := NewMap[int](w)
				f := NewFilter1[int](w)
				entities := make([]Entity, count)
				for i := range entities {
					entities[i] = m.NewEntity(new(int))
				}
				n := count * percent / 100
				var tr *ChangeTracker[int]
				var cursor ChangeCursor
				var scratch []Change
				if mode == "tracked" {
					tr = NewChangeTracker[int](w, count)
					cursor = tr.Cursor()
					scratch = make([]Change, 0, count)
				}
				for b.Loop() {
					for _, e := range entities[:n] {
						*m.Get(e)++
						if tr != nil {
							tr.Mark(e)
						}
					}
					sum := 0
					if tr != nil {
						var ok bool
						scratch, cursor, ok = tr.Since(cursor, scratch[:0])
						if !ok {
							b.Fatal("overflow")
						}
						for _, c := range scratch {
							sum += *m.Get(c.Entity)
						}
					} else if mode == "scan" {
						q := f.Query()
						for q.Next() {
							sum += *q.Get()
						}
					}
					changeSum = sum
				}
				if tr != nil {
					b.ReportMetric(float64(len(tr.log.ring))*float64(unsafe.Sizeof(Entity{})), "ring-B")
				}
			})
		}
	}
}

func TestChangeTrackerBatches(t *testing.T) {
	w := NewWorld(1)
	m := NewMap[int](w)
	tr := NewChangeTracker[int](w, 10)
	other := NewChangeTracker[bool](w, 10)
	defer other.Close()
	_, _, ok := tr.Since(other.Cursor(), nil)
	expectEqual(t, false, ok)
	cursor := tr.Cursor()
	check := func(kind ChangeKind) {
		t.Helper()
		changes, next, complete := tr.Since(cursor, nil)
		expectEqual(t, true, complete)
		expectEqual(t, 4, len(changes))
		for _, c := range changes {
			expectEqual(t, kind, c.Kind)
		}
		cursor = next
	}
	w.NewEntities(4, nil)
	all := NewFilter0(w)
	m.AddBatch(all.Batch(), new(int))
	check(ChangeRefresh)
	m.RemoveBatch(all.Batch(), nil)
	check(ChangeRemove)
	m.AddBatch(all.Batch(), new(int))
	check(ChangeRefresh)
	w.RemoveEntities(all.Batch(), nil)
	check(ChangeRemove)
	tr.Close()
	expectPanics(t, func() { tr.Mark(w.NewEntity()) })
}

func TestChangeTrackerRelations(t *testing.T) {
	type parent struct{ RelationMarker }
	w := NewWorld(1)
	m := NewMap[parent](w)
	tr := NewChangeTracker[parent](w, 4)
	target := w.NewEntity()
	e := m.NewEntity(new(parent), target)
	cur := tr.Cursor()
	w.RemoveEntity(target)
	changes, _, ok := tr.Since(cur, nil)
	expectEqual(t, true, ok)
	expectEqual(t, 1, len(changes))
	expectEqual(t, Change{e, ChangeRefresh}, changes[0])
}
