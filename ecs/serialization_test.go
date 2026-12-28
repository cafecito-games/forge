package ecs

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestInvalidEntityEncoding(t *testing.T) {
	original := Entity{9, 7}
	for _, input := range []string{"null", "[]", "[1]", "[1,2,3]", "[null,1]", "[2,null]", "[-1,0]", "[1.5,0]", "[0,4294967296]", "{}", "[0,true]"} {
		e := original
		if e.UnmarshalJSON([]byte(input)) == nil || e != original {
			t.Errorf("accepted or modified entity for %s", input)
		}
	}
	for _, n := range []int{0, 7, 9} {
		e := original
		if e.UnmarshalBinary(make([]byte, n)) == nil || e != original {
			t.Fatal(n)
		}
	}
}

func TestInvalidDump(t *testing.T) {
	src := NewWorld()
	for range 4 {
		src.NewEntity()
	}
	src.RemoveEntity(newEntity(4))
	src.RemoveEntity(newEntity(5))
	for name, change := range map[string]func(*EntityDump){
		"short":     func(d *EntityDump) { d.Entities = d.Entities[:1] },
		"reserved":  func(d *EntityDump) { d.Entities[1].gen = 0 },
		"zero":      func(d *EntityDump) { d.Entities[0].id = 1 },
		"duplicate": func(d *EntityDump) { d.Alive[0] = 3 },
		"wildcard":  func(d *EntityDump) { d.Alive[0] = 1 },
		"missing":   func(d *EntityDump) { d.Alive = d.Alive[:1] },
		"outside":   func(d *EntityDump) { d.Alive[0] = 99 },
		"identity":  func(d *EntityDump) { d.Entities[2].id = 3 },
		"count":     func(d *EntityDump) { d.Available = ^uint32(0) },
		"head":      func(d *EntityDump) { d.Next = 99 },
		"cycle":     func(d *EntityDump) { d.Entities[4].id = 5 },
		"loop":      func(d *EntityDump) { d.Entities[5].id = 5 },
		"overlap":   func(d *EntityDump) { d.Entities[5].id = 3 },
		"link":      func(d *EntityDump) { d.Entities[5].id = 99 },
		"early":     func(d *EntityDump) { d.Entities[5].id = 0 },
		"empty":     func(d *EntityDump) { *d = EntityDump{Next: 1} },
	} {
		t.Run(name, func(t *testing.T) {
			d := src.Unsafe().DumpEntities()
			change(&d)
			w := NewWorld()
			old := w.NewEntity()
			w.Reset()
			before := w.Unsafe().DumpEntities()
			expectPanics(t, func() { w.Unsafe().LoadEntities(&d) })
			if !reflect.DeepEqual(before, w.Unsafe().DumpEntities()) {
				t.Fatal("destination mutated")
			}
			expectTrue(t, w.NewEntity() != old)
		})
	}
}

func FuzzEntityEncoding(f *testing.F) {
	f.Add([]byte("[4294967295,0]"))
	f.Add([]byte("[0,null]"))
	f.Add([]byte("12345678"))
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > 512 {
			return
		}
		var e Entity
		if e.UnmarshalJSON(data) == nil {
			var pair []*uint32
			if json.Unmarshal(data, &pair) != nil || len(pair) != 2 || pair[0] == nil || pair[1] == nil || e.ID() != *pair[0] || e.Gen() != *pair[1] {
				t.Fatal("invalid JSON accepted")
			}
		}
		var streamed Entity
		if json.Unmarshal(data, &streamed) == nil {
			var expected Entity
			if expected.UnmarshalJSON(data) != nil || streamed != expected {
				t.Fatal("streaming JSON differs")
			}
		}
		if err := e.UnmarshalBinary(data); (err == nil) != (len(data) == 8) {
			t.Fatal("invalid binary length")
		}
		binary, err := e.MarshalBinary()
		var round Entity
		if err != nil || round.UnmarshalBinary(binary) != nil || round != e {
			t.Fatal("binary round trip")
		}
		encoded, err := json.Marshal(e)
		if err != nil || json.Unmarshal(encoded, &round) != nil || round != e {
			t.Fatal("JSON round trip")
		}
	})
}

