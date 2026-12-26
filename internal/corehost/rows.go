package corehost

import (
	core "github.com/virtual-db/vdb-core"
	"github.com/virtual-db/vdb-mysql-engine/host"
)

// Stops the build if the two Value types ever differ.
var _ = host.Value(core.Value{})

// Rows are copied, one allocation per batch (LQ-5). The bytes of the columns
// are not copied, so both sides read the same ones.

func rowIn(r core.Row) host.Row {
	if r == nil {
		return nil
	}
	out := make(host.Row, len(r))
	for i, v := range r {
		out[i] = host.Value(v)
	}
	return out
}

func rowOut(r host.Row) core.Row {
	if r == nil {
		return nil
	}
	out := make(core.Row, len(r))
	for i, v := range r {
		out[i] = core.Value(v)
	}
	return out
}

func rowsIn(rows []core.Row) []host.Row {
	if rows == nil {
		return nil
	}
	n := 0
	for _, r := range rows {
		n += len(r)
	}
	all := make([]host.Value, n)
	out := make([]host.Row, len(rows))
	at := 0
	for i, r := range rows {
		if r == nil {
			continue
		}
		row := all[at : at+len(r) : at+len(r)]
		for j, v := range r {
			row[j] = host.Value(v)
		}
		out[i] = row
		at += len(r)
	}
	return out
}

func rowsOut(rows []host.Row) []core.Row {
	if rows == nil {
		return nil
	}
	n := 0
	for _, r := range rows {
		n += len(r)
	}
	all := make([]core.Value, n)
	out := make([]core.Row, len(rows))
	at := 0
	for i, r := range rows {
		if r == nil {
			continue
		}
		row := all[at : at+len(r) : at+len(r)]
		for j, v := range r {
			row[j] = core.Value(v)
		}
		out[i] = row
		at += len(r)
	}
	return out
}

func keysOut(k []host.Key) []core.Key { return each(k, keyOut) }
func keysIn(k []core.Key) []host.Key  { return each(k, keyIn) }
func batchIn(b core.Batch) host.Batch {
	return host.Batch{Rows: rowsIn(b.Rows), Refs: each(b.Refs, refIn), KeyIdx: b.KeyIdx}
}
func batchOut(b host.Batch) core.Batch {
	return core.Batch{Rows: rowsOut(b.Rows), Refs: each(b.Refs, refOut), KeyIdx: b.KeyIdx}
}
func sourceRowsOut(r host.SourceRows) core.SourceRows {
	return core.SourceRows{Rows: rowsOut(r.Rows), Keys: each(r.Keys, skOut), Images: imgsOut(r.Images), KeyIdx: r.KeyIdx}
}
