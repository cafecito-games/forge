package ecs

import "math"

type cacheID uint32

const maxCacheID = math.MaxUint32

// Cache entry for a filter.
type cacheEntry struct {
	filter    *filter      // The underlying filter.
	tables    tableIDs     // Tables matching the filter.
	relations []relationID // Entity relationships.
	index     int          // Position in the active list.
}

// cache provides filter caching to speed up queries.
//
// For registered filters, the relevant archetypes are tracked internally,
// so that there are no mask checks required during iteration.
// This is particularly helpful to avoid query iteration slowdown by a very high number of archetypes.
// If the number of archetypes exceeds approx. 50-100, uncached filters experience a slowdown.
// The relative slowdown increases with lower numbers of entities queried (noticeable below a few thousand entities).
// Cached filters avoid this slowdown.
//
// The overhead of tracking cached filters internally is very low,
// as updates are required only when new archetypes are created.
type cache struct {
	byID    []*cacheEntry    // Dense recycled IDs. Entries stay stable for open queries.
	filters []*cacheEntry    // Active entries for table updates.
	intPool intPool[cacheID] // Pool for filter IDs
}

// newCache creates a new [cache].
func newCache() cache {
	return cache{
		intPool: newIntPool[cacheID](128),
	}
}

// getEntry returns the cache entry for the given ID.
func (c *cache) getEntry(id cacheID) *cacheEntry {
	return c.byID[id]
}

// register a filter.
func (c *cache) register(storage *storage, filter *filter, relations []relationID) {
	if filter.cache != maxCacheID {
		panic("filter already registered")
	}
	id := c.intPool.Get()
	filter.cache = id
	index := len(c.filters)
	tables := newTableIDs(storage.getCacheTables(filter, relations)...)
	entry := &cacheEntry{
		index:     index,
		filter:    filter,
		relations: relations,
		tables:    tables,
	}
	c.filters = append(c.filters, entry)
	if int(id) == len(c.byID) {
		c.byID = append(c.byID, entry)
	} else {
		c.byID[id] = entry
	}
}

// unregister a filter.
func (c *cache) unregister(filter *filter) {
	id := filter.cache
	if uint(id) >= uint(len(c.byID)) || c.byID[id] == nil || c.byID[id].filter != filter {
		panic("no filter for id found to unregister")
	}
	idx := c.byID[id].index
	c.byID[id] = nil
	c.intPool.Recycle(id)

	filter.cache = maxCacheID

	last := len(c.filters) - 1
	if idx != last {
		c.filters[idx], c.filters[last] = c.filters[last], c.filters[idx]
		c.filters[idx].index = idx
	}
	c.filters[last] = nil
	c.filters = c.filters[:last]
}

// addTable adds a table.
//
// Iterates over all filters and adds the node to the resp. entry where the filter matches.
func (c *cache) addTable(storage *storage, table *table) {
	arch := &storage.archetypes[table.archetype]
	if !table.HasRelations() {
		for i := range c.filters {
			e := c.filters[i]
			if !e.filter.matches(&arch.mask) {
				continue
			}
			e.tables.Append(table.id)
		}
		return
	}

	for i := range c.filters {
		e := c.filters[i]
		if !e.filter.matches(&arch.mask) {
			continue
		}
		if !table.Matches(e.relations) {
			continue
		}
		e.tables.Append(table.id)
	}
}

// removeTable removes a table.
//
// Can only be used for tables that have a relation target.
// Tables without a relation are never removed.
func (c *cache) removeTable(table *table) {
	//if !table.HasRelations() {
	//	// unreachable
	//	return
	//}
	for i := range c.filters {
		e := c.filters[i]
		e.tables.Remove(table.id)
	}
}

// Reset the cache.
// Un-registers all filters.
func (c *cache) Reset() {
	if len(c.byID) == 0 {
		return
	}
	for i := range c.filters {
		f := c.filters[i]
		f.filter.cache = maxCacheID
	}
	clear(c.byID)
	c.byID = c.byID[:0]
	clear(c.filters)
	c.filters = c.filters[:0]
	c.intPool.Reset()
}
