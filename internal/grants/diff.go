// Package grants — diff.go: the differences (daemon privileges) as MySQL
// statements.
package grants

import (
	"sort"
	"strings"

	"github.com/virtual-db/vdb-mysql-daemon/privileges"
)

func qid(s string) string { return "`" + strings.ReplaceAll(s, "`", "``") + "`" }

func object(a Atom) string {
	switch {
	case a.Routine != "":
		return a.Routine + " " + qid(a.DB) + "." + qid(a.Table)
	case a.Table == "*":
		return qid(a.DB) + ".*"
	}
	return qid(a.DB) + "." + qid(a.Table)
}

// privStatements groups atoms by object into GRANT or REVOKE statements.
func privStatements(verb, prep string, acct Principal, atoms []Atom) []string {
	type objPrivs map[string][]string
	by := map[string]objPrivs{}
	for _, a := range atoms {
		o := object(a)
		if by[o] == nil {
			by[o] = objPrivs{}
		}
		by[o][a.Priv] = append(by[o][a.Priv], a.Col)
	}
	var objs []string
	for o := range by {
		objs = append(objs, o)
	}
	sort.Strings(objs)
	var out []string
	for _, o := range objs {
		var parts []string
		for p, cs := range by[o] {
			whole := false
			var named []string
			for _, c := range cs {
				if c == "" {
					whole = true
				} else {
					named = append(named, qid(c))
				}
			}
			if whole {
				parts = append(parts, p)
			}
			if len(named) > 0 {
				sort.Strings(named)
				parts = append(parts, p+" ("+strings.Join(named, ", ")+")")
			}
		}
		sort.Strings(parts)
		out = append(out, verb+" "+strings.Join(parts, ", ")+" ON "+o+" "+prep+" "+acct.String())
	}
	return out
}

func names(ps []Principal) string {
	sort.Slice(ps, func(i, j int) bool { return ps[i].String() < ps[j].String() })
	var s []string
	for _, p := range ps {
		s = append(s, p.String())
	}
	return strings.Join(s, ", ")
}

func shared(in map[Principal]*Account) map[Principal]*privileges.Account {
	out := map[Principal]*privileges.Account{}
	for k, a := range in {
		out[k] = &privileges.Account{Principal: a.Principal, Method: a.Method, RequireSSL: a.RequireSSL, Locked: a.Locked, Role: a.Role,
			Atoms: a.Atoms, Roles: a.Roles, DefaultRoles: a.DefaultRoles}
	}
	return out
}

var options = privileges.Options{
	SameMethod: func(have, want *privileges.Account) bool {
		plugin := PluginFor(want.Method)
		return PluginFor(have.Method) == plugin || have.Method == plugin
	},
	Keep: func(p Principal) bool { return Internal(p) || p.User == "" },
}

// Diff returns the statements, in order, that turn have into want.
func Diff(want, have map[Principal]*Account) []string {
	var out []string
	for _, c := range privileges.Diff(shared(want), shared(have), options) {
		name := c.Account.String()
		switch c.Kind {
		case privileges.CreateAccount:
			s := "CREATE USER " + name + " IDENTIFIED WITH " + PluginFor(c.Want.Method)
			if c.Want.RequireSSL {
				s += " REQUIRE SSL"
			}
			if c.Want.Locked {
				s += " ACCOUNT LOCK"
			}
			out = append(out, s)
		case privileges.SetMethod:
			out = append(out, "ALTER USER "+name+" IDENTIFIED WITH "+PluginFor(c.Want.Method))
		case privileges.SetRequireSSL:
			req := "NONE"
			if c.Want.RequireSSL {
				req = "SSL"
			}
			out = append(out, "ALTER USER "+name+" REQUIRE "+req)
		case privileges.SetLocked:
			l := "UNLOCK"
			if c.Want.Locked {
				l = "LOCK"
			}
			out = append(out, "ALTER USER "+name+" ACCOUNT "+l)
		case privileges.Revoke:
			out = append(out, privStatements("REVOKE", "FROM", c.Account, c.Atoms)...)
		case privileges.Grant:
			out = append(out, privStatements("GRANT", "TO", c.Account, c.Atoms)...)
		case privileges.RevokeRoles:
			out = append(out, "REVOKE "+names(c.Roles)+" FROM "+name)
		case privileges.GrantRoles:
			out = append(out, "GRANT "+names(c.Roles)+" TO "+name)
		case privileges.SetDefaultRoles:
			if len(c.Roles) == 0 {
				out = append(out, "SET DEFAULT ROLE NONE TO "+name)
			} else {
				out = append(out, "SET DEFAULT ROLE "+names(c.Roles)+" TO "+name)
			}
		case privileges.DropAccount:
			out = append(out, "DROP USER "+name)
		}
	}
	return out
}
