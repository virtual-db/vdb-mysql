// Package grants — rules.go: MySQL's part of the copy rules (product doc 11
// §4.4): its system schemas, partial revokes and login plug-ins. What carries
// over is the daemon library's.
package grants

import (
	"strings"

	"github.com/virtual-db/vdb-mysql-daemon/privileges"
)

// Excluded are mysqld's own schemas: never granted on.
var Excluded = map[string]bool{"mysql": true, "sys": true, "performance_schema": true, "information_schema": true}

// Mirror maps a Source account to the account mysqld must hold.
func Mirror(src *Account, exposed []string) *Account {
	var dbs []string
	for _, d := range exposed {
		if !Excluded[strings.ToLower(d)] {
			dbs = append(dbs, d)
		}
	}
	out := &Account{Principal: src.Principal, Method: src.Method, RequireSSL: src.RequireSSL, Locked: src.Locked, Role: src.Role,
		Atoms: privileges.Mirror(src.Atoms, dbs), Roles: src.Roles, DefaultRoles: src.DefaultRoles}
	for _, r := range src.Revokes {
		for a := range out.Atoms {
			if strings.EqualFold(a.Priv, r.Priv) && a.DB == r.DB {
				delete(out.Atoms, a)
			}
		}
	}
	return out
}

// PluginFor returns the VDB login plug-in for a Source account's method.
func PluginFor(method string) string {
	if method == "mysql_native_password" {
		return "vdb_mysql_auth_native"
	}
	return "vdb_mysql_auth"
}
