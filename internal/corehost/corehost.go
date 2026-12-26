// Package corehost joins vdb-core to the engine. The product is the only module
// that imports both, so this is the only place where their types meet. It holds
// no decisions.
package corehost

import (
	core "github.com/virtual-db/vdb-core"
	"github.com/virtual-db/vdb-mysql-engine/host"
)

// API wraps vdb-core for the engine.
func API(a core.DriverAPI) host.DriverAPI { return api{a, &cache{}} }

// ── Errors ──

func errIn(err error) error {
	if e, ok := err.(*core.Error); ok {
		return errPtrIn(e)
	}
	return err
}

func errPtrIn(e *core.Error) *host.Error {
	if e == nil {
		return nil
	}
	return &host.Error{Code: host.ErrorCode(e.Code), Table: host.TableID(e.Table), Index: host.IndexID(e.Index), Holder: e.Holder, Msg: e.Msg}
}

func errOut(err error) error {
	if e, ok := err.(*host.Error); ok {
		return &core.Error{Code: core.ErrorCode(e.Code), Table: core.TableID(e.Table), Index: core.IndexID(e.Index), Holder: e.Holder, Msg: e.Msg}
	}
	return err
}

// ── Lists ──

func each[A, B any](in []A, f func(A) B) []B {
	if in == nil {
		return nil
	}
	out := make([]B, len(in))
	for i, v := range in {
		out[i] = f(v)
	}
	return out
}

func imgOut(k host.KeyImage) core.KeyImage      { return core.KeyImage(k) }
func imgIn(k core.KeyImage) host.KeyImage       { return host.KeyImage(k) }
func imgsOut(k []host.KeyImage) []core.KeyImage { return each(k, imgOut) }
func imgsIn(k []core.KeyImage) []host.KeyImage  { return each(k, imgIn) }
func keyOut(k host.Key) core.Key                { return core.Key{Image: core.KeyImage(k.Image), Raw: k.Raw} }
func keyIn(k core.Key) host.Key                 { return host.Key{Image: host.KeyImage(k.Image), Raw: k.Raw} }
func skIn(k core.SourceKey) host.SourceKey      { return host.SourceKey(k) }
func skOut(k host.SourceKey) core.SourceKey     { return core.SourceKey(k) }

func refOut(r host.RowRef) core.RowRef {
	return core.RowRef{Origin: core.Origin(r.Origin), PK: keyOut(r.PK), SourceKey: core.SourceKey(r.SourceKey), Whole: rowOut(r.Whole)}
}
func refIn(r core.RowRef) host.RowRef {
	return host.RowRef{Origin: host.Origin(r.Origin), PK: keyIn(r.PK), SourceKey: host.SourceKey(r.SourceKey), Whole: rowIn(r.Whole)}
}

func rangeOut(r host.KeyRange) core.KeyRange {
	return core.KeyRange{Images: imageRangeOut(r.Images), RawLow: r.RawLow, RawHigh: r.RawHigh, LowParts: r.LowParts, HighParts: r.HighParts,
		RawLowIncl: r.RawLowIncl, RawHighIncl: r.RawHighIncl}
}
func imageRangeOut(r host.ImageRange) core.ImageRange {
	return core.ImageRange{Low: core.KeyImage(r.Low), High: core.KeyImage(r.High), LowIncl: r.LowIncl, HighIncl: r.HighIncl}
}
func rangeIn(r core.KeyRange) host.KeyRange {
	return host.KeyRange{Images: host.ImageRange{Low: host.KeyImage(r.Images.Low), High: host.KeyImage(r.Images.High), LowIncl: r.Images.LowIncl, HighIncl: r.Images.HighIncl},
		RawLow: r.RawLow, RawHigh: r.RawHigh, LowParts: r.LowParts, HighParts: r.HighParts, RawLowIncl: r.RawLowIncl, RawHighIncl: r.RawHighIncl}
}

