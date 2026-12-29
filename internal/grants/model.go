// Package grants mirrors Source accounts and privileges into mysqld
// (implementation plan doc 11 §3, product doc 11 §4): it reads accounts,
// privileges, roles and default roles, applies VDB's copy rules (daemon
// privileges), writes the differences as SQL, applies them over the control
// channel, and polls. It starts from the authentication spike's code
// (experiments/2026-11-11-engine-shim/core/auth.go, grantpoll.go).
package grants

import (
	"strings"

	"github.com/virtual-db/vdb-mysql-daemon/privileges"
)

// Atom is one privilege on one object.
type Atom = privileges.Atom

// Principal names an account or role.
type Principal = privileges.Principal

// Copied lists the privileges that carry over.
var Copied = privileges.Copied

// Account is one account (or role) with its direct privileges.
type Account struct {
	Principal
	Method       string // the Source's plugin column
	RequireSSL   bool
	Locked       bool
	Role         bool // a role (locked, no login) granted to accounts
	Atoms        map[Atom]bool
	Revokes      []Atom // partial revokes (User_attributes Restrictions)
	Roles        []Principal
	DefaultRoles []Principal
}

// Key returns the account's identity.
func (a *Account) Key() Principal { return a.Principal }

func quoteName(s string) string {
	return "'" + strings.ReplaceAll(strings.ReplaceAll(s, `\`, `\\`), "'", "''") + "'"
}
