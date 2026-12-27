// environment.go is the start-up order (implementation plan doc 09 §2.2):
// Run executes the steps of doc 02 §4.1 in order, one method per step, and
// blocks; Stop executes doc 02 §4.2 step 2. Each step's failure ends Run with
// an error naming the step. It is what vdb-core runs.
package main

import (
	"context"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	core "github.com/virtual-db/vdb-core"
	"github.com/virtual-db/vdb-mysql-daemon/events"
	"github.com/virtual-db/vdb-mysql-daemon/handshake"
	"github.com/virtual-db/vdb-mysql-daemon/login"
	"github.com/virtual-db/vdb-mysql-daemon/protocol"
	engine "github.com/virtual-db/vdb-mysql-engine"
	"github.com/virtual-db/vdb-mysql-engine/host"

	"github.com/virtual-db/vdb-mysql/internal/config"
	"github.com/virtual-db/vdb-mysql/internal/control"
	"github.com/virtual-db/vdb-mysql/internal/ddl"
	"github.com/virtual-db/vdb-mysql/internal/discovery"
	"github.com/virtual-db/vdb-mysql/internal/grants"
	"github.com/virtual-db/vdb-mysql/internal/logx"
	"github.com/virtual-db/vdb-mysql/internal/metrics"
	"github.com/virtual-db/vdb-mysql/internal/rebuild"
	"github.com/virtual-db/vdb-mysql/internal/schemapoll"
	"github.com/virtual-db/vdb-mysql/internal/supervisor"
)

var log = logx.Pkg("server")

// environment runs VDB: storage, the plug-in socket, mysqld and what keeps it
// like the Source.
type environment struct {
	cfg     *config.Config
	api     host.DriverAPI
	eng     *engine.Engine
	sup     *supervisor.Supervisor
	version string

	disc        *discovery.Discoverer
	dbs         []discovery.Database
	listener    *protocol.Server
	ctl         *control.Control
	grants      *grants.Manager
	rebuild     *rebuild.Rebuilder
	events      *events.Handler
	poll        *schemapoll.Poller
	metrics     *metrics.Registry
	relay       *login.Relay
	rebuildErrs []rebuild.Error

	mu        sync.Mutex
	state     string
	mysqldV   string
	cancel    context.CancelFunc
	done      chan struct{}
	recover   sync.Mutex
	cleanOnce sync.Once
}

var (
	_ core.Server         = (*environment)(nil)
	_ core.SourceProvider = (*environment)(nil)
	_ core.MemoryProber   = (*environment)(nil)
)

// newEnvironment builds the parts. Nothing starts until Run.
func newEnvironment(cfg *config.Config, api core.DriverAPI, version string) (*environment, error) {
	eng, err := engine.New(engine.Settings{Source: cfg.Source, Release: mysqldRelease(), CollationsUnderTest: cfg.CollationsUnderTest,
		InsertBatch: cfg.InsertBatch, WriteBatch: cfg.WriteBatch, AutoIncrementGap: cfg.AutoIncrementGap}, api)
	if err != nil {
		return nil, err
	}
	handshake.ClientName = "vdb-mysql"
	return &environment{cfg: cfg, api: api, eng: eng, version: version, state: "starting", done: make(chan struct{}),
		sup: supervisor.New(cfg.Mysqld, cfg.Socket, cfg.MysqldSocket), metrics: metrics.New()}, nil
}

// Source returns the Source reader vdb-core reads through.
func (s *environment) Source() core.Source { return s.eng.Source() }

// MemoryProbe returns the resident memory of vdb-mysql and mysqld together.
func (s *environment) MemoryProbe() (uint64, error) { return supervisor.MemoryProbe(s.sup)() }

func (s *environment) setState(st string) {
	s.mu.Lock()
	s.state = st
	s.mu.Unlock()
	log.Info("state", "state", st)
}

