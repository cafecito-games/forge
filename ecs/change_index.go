package ecs

import "math/bits"

// changeIndex dispatches events to just the logs for the affected types.
// The observer manager owns it only while at least one tracker is live.
type changeIndex struct {
	mask bitMask
	logs [][]*changeLog
}

// Keep the existing fast event gates, including when the last ordinary
// observer is removed or World.Reset clears the observer lists.
func (m *observerManager) syncTrackerEvents() {
	for _, evt := range [...]EventType{OnCreateEntity, OnRemoveEntity, OnAddComponents, OnRemoveComponents, OnSetComponents} {
		m.hasObservers[evt] = m.changes != nil || len(m.observers[evt]) != 0
	}
}

func (m *observerManager) addTracker(id ID, log *changeLog) {
	if m.changes == nil {
		m.changes = &changeIndex{}
		m.syncTrackerEvents()
	}
	idx := m.changes
	if n := int(id.id) + 1; n > len(idx.logs) {
		idx.logs = append(idx.logs, make([][]*changeLog, n-len(idx.logs))...)
	}
	idx.mask.Set(id.id)
	idx.logs[id.id] = append(idx.logs[id.id], log)
}

func (m *observerManager) removeTracker(id ID, log *changeLog) {
	idx := m.changes
	logs := idx.logs[id.id]
	for i, l := range logs {
		if l != log {
			continue
		}
		last := len(logs) - 1
		logs[i] = logs[last]
		logs[last] = nil
		idx.logs[id.id] = logs[:last]
		if last == 0 {
			idx.mask.Clear(id.id)
			if idx.mask.IsZero() {
				m.changes = nil
				m.syncTrackerEvents()
			}
		}
		return
	}
}

func (m *observerManager) resetTrackers(w *World) {
	if m.changes == nil {
		return
	}
	m.syncTrackerEvents()
	for _, logs := range m.changes.logs {
		for _, l := range logs {
			l.reset(w)
		}
	}
}

// Visit bits in included but not excluded. Batch operations match each
// component once for the entire row range.
func (idx *changeIndex) record(included, excluded *bitMask, e Entity, t *table, start, end int) {
	for i := range (len(idx.logs) + 63) / 64 {
		word := included.word(i) & idx.mask.word(i)
		if excluded != nil {
			word &^= excluded.word(i)
		}
		for ; word != 0; word &= word - 1 {
			id := i*64 + bits.TrailingZeros64(word)
			for _, log := range idx.logs[id] {
				if t == nil {
					log.record(e)
					continue
				}
				for row := start; row < end; row++ {
					log.record(t.GetEntity(uintptr(row)))
				}
			}
		}
	}
}
