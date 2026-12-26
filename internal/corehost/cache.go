package corehost

import (
	"sync"

	core "github.com/virtual-db/vdb-core"
	"github.com/virtual-db/vdb-mysql-engine/host"
)

// cache holds converted table definitions by table and version. A statistics
// refresh or a transaction's own DDL can change a definition without raising
// its version, so every catalog change through the adapter clears it, and so
// does the end of a statement or transaction that staged one.
type cache struct {
	mu    sync.RWMutex
	defs  map[core.TableID]host.TableDef
	dirty bool // a DDL is staged and may be undone
}

func (c *cache) table(d core.TableDef) host.TableDef {
	c.mu.RLock()
	got, ok := c.defs[d.ID]
	c.mu.RUnlock()
	if ok && got.Version == d.Version {
		return got
	}
	got = tableIn(d)
	c.mu.Lock()
	if c.defs == nil {
		c.defs = map[core.TableID]host.TableDef{}
	}
	c.defs[d.ID] = got
	c.mu.Unlock()
	return got
}

func (c *cache) clear() {
	c.mu.Lock()
	c.defs, c.dirty = nil, true
	c.mu.Unlock()
}

// undone drops the cache after a statement or savepoint rollback while a DDL
// is staged.
func (c *cache) undone() {
	c.mu.Lock()
	if c.dirty {
		c.defs = nil
	}
	c.mu.Unlock()
}

// ended drops the cache at the end of a transaction after a DDL.
func (c *cache) ended() {
	c.mu.Lock()
	if c.dirty {
		c.defs, c.dirty = nil, false
	}
	c.mu.Unlock()
}