// Run executes start-up steps 5 to 11 and blocks until Stop.
func (s *environment) Run() error {
	ctx, cancel := context.WithCancel(context.Background())
	s.mu.Lock()
	s.cancel = cancel
	s.mu.Unlock()
	steps := []struct {
		name string
		fn   func(context.Context) error
	}{
		{"connect to the Source", s.connectSource},
		{"discover the Source", s.discover},
		{"open the plug-in socket", s.listen},
		{"start mysqld", s.startMysqld},
		{"rebuild the data directory", s.rebuildAll},
		{"open the client port", s.openPort},
		{"start the pollers", s.startPollers},
	}
	for _, st := range steps {
		if err := st.fn(ctx); err != nil {
			log.Error("start-up step failed", "step", st.name, "err", err)
			s.setState("failed: " + st.name)
			s.cleanup()
			return fmt.Errorf("server: %s: %w", st.name, err)
		}
	}
	s.setState("ready")
	<-s.done
	return nil
}

// Step 5: TLS to the Source and the service-account pool.
func (s *environment) connectSource(ctx context.Context) error {
	if err := s.eng.Connect(ctx); err != nil {
		return err
	}
	log.Info("connected to the Source", "host", s.cfg.Source.Host, "version", s.eng.Source().Version())
	return nil
}

// Step 6: databases, tables, objects and accounts into the catalog and the account set.
func (s *environment) discover(ctx context.Context) error {
	if len(s.cfg.CollationsUnderTest) > 0 {
		log.Warn("collations under test are treated as proven; for the collation proof suite only", "collations", s.cfg.CollationsUnderTest)
	}
	d, err := discovery.New(s.eng.Source(), s.eng, s.cfg.Source.Databases)
	if err != nil {
		return err
	}
	s.disc = d
	res, err := d.Run(ctx)
	if err != nil {
		return err
	}
	s.dbs = res.Databases
	if err := s.api.Catalog().Load(res.Tables, res.Objects); err != nil {
		return err
	}
	for _, db := range s.dbs {
		_ = s.eng.RefreshStatistics(ctx, db.Name)
	}
	s.grants = grants.New(grants.Config{
		Source:      s.sourceQuerier,
		Mysqld:      s.mysqldQuerier,
		Exec:        s.mysqldExec,
		Exposed:     s.exposed(),
		ServiceUser: s.cfg.Source.User,
	})
	src := s.eng.Source()
	if c, err := handshake.Dial(src.Addr(), src.TLS(), s.cfg.Source.ConnectWait); err == nil {
		s.grants.SetDefaultMethod(c.ServerDef)
		c.Close()
	}
	if err := s.grants.Load(ctx); err != nil {
		return err
	}
	var errs []rebuild.Error
	for _, e := range res.Errors {
		errs = append(errs, rebuild.Error{Type: e.Type, Schema: e.Schema, Name: e.Name, Error: e.Error})
	}
	for _, e := range res.Warnings {
		errs = append(errs, rebuild.Error{Type: e.Type, Schema: e.Schema, Name: e.Name, Error: "warning: " + e.Error})
	}
	s.rebuildErrs = errs
	log.Info("discovered the Source", "databases", len(res.Databases), "tables", len(res.Tables), "objects", len(res.Objects))
	return nil
}

func (s *environment) exposed() []string {
	var out []string
	for _, d := range s.dbs {
		out = append(out, d.Name)
	}
	return out
}

func (s *environment) sourceQuerier(ctx context.Context, sql string) ([][]string, error) {
	rows, err := s.eng.Source().Query(ctx, sql)
	if err != nil {
		return nil, err
	}
	return strRows(rows), nil
}

func strRows(rows [][]host.Value) [][]string {
	out := make([][]string, len(rows))
	for i, r := range rows {
		out[i] = make([]string, len(r))
		for j, v := range r {
			out[i][j] = string(v.B)
		}
	}
	return out
}