func FuzzLifecycle(f *testing.F) {
	f.Add([]byte{0, 1, 2, 0, 3, 0, 4, 1})
	f.Add([]byte{0, 0, 2, 2, 4, 1, 1, 3, 0})
	f.Fuzz(func(t *testing.T, ops []byte) {
		if len(ops) > 128 {
			return
		}
		w := NewWorld(4)
		live := []Entity{}
		history := map[Entity]bool{}
		for _, op := range ops {
			switch op % 5 {
			case 0, 1:
				e := w.NewEntity()
				if _, ok := history[e]; ok {
					t.Fatal("handle reused")
				}
				history[e] = true
				live = append(live, e)
			case 2:
				if len(live) > 0 {
					i := int(op/5) % len(live)
					w.RemoveEntity(live[i])
					history[live[i]] = false
					live = append(live[:i], live[i+1:]...)
				}
			case 3:
				w.Reset()
				for _, e := range live {
					history[e] = false
				}
				live = live[:0]
			case 4:
				d := w.Unsafe().DumpEntities()
				clone := NewWorld(4)
				clone.Unsafe().LoadEntities(&d)
				if !reflect.DeepEqual(d, clone.Unsafe().DumpEntities()) {
					t.Fatal("dump changed")
				}
				for range d.Available {
					e := clone.NewEntity()
					if _, ok := history[e]; ok {
						t.Fatal("invalid restored ID")
					}
				}
			}
			for e, alive := range history {
				if w.Alive(e) != alive {
					t.Fatal(e)
				}
			}
			if len(live) != w.storage.entityPool.Len(w.storage.entities) {
				t.Fatal("count")
			}
		}
	})
}

func TestRestoreRecyclingOrder(t *testing.T) {
	w := NewWorld()
	a, b, c := w.NewEntity(), w.NewEntity(), w.NewEntity()
	w.RemoveEntity(a)
	a = w.NewEntity()
	w.RemoveEntity(c)
	w.RemoveEntity(b)
	dump := w.Unsafe().DumpEntities()
	restored := NewWorld()
	restored.Unsafe().LoadEntities(&dump)
	expectTrue(t, restored.Alive(a))
	for range 3 {
		expectEqual(t, w.NewEntity(), restored.NewEntity())
	}
	restored.Reset()
	restored.Unsafe().LoadEntities(&dump)
	expectTrue(t, restored.Alive(a))
}

func FuzzEntityDump(f *testing.F) {
	f.Add([]byte{0, 0, 2, 3}, uint32(0), uint32(0))
	f.Add([]byte{0, 0, 2, 2}, uint32(3), uint32(2))
	f.Add([]byte{0, 0, 2, 3}, ^uint32(0), ^uint32(0))
	f.Fuzz(func(t *testing.T, raw []byte, next, available uint32) {
		if len(raw) > 64 {
			return
		}
		d := EntityDump{Next: next, Available: available}
		for i, v := range raw {
			e := Entity{entityID(v), uint32(i)}
			if i < reservedEntities {
				e = Entity{entityID(i), ^uint32(0)}
			} else if int(v) == i {
				d.Alive = append(d.Alive, uint32(i))
			}
			d.Entities = append(d.Entities, e)
		}
		w := NewWorld(4)
		before := w.Unsafe().DumpEntities()
		if rejectedDump(w, &d) {
			if !reflect.DeepEqual(before, w.Unsafe().DumpEntities()) {
				t.Fatal("partial load")
			}
			return
		}
		if len(raw) == 0 {
			return
		}
		got := w.Unsafe().DumpEntities()
		if !reflect.DeepEqual(got.Entities, d.Entities) || got.Available != available || got.Next != next || len(got.Alive) != len(d.Alive) {
			t.Fatal("incorrect restore")
		}
		seen := map[uint32]bool{}
		for range available {
			e := w.NewEntity()
			if e.ID() < reservedEntities || int(e.ID()) >= len(raw) || seen[e.ID()] || raw[e.ID()] == byte(e.ID()) {
				t.Fatal("invalid recycling")
			}
			seen[e.ID()] = true
		}
	})
}

func rejectedDump(w *World, d *EntityDump) (rejected bool) {
	defer func() {
		if err := recover(); err != nil {
			if _, ok := err.(string); !ok {
				panic(err)
			}
			rejected = true
		}
	}()
	w.Unsafe().LoadEntities(d)
	return false
}
