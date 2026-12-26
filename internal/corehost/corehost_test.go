package corehost

import (
	"io"
	"testing"

	core "github.com/virtual-db/vdb-core"
	"github.com/virtual-db/vdb-mysql-engine/host"
)

// A table written and read back through vdb-core and the adapter.
func TestRoundTrip(t *testing.T) {
	app := core.New(core.Config{})
	a := API(app.DriverAPI())
	ended := 0
	a.OnTransactionEnd(func(uint64) { ended++ })
	s, err := a.OpenSession(host.SessionInfo{ConnID: 1})
	if err != nil {
		t.Fatal(err)
	}
	id, err := s.ApplyDDL(host.CatalogChange{Kind: host.CreateTable, Table: host.TableDef{Namespace: []string{"d"}, Name: "t", Kind: host.Local,
		Columns: []host.ColumnDef{{Name: "a"}}, Indexes: []host.IndexDef{{Primary: true, Unique: true, Columns: []uint16{0}, OrderProven: true, EqualityProven: true}}}})
	if err != nil {
		t.Fatal(err)
	}
	put := func(v string) []host.WriteResult {
		r, err := s.Insert(id, []host.Row{{{B: []byte(v)}}}, [][]host.KeyImage{{host.KeyImage(v)}})
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	put("x")
	if r := put("x"); r[0].Err == nil || r[0].Err.Code != host.ErrDuplicateKey {
		t.Fatalf("duplicate key not reported: %+v", r)
	}
	if err := s.Commit(); err != nil {
		t.Fatal(err)
	}
	h, err := s.Scan(host.ScanRequest{Table: id, Ranges: []host.KeyRange{{}}, Ordered: true})
	if err != nil {
		t.Fatal(err)
	}
	b, err := h.Delta().Next(10, 1<<20)
	if err != nil && err != io.EOF {
		t.Fatal(err)
	}
	if len(b.Rows) != 1 || string(b.Rows[0][0].B) != "x" {
		t.Fatalf("rows %+v", b.Rows)
	}
	if ended == 0 {
		t.Fatal("transaction end not reported")
	}
}