func locksOut(l *host.ReadLocks) *core.ReadLocks {
	if l == nil {
		return nil
	}
	out := &core.ReadLocks{}
	if l.Row != nil {
		out.Row = func(t core.TableID, key core.KeyImage) error {
			return errOut(l.Row(host.TableID(t), host.KeyImage(key)))
		}
	}
	if l.Missing != nil {
		out.Missing = func(t core.TableID, idx core.IndexID, img core.KeyImage) error {
			return errOut(l.Missing(host.TableID(t), host.IndexID(idx), host.KeyImage(img)))
		}
	}
	if l.Probe != nil {
		out.Probe = func(t core.TableID, row core.Row, cols core.ColumnSet) error {
			return errOut(l.Probe(host.TableID(t), rowIn(row), host.ColumnSet(cols)))
		}
	}
	return out
}

func infoOut(i host.SessionInfo) core.SessionInfo { return core.SessionInfo(i) }
func infoIn(i core.SessionInfo) host.SessionInfo  { return host.SessionInfo(i) }

// ── vdb-core, as the engine sees it ──

type api struct {
	a     core.DriverAPI
	cache *cache
}

func (x api) OpenSession(i host.SessionInfo) (host.Session, error) {
	s, err := x.a.OpenSession(infoOut(i))
	if err != nil {
		return nil, errIn(err)
	}
	return session{s, x.cache}, nil
}
func (x api) Kill(id uint64)                      { x.a.Kill(id) }
func (x api) Catalog() host.Catalog               { return catalog{x.a.Catalog(), x.cache} }
func (x api) OnTransactionEnd(fn func(tx uint64)) { x.a.OnTransactionEnd(fn) }
func (x api) Reserve(n int, kind string) error    { return errIn(x.a.Reserve(n, kind)) }
func (x api) ConnectionOpened(id uint64, account, addr string) error {
	return errIn(x.a.ConnectionOpened(id, account, addr))
}
func (x api) ConnectionClosed(id uint64, account, addr string) {
	x.a.ConnectionClosed(id, account, addr)
}
func (x api) QueryReceived(id uint64, query, db string) (string, error) {
	q, err := x.a.QueryReceived(id, query, db)
	return q, errIn(err)
}
func (x api) QueryCompleted(id uint64, q host.QueryInfo) { x.a.QueryCompleted(id, core.QueryInfo(q)) }
func (x api) DeltaStats() host.DeltaStats {
	d := x.a.DeltaStats()
	return host.DeltaStats{Bytes: d.Bytes, Seq: d.Seq, Tables: each(d.Tables, func(t core.TableStats) host.TableStats {
		return host.TableStats{Table: host.TableID(t.Table), DeltaRows: t.DeltaRows, TouchedKeys: t.TouchedKeys, Bytes: t.Bytes}
	})}
}
func (x api) MemoryStats() host.MemoryStats  { return host.MemoryStats(x.a.MemoryStats()) }
func (x api) Delta() host.DeltaReader        { return delta{x.a.Delta()} }
func (x api) Transforms() []string           { return x.a.Transforms() }
func (x api) Emit(event string, payload any) { x.a.Emit(event, payload) }
func (x api) HasHandlers(point string) bool  { return x.a.HasHandlers(point) }

type delta struct{ d core.DeltaReader }

func (x delta) Tables() []host.TableID {
	return each(x.d.Tables(), func(t core.TableID) host.TableID { return host.TableID(t) })
}
func (x delta) Rows(t host.TableID, fn func(host.DeltaRowInfo) bool) {
	x.d.Rows(core.TableID(t), func(r core.DeltaRowInfo) bool {
		return fn(host.DeltaRowInfo{Table: host.TableID(r.Table), Image: host.KeyImage(r.Image), Row: rowIn(r.Row), Origin: host.Origin(r.Origin), SourceKey: host.SourceKey(r.SourceKey)})
	})
}
func (x delta) Touched(t host.TableID, fn func(host.TouchedInfo) bool) {
	x.d.Touched(core.TableID(t), func(r core.TouchedInfo) bool {
		return fn(host.TouchedInfo{Table: host.TableID(r.Table), Key: host.SourceKey(r.Key), Count: r.Count})
	})
}