func (s *environment) mysqldQuerier(ctx context.Context, sql string) ([][]string, error) {
	rows, err := s.ctl.Query(ctx, sql)
	if err != nil {
		return nil, err
	}
	out := make([][]string, len(rows))
	for i, r := range rows {
		out[i] = make([]string, len(r))
		for j, b := range r {
			out[i][j] = string(b)
		}
	}
	return out, nil
}

func (s *environment) mysqldExec(ctx context.Context, stmt string) error {
	return s.ctl.Exec(ctx, stmt)
}

// Step 7: the plug-in protocol socket. Row connections go to storage, logins
// to the relay, statements to the events handler.
func (s *environment) listen(context.Context) error {
	s.events = events.New(events.Product{
		Core:      eventCore{s.api},
		Intercept: s.queryHandled,
		Rewrite: func(statement string) []events.Range {
			var out []events.Range
			for _, r := range s.eng.RemoveEngineClause(statement) {
				out = append(out, events.Range{Start: r.Start, End: r.End})
			}
			return out
		},
		DDL: func(m *protocol.DdlCaptured) error { return ddl.Record(s.api.Catalog(), s.eng, m) },
	})
	src := s.eng.Source()
	s.relay = &login.Relay{Addr: src.Addr(), TLS: src.TLS(), Timeout: s.cfg.Source.ConnectWait + 5*time.Second,
		Success: s.grants.AfterLogin,
		// MySQL's third login method: the password itself, over TLS.
		Methods: map[string]func(password, nonce []byte) []byte{
			"sha256_password": func(password, _ []byte) []byte { return append(append([]byte(nil), password...), 0) },
		}}
	l, err := protocol.Listen(s.cfg.Socket, "vdb-mysql "+s.version, protocol.Handlers{
		Data: s.eng.Serve, Kill: s.eng.ServeKill, Login: &login.Handler{Relay: s.relay}, Event: s.events})
	if err != nil {
		return err
	}
	s.listener = l
	return nil
}

// queryHandled reports whether any handler is attached to vdb.query.received,
// so that the plug-in has to send it each statement and wait.
func (s *environment) queryHandled() bool {
	for _, point := range []string{"build_context", "intercept", "emit"} {
		if s.api.HasHandlers("vdb.query.received." + point) {
			return true
		}
	}
	return false
}

// eventCore passes connection and statement events to vdb-core.
type eventCore struct{ host.DriverAPI }

func (c eventCore) QueryCompleted(id uint64, q events.Query) {
	c.DriverAPI.QueryCompleted(id, host.QueryInfo{Query: q.Query, Digest: q.Digest, Database: q.Database, Account: q.Account,
		Duration: q.Duration, RowsAffected: q.RowsAffected, RowsSent: q.RowsSent, ErrorCode: q.ErrorCode})
}

// Step 8: the data directory from the template, mysqld without networking.
func (s *environment) startMysqld(ctx context.Context) error {
	ctl, err := control.Open(s.cfg.MysqldSocket)
	if err != nil {
		return err
	}
	s.ctl = ctl
	s.sup.SetShutdown(func(ctx context.Context) error { return s.ctl.Exec(ctx, control.Shutdown()) })
	s.sup.OnCrash(s.recoverMysqld)
	if err := s.sup.Prepare(); err != nil {
		return err
	}
	if err := s.sup.Start(false); err != nil {
		return err
	}
	return s.waitControl(ctx)
}

func (s *environment) waitControl(ctx context.Context) error {
	deadline := time.Now().Add(time.Minute)
	for {
		err := s.ctl.Ping(ctx)
		if err == nil {
			break
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("control login as vdb_admin failed: %w", err)
		}
		time.Sleep(200 * time.Millisecond)
	}
	if rows, err := s.ctl.Query(ctx, "SELECT VERSION()"); err == nil && len(rows) == 1 {
		s.mu.Lock()
		s.mysqldV = string(rows[0][0])
		s.mu.Unlock()
	}
	return nil
}

