// Package grants — login.go: what follows a login the Source accepted, on the
// relay's still open connection (product doc 11 §2).
package grants

import (
	"context"
	"errors"
	"regexp"
	"time"

	"github.com/virtual-db/vdb-mysql-daemon/handshake"
	"github.com/virtual-db/vdb-mysql-daemon/login"
)

var requireRe = regexp.MustCompile(`\bREQUIRE (SSL|X509|ISSUER|SUBJECT|CIPHER)\b`)

// AfterLogin reads the authenticated account, refreshes privileges when the
// grant tables are not readable, and makes sure the mirrored account exists.
func (m *Manager) AfterLogin(conn *handshake.Conn, method string) (login.Account, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	rows, err := conn.Query("SELECT CURRENT_USER()")
	if err != nil || len(rows) == 0 {
		return login.Account{}, errors.New("VDB could not read the authenticated account from the Source")
	}
	account := rows[0][0]
	p := ParseAccount(account)
	res := login.Account{User: p.User, Host: p.Host, Name: p.String()}
	if cu, err := conn.Query("SHOW CREATE USER CURRENT_USER()"); err == nil && len(cu) > 0 {
		res.RequireSSL = requireRe.MatchString(cu[0][0])
	}
	if m.Fallback() {
		if g, err := conn.Query("SHOW GRANTS"); err == nil {
			var lines []string
			for _, r := range g {
				lines = append(lines, r[0])
			}
			if err := m.ApplyForLogin(ctx, account, lines); err != nil {
				log.Warn("privileges from SHOW GRANTS not applied", "err", err)
			}
		}
	}
	if _, err := m.EnsureAccount(ctx, account, method); err != nil {
		return login.Account{}, errors.New("VDB could not create the mirrored account: " + err.Error())
	}
	return res, nil
}