type session struct {
	s     core.Session
	cache *cache
}

func (x session) StmtBegin(c host.StmtContext) error {
	return errIn(x.s.StmtBegin(stmtOut(c)))
}
func stmtOut(c host.StmtContext) core.StmtContext {
	return core.StmtContext{Database: c.Database, Snapshot: core.SnapshotScope(c.Snapshot), View: core.ReadView(c.View), Eval: core.EvalContext(c.Eval), ReadOnly: c.ReadOnly, Digest: c.Digest}
}
func (x session) StmtEnd() error {
	err := x.s.StmtEnd()
	x.cache.ended()
	return errIn(err)
}
func (x session) StmtRollback() error {
	err := x.s.StmtRollback()
	x.cache.undone()
	return errIn(err)
}
func (x session) Snapshot() error { return errIn(x.s.Snapshot()) }
func (x session) Commit() error {
	err := x.s.Commit()
	x.cache.ended()
	return errIn(err)
}
func (x session) Rollback() error {
	err := x.s.Rollback()
	x.cache.ended()
	return errIn(err)
}
func (x session) Savepoint(name string) error { return errIn(x.s.Savepoint(name)) }
func (x session) RollbackTo(name string) error {
	err := x.s.RollbackTo(name)
	x.cache.undone()
	return errIn(err)
}
func (x session) Release(name string) error { return errIn(x.s.Release(name)) }
func (x session) Transaction() (uint64, <-chan struct{}, error) {
	id, killed, err := x.s.Transaction()
	return id, killed, errIn(err)
}
func (x session) TxID() uint64 { return x.s.TxID() }
func (x session) Scan(r host.ScanRequest) (host.ScanHandle, error) {
	h, err := x.s.Scan(core.ScanRequest{Table: core.TableID(r.Table), Index: core.IndexID(r.Index), Ranges: each(r.Ranges, rangeOut), Ordered: r.Ordered,
		Dir: core.Direction(r.Dir), Columns: core.ColumnSet(r.Columns), Pushed: r.Pushed, Locks: locksOut(r.Locks)})
	if err != nil {
		return nil, errIn(err)
	}
	return scan{h}, nil
}
func (x session) Lookup(t host.TableID, idx host.IndexID, keys []host.Key, cols host.ColumnSet, l *host.ReadLocks) (host.LookupCursor, error) {
	c, err := x.s.Lookup(core.TableID(t), core.IndexID(idx), keysOut(keys), core.ColumnSet(cols), locksOut(l))
	if err != nil {
		return nil, errIn(err)
	}
	return lookup{cursor{c}, c}, nil
}
func (x session) ByColumns(t host.TableID, idx host.IndexID, img host.KeyImage, cols host.ColumnSet, values host.Row, want host.ColumnSet, l *host.ReadLocks) (host.Cursor, error) {
	return cursorIn(x.s.ByColumns(core.TableID(t), core.IndexID(idx), core.KeyImage(img), core.ColumnSet(cols), rowOut(values), core.ColumnSet(want), locksOut(l)))
}
func (x session) Count(t host.TableID) (uint64, bool, error) {
	n, declined, err := x.s.Count(core.TableID(t))
	return n, declined, errIn(err)
}
func (x session) Insert(t host.TableID, rows []host.Row, images [][]host.KeyImage) ([]host.WriteResult, error) {
	res, err := x.s.Insert(core.TableID(t), rowsOut(rows), each(images, imgsOut))
	return each(res, func(r core.WriteResult) host.WriteResult {
		return host.WriteResult{Err: errPtrIn(r.Err), Index: host.IndexID(r.Index)}
	}), errIn(err)
}
func (x session) Update(t host.TableID, old host.RowRef, row host.Row, images []host.KeyImage) error {
	return errIn(x.s.Update(core.TableID(t), refOut(old), rowOut(row), imgsOut(images)))
}
func (x session) Delete(t host.TableID, old host.RowRef) error {
	return errIn(x.s.Delete(core.TableID(t), refOut(old)))
}
func (x session) Truncate(t host.TableID) error { return errIn(x.s.Truncate(core.TableID(t))) }
func (x session) DeleteAll(t host.TableID) (uint64, bool, error) {
	n, declined, err := x.s.DeleteAll(core.TableID(t))
	return n, declined, errIn(err)
}
func (x session) ApplyDDL(c host.CatalogChange) (host.TableID, error) {
	defer x.cache.clear()
	id, err := x.s.ApplyDDL(changeOut(c))
	return host.TableID(id), errIn(err)
}
func (x session) ApplySourceDDL(c host.CatalogChange) (host.TableID, error) {
	defer x.cache.clear()
	id, err := x.s.ApplySourceDDL(changeOut(c))
	return host.TableID(id), errIn(err)
}
func (x session) AlterRows(t host.TableID) host.Cursor { return cursor{x.s.AlterRows(core.TableID(t))} }
func (x session) AlterPut(t host.TableID, rows []host.Row, images [][]host.KeyImage) error {
	return errIn(x.s.AlterPut(core.TableID(t), rowsOut(rows), each(images, imgsOut)))
}
func (x session) Info() host.SessionInfo { return infoIn(x.s.Info()) }
func (x session) InTransaction() bool    { return x.s.InTransaction() }
func (x session) End() error             { return errIn(x.s.End()) }