// Step 9: every object, in order.
func (s *environment) rebuildAll(ctx context.Context) error {
	if s.rebuild == nil {
		s.rebuild = rebuild.New(s.ctl, s.grants, s.api.Catalog(), s.eng, engine.SchemaTables(), func() []rebuild.Database {
			var out []rebuild.Database
			for _, d := range s.dbs {
				out = append(out, rebuild.Database{Name: d.Name, Charset: d.Charset, Collation: d.Collation})
			}
			return out
		})
		s.rebuild.AddErrors(s.rebuildErrs)
	}
	if err := s.rebuild.Run(ctx); err != nil {
		return err
	}
	s.registerProviders()
	return nil
}

// Step 10: a clean restart with networking on; the port opens only when the
// environment is complete.
func (s *environment) openPort(ctx context.Context) error {
	if err := s.sup.Shutdown(); err != nil {
		return err
	}
	if err := s.sup.Start(true); err != nil {
		return err
	}
	return s.waitControl(ctx)
}

// Step 11: the grant and schema pollers.
func (s *environment) startPollers(ctx context.Context) error {
	p, err := schemapoll.New(s.eng.Source(), s.disc, s.ctl, s.api, s.eng, statistics{s.eng}, s.exposed)
	if err != nil {
		return err
	}
	s.poll = p
	if err := p.Init(ctx); err != nil {
		log.Warn("schema fingerprints not read at start; the first poll reads them", "err", err)
	}
	go p.Run(ctx, s.cfg.SchemaPoll)
	if !s.grants.Fallback() {
		go s.grants.Run(ctx, s.cfg.GrantPoll)
	}
	s.registerMetrics()
	return nil
}

// recoverMysqld rebuilds after an unexpected mysqld exit (doc 02 §4.3).
func (s *environment) recoverMysqld() {
	s.recover.Lock()
	defer s.recover.Unlock()
	s.setState("recovering after a mysqld exit")
	s.metrics.Add("vdb_mysqld_restarts", "", 1)
	s.eng.DropSessions()
	ctx := context.Background()
	for _, step := range []func(context.Context) error{
		func(context.Context) error { return s.sup.Prepare() },
		func(ctx context.Context) error {
			if err := s.sup.Start(false); err != nil {
				return err
			}
			return s.waitControl(ctx)
		},
		s.rebuildAll,
		s.openPort,
	} {
		if err := step(ctx); err != nil {
			log.Error("recovery failed", "err", err)
			s.setState("failed: recovery")
			return
		}
	}
	s.setState("ready")
}

// Stop stops the pollers, shuts mysqld down, closes the socket and the pool.
func (s *environment) Stop() error {
	s.mu.Lock()
	if s.cancel != nil {
		s.cancel()
	}
	s.mu.Unlock()
	s.setState("stopping")
	s.sup.Stopping()
	s.cleanup()
	select {
	case <-s.done:
	default:
		close(s.done)
	}
	return nil
}

func (s *environment) cleanup() {
	s.cleanOnce.Do(s.doCleanup)
}

func (s *environment) doCleanup() {
	if s.sup != nil {
		_ = s.sup.Shutdown()
	}
	if s.listener != nil {
		_ = s.listener.Close()
	}
	if s.ctl != nil {
		_ = s.ctl.Close()
	}
	_ = s.eng.Close()
}

func mysqldRelease() string {
	if b, err := os.ReadFile("/usr/local/mysql/share/vdb/release"); err == nil {
		if v := strings.TrimSpace(string(b)); v != "" {
			return v
		}
	}
	return "8.4"
}

// statistics lets the schema poller refresh storage's statistics in its pass.
type statistics struct{ eng *engine.Engine }

func (s statistics) Refresh(ctx context.Context, db string) error {
	return s.eng.RefreshStatistics(ctx, db)
}
