// status.go: the product's rows of the vdb schema (doc 13 §1) and its metrics
// (doc 13 §4). Storage serves the tables and supplies its own rows.
package main

import (
	"strconv"
	"time"

	"github.com/virtual-db/vdb-mysql-daemon/protocol"
	engine "github.com/virtual-db/vdb-mysql-engine"
	"github.com/virtual-db/vdb-mysql-engine/host"

	"github.com/virtual-db/vdb-mysql/internal/schemapoll"
)

func u(n uint64) string { return strconv.FormatUint(n, 10) }

func (s *environment) statusRows(host.SessionInfo) [][]string {
	s.mu.Lock()
	state, mysqldV := s.state, s.mysqldV
	s.mu.Unlock()
	ds := s.api.DeltaStats()
	ms := s.api.MemoryStats()
	f := s.eng.Figures()
	grantMode := "grant tables"
	if s.grants != nil && s.grants.Fallback() {
		grantMode = "SHOW GRANTS at login"
	}
	push := "on"
	if !f.Pushdown {
		push = "off"
	}
	return [][]string{
		{"state", state},
		{"source_host", s.eng.Source().Addr()},
		{"source_version", f.SourceVersion},
		{"mysqld_release", mysqldV},
		{"vdb_mysql_version", s.version},
		{"protocol_version", strconv.Itoa(protocol.Version)},
		{"delta_bytes", u(ds.Bytes)},
		{"commit_seq", u(ds.Seq)},
		{"memory_available", u(ms.Available)},
		{"memory_ceiling", u(ms.Ceiling)},
		{"memory_reserve", strconv.FormatFloat(ms.Reserve, 'f', 2, 64)},
		{"resident_memory", u(ms.Resident)},
		{"memory_refusals", u(ms.Refusals)},
		{"tmpdir_bytes", u(s.sup.TmpdirUse())},
		{"lock_entries", u(f.LockEntries)},
		{"lock_bytes", u(f.LockBytes)},
		{"persistence", s.persistence()},
		{"grant_mode", grantMode},
		{"pushdown", push},
	}
}

func (s *environment) persistence() string {
	if s.api.HasHandlers("vdb.transaction.commit.apply") {
		return "sync plugin attached"
	}
	return "none: the Delta lives in memory only"
}

func (s *environment) hasProcess(account string) bool {
	return s.grants != nil && s.grants.HasProcess(account)
}

func (s *environment) accountsRows(host.SessionInfo) [][]string {
	var rows [][]string
	for _, a := range s.grants.Accounts() {
		reach := "1"
		if !a.Reachable {
			reach = "0"
		}
		reason := engine.NULL
		if a.Reason != "" {
			reason = a.Reason
		}
		rows = append(rows, []string{a.User, a.Host, a.Method, engine.Time(a.GrantsReadAt), reach, reason})
	}
	return rows
}

func (s *environment) catalogErrorsRows(host.SessionInfo) [][]string {
	var rows [][]string
	for _, e := range s.rebuild.Errors() {
		rows = append(rows, []string{e.Type, e.Schema, e.Name, e.Error})
	}
	return rows
}

func (s *environment) schemaChangesRows(host.SessionInfo) [][]string {
	if s.poll == nil {
		return nil
	}
	var rows [][]string
	for _, c := range s.poll.Changes() {
		rows = append(rows, []string{u(c.Seq), engine.Time(c.AppliedAt), c.Schema, c.Table, c.Change, c.DeltaEffect, schemapoll.AffectedJSON(c.Affected)})
	}
	return rows
}

func (s *environment) metricsRows(host.SessionInfo) [][]string {
	var rows [][]string
	for _, m := range s.metrics.Rows() {
		rows = append(rows, []string{m.Name, m.Labels, strconv.FormatFloat(m.Value, 'g', -1, 64)})
	}
	return rows
}

func (s *environment) registerProviders() {
	s.eng.RegisterSchema(engine.Product{
		HasProcess: s.hasProcess,
		LastChange: func(t host.TableID) time.Time {
			if s.poll == nil {
				return time.Time{}
			}
			return s.poll.LastChange(t)
		},
		Status: s.statusRows, Accounts: s.accountsRows, CatalogErrors: s.catalogErrorsRows,
		SchemaChanges: s.schemaChangesRows, Metrics: s.metricsRows,
	})
}

// registerMetrics adds the sources of product doc 14 §7's metrics.
func (s *environment) registerMetrics() {
	s.metrics.Source(func(set func(name, labels string, v float64)) {
		s.eng.Metrics(set)
		set("vdb_logins_accepted_total", "", float64(s.relay.Accepted.Load()))
		set("vdb_logins_refused_total", "", float64(s.relay.Refused.Load()))
		set("vdb_logins_password_asked_total", "", float64(s.relay.PasswordAsked.Load()))
		if t, d, e := s.grants.PollInfo(); !t.IsZero() {
			set("vdb_grant_poll_seconds", "", d.Seconds())
			ok := 1.0
			if e != "" {
				ok = 0
			}
			set("vdb_grant_poll_ok", "", ok)
		}
		if s.poll != nil {
			set("vdb_source_schema_changes_total", "", float64(len(s.poll.Changes())))
		}
		var stmts float64
		for _, id := range s.eng.SessionIDs() {
			stmts += float64(s.events.Counts(id).Statements)
		}
		set("vdb_statements_open_sessions", "", stmts)
	})
}