type scan struct{ h core.ScanHandle }

func wrap(c core.Cursor) host.Cursor {
	if c == nil {
		return nil
	}
	return cursor{c}
}
func (x scan) Source() host.Cursor           { return wrap(x.h.Source()) }
func (x scan) Delta() host.Cursor            { return wrap(x.h.Delta()) }
func (x scan) Merged() host.Cursor           { return wrap(x.h.Merged()) }
func (x scan) ShadowImages() []host.KeyImage { return imgsIn(x.h.ShadowImages()) }
func (x scan) Close() error                  { return errIn(x.h.Close()) }

type cursor struct{ c core.Cursor }

func cursorIn(c core.Cursor, err error) (host.Cursor, error) {
	if err != nil {
		return nil, errIn(err)
	}
	return cursor{c}, nil
}
func (x cursor) Next(maxRows, maxBytes int) (host.Batch, error) {
	b, err := x.c.Next(maxRows, maxBytes)
	return batchIn(b), errIn(err)
}
func (x cursor) Close() error { return errIn(x.c.Close()) }

type lookup struct {
	cursor
	l core.LookupCursor
}

func (x lookup) Shadows() []host.KeyImage { return imgsIn(x.l.Shadows()) }

// ── The catalog ──

type catalog struct {
	c     core.Catalog
	cache *cache
}

func (x catalog) Tables() []host.TableDef { return each(x.c.Tables(), tableIn) }

// Table is cached by table and version: converting a definition takes about
// 0.5 µs and a write asks for it several times per row.
func (x catalog) Table(id host.TableID) (host.TableDef, bool) {
	d, ok := x.c.Table(core.TableID(id))
	if !ok {
		return host.TableDef{}, false
	}
	return x.cache.table(d), true
}
func (x catalog) TableByName(ns []string, name string) (host.TableDef, bool) {
	d, ok := x.c.TableByName(ns, name)
	return tableIn(d), ok
}
func (x catalog) Objects() []host.Object {
	return each(x.c.Objects(), func(o core.Object) host.Object {
		return host.Object{Kind: o.Kind, Namespace: o.Namespace, Name: o.Name, Origin: host.ObjectOrigin(o.Origin), Seq: o.Seq, Dropped: o.Dropped, Engine: o.Engine}
	})
}
func (x catalog) Load(defs []host.TableDef, objs []host.Object) error {
	defer x.cache.clear()
	return errIn(x.c.Load(each(defs, tableOut), each(objs, objectOut)))
}
func (x catalog) ApplySource(c host.SourceChange) (host.TableID, error) {
	defer x.cache.clear()
	id, err := x.c.ApplySource(core.SourceChange{Kind: core.SourceChangeKind(c.Kind), Table: tableOut(c.Table), ID: core.TableID(c.ID), Object: objectOut(c.Object)})
	return host.TableID(id), errIn(err)
}
func (x catalog) Provide(id host.TableID, p host.RowProvider) {
	defer x.cache.clear()
	x.c.Provide(core.TableID(id), provider{p})
}
func (x catalog) RecordObject(o host.Object) error { return errIn(x.c.RecordObject(objectOut(o))) }

