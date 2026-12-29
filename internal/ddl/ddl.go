// Package ddl recognises a view, routine or trigger in a client's DDL, which
// mysqld runs itself and VDB records so a rebuild creates it again.
package ddl

import (
	"strings"

	"github.com/virtual-db/vdb-mysql-daemon/protocol"
	engine "github.com/virtual-db/vdb-mysql-engine"
	core "github.com/virtual-db/vdb-mysql-engine/host"
)

// Engine writes an object's details.
type Engine interface {
	DescribeObject(t engine.ObjectText) []byte
}

// objectKind classifies a captured statement by its leading words.
func objectKind(stmt string) (string, bool, bool) {
	f := strings.Fields(strings.ToUpper(stmt))
	drop := len(f) > 0 && f[0] == "DROP"
	for _, w := range f {
		switch w {
		case "VIEW":
			return engine.View, drop, true
		case "PROCEDURE":
			return engine.Procedure, drop, true
		case "FUNCTION":
			return engine.Function, drop, true
		case "TRIGGER":
			return engine.Trigger, drop, true
		}
	}
	return "", drop, false
}

// Record records a client's captured DDL when it creates or drops an object.
func Record(cat core.Catalog, eng Engine, m *protocol.DdlCaptured) error {
	kind, drop, ok := objectKind(m.Statement)
	if !ok {
		return nil
	}
	name := m.ObjectName
	db := m.Database
	if i := strings.LastIndexByte(name, '.'); i > 0 {
		db, name = strings.Trim(name[:i], "`"), name[i+1:]
	}
	name = strings.Trim(name, "`")
	return cat.RecordObject(core.Object{Kind: kind, Namespace: engine.Namespace(db), Name: name, Dropped: drop,
		Engine: eng.DescribeObject(engine.ObjectText{Statement: m.Statement, SQLMode: m.SqlMode, Definer: m.Definer})})
}