func objectOut(o host.Object) core.Object {
	return core.Object{Kind: o.Kind, Namespace: o.Namespace, Name: o.Name, Origin: core.ObjectOrigin(o.Origin), Seq: o.Seq, Dropped: o.Dropped, Engine: o.Engine}
}

func tableIn(d core.TableDef) host.TableDef {
	out := host.TableDef{ID: host.TableID(d.ID), Namespace: d.Namespace, Name: d.Name, Kind: host.TableKind(d.Kind), Version: d.Version, Identity: host.IndexID(d.Identity),
		KeyNeedsShadows: d.KeyNeedsShadows, Engine: d.Engine}
	out.Columns = each(d.Columns, func(c core.ColumnDef) host.ColumnDef {
		return host.ColumnDef{Name: c.Name, Pos: c.Pos, Nullable: c.Nullable, Fetch: host.FetchMode(c.Fetch), Default: host.Value(c.Default), Engine: c.Engine}
	})
	out.Indexes = each(d.Indexes, func(i core.IndexDef) host.IndexDef {
		return host.IndexDef{ID: host.IndexID(i.ID), Name: i.Name, Primary: i.Primary, Unique: i.Unique, Columns: i.Columns, OrderProven: i.OrderProven,
			EqualityProven: i.EqualityProven, AddedLocally: i.AddedLocally, Engine: i.Engine}
	})
	if d.Source != nil {
		s := host.SourceMapping(*d.Source)
		out.Source = &s
	}
	out.LocalChanges = each(d.LocalChanges, func(c core.LocalChange) host.LocalChange {
		return host.LocalChange{Kind: host.LocalChangeKind(c.Kind), Object: c.Object, Engine: c.Engine}
	})
	return out
}

func localOut(c host.LocalChange) core.LocalChange {
	return core.LocalChange{Kind: core.LocalChangeKind(c.Kind), Object: c.Object, Engine: c.Engine}
}

func tableOut(d host.TableDef) core.TableDef {
	out := core.TableDef{ID: core.TableID(d.ID), Namespace: d.Namespace, Name: d.Name, Kind: core.TableKind(d.Kind), Version: d.Version, Identity: core.IndexID(d.Identity),
		KeyNeedsShadows: d.KeyNeedsShadows, Engine: d.Engine}
	out.Columns = each(d.Columns, func(c host.ColumnDef) core.ColumnDef {
		return core.ColumnDef{Name: c.Name, Pos: c.Pos, Nullable: c.Nullable, Fetch: core.FetchMode(c.Fetch), Default: core.Value(c.Default), Engine: c.Engine}
	})
	out.Indexes = each(d.Indexes, func(i host.IndexDef) core.IndexDef {
		return core.IndexDef{ID: core.IndexID(i.ID), Name: i.Name, Primary: i.Primary, Unique: i.Unique, Columns: i.Columns, OrderProven: i.OrderProven,
			EqualityProven: i.EqualityProven, AddedLocally: i.AddedLocally, Engine: i.Engine}
	})
	if d.Source != nil {
		s := core.SourceMapping(*d.Source)
		out.Source = &s
	}
	out.LocalChanges = each(d.LocalChanges, localOut)
	return out
}

func changeOut(c host.CatalogChange) core.CatalogChange {
	out := core.CatalogChange{Kind: core.CatalogChangeKind(c.Kind), Table: tableOut(c.Table), ID: core.TableID(c.ID), NewNamespace: c.NewNamespace, NewName: c.NewName, Source: c.Source}
	if c.Local != nil {
		l := localOut(*c.Local)
		out.Local = &l
	}
	return out
}

// ── The engine's Source, as vdb-core sees it ──

// Source wraps the engine's reader for vdb-core.
func Source(s host.Source) core.Source { return source{s} }

type source struct{ s host.Source }

func (x source) Reserve(i core.SessionInfo, c core.StmtContext) (core.SourceSnapshot, error) {
	s, err := x.s.Reserve(infoIn(i), host.StmtContext{Database: c.Database, Snapshot: host.SnapshotScope(c.Snapshot), View: host.ReadView(c.View), Eval: host.EvalContext(c.Eval), ReadOnly: c.ReadOnly, Digest: c.Digest})
	if err != nil {
		return nil, errOut(err)
	}
	return snapshot{s}, nil
}

type snapshot struct{ s host.SourceSnapshot }

func (x snapshot) Start() error { return errOut(x.s.Start()) }
func (x snapshot) Scan(r core.SourceScan) (core.SourceCursor, error) {
	return sourceCursorOut(x.s.Scan(host.SourceScan{Table: host.TableID(r.Table), Index: host.IndexID(r.Index), Ranges: each(r.Ranges, rangeIn), Ordered: r.Ordered,
		Dir: host.Direction(r.Dir), Columns: host.ColumnSet(r.Columns), Pushed: r.Pushed}))
}
func (x snapshot) Lookup(t core.TableID, idx core.IndexID, keys []core.Key, cols core.ColumnSet) (core.SourceCursor, error) {
	return sourceCursorOut(x.s.Lookup(host.TableID(t), host.IndexID(idx), keysIn(keys), host.ColumnSet(cols)))
}
func (x snapshot) Exists(t core.TableID, keys []core.SourceKey) ([]bool, error) {
	ok, err := x.s.Exists(host.TableID(t), each(keys, skIn))
	return ok, errOut(err)
}
func (x snapshot) Count(t core.TableID) (uint64, error) {
	n, err := x.s.Count(host.TableID(t))
	return n, errOut(err)
}
func (x snapshot) ByColumns(t core.TableID, cols core.ColumnSet, values []core.Row, want core.ColumnSet) (core.SourceCursor, error) {
	return sourceCursorOut(x.s.ByColumns(host.TableID(t), host.ColumnSet(cols), rowsIn(values), host.ColumnSet(want)))
}
func (x snapshot) Close() error { return errOut(x.s.Close()) }

type sourceCursor struct{ c host.SourceCursor }

func sourceCursorOut(c host.SourceCursor, err error) (core.SourceCursor, error) {
	if err != nil {
		return nil, errOut(err)
	}
	return sourceCursor{c}, nil
}
func (x sourceCursor) Next(maxRows int) (core.SourceRows, error) {
	r, err := x.c.Next(maxRows)
	return sourceRowsOut(r), errOut(err)
}
func (x sourceCursor) Close() error { return errOut(x.c.Close()) }

type provider struct{ p host.RowProvider }

func (x provider) Rows(i core.SessionInfo, cols core.ColumnSet) (core.Cursor, error) {
	c, err := x.p.Rows(infoIn(i), host.ColumnSet(cols))
	if err != nil {
		return nil, errOut(err)
	}
	return provided{c}, nil
}

type provided struct{ c host.Cursor }

func (x provided) Next(maxRows, maxBytes int) (core.Batch, error) {
	b, err := x.c.Next(maxRows, maxBytes)
	return batchOut(b), errOut(err)
}
func (x provided) Close() error { return errOut(x.c.Close()) }
