// Command vdb-mysql is VDB for MySQL: it wires vdb-core, vdb-mysql-engine
// (storage) and vdb-mysql-daemon (logins, the plug-in socket, VDB's rules)
// together, manages mysqld, and runs them (implementation plan doc 09 §2.2).
package main

import (
	"fmt"
	"log/slog"
	"os"

	core "github.com/virtual-db/vdb-core"
	engine "github.com/virtual-db/vdb-mysql-engine"

	"github.com/virtual-db/vdb-mysql/internal/config"
)

// version is set at build time with -ldflags "-X main.version=<tag>".
var version = "dev"

func main() {
	if len(os.Args) == 3 && os.Args[1] == "check-collations" {
		os.Exit(checkCollations(os.Args[2]))
	}
	cfg, err := config.Load()
	if err != nil {
		setupLogging("json")
		slog.Error("vdb-mysql: configuration", "pkg", "main", "err", err)
		os.Exit(2)
	}
	setupLogging(cfg.LogFormat)

	app := core.New(core.Config{
		PluginDir:        cfg.PluginDir,
		MemoryReserve:    cfg.MemoryReserve,
		DeltaMaxBytes:    cfg.DeltaMaxBytes,
		CountDeclineKeys: cfg.CountMaxShadowed,
		LookupBatch:      cfg.Source.LookupBatch,
	})
	env, err := newEnvironment(cfg, app.DriverAPI(), version)
	if err != nil {
		slog.Error("vdb-mysql: start", "pkg", "main", "err", err)
		os.Exit(1)
	}
	app.UseDriver(env)

	if err := app.Run(); err != nil {
		slog.Error("vdb-mysql stopped", "pkg", "main", "err", err)
		os.Exit(1)
	}
}

func setupLogging(format string) {
	opts := &slog.HandlerOptions{Level: slog.LevelInfo}
	if os.Getenv("VDB_LOG_LEVEL") == "debug" {
		opts.Level = slog.LevelDebug
	}
	var h slog.Handler = slog.NewJSONHandler(os.Stderr, opts)
	if format == "text" {
		h = slog.NewTextHandler(os.Stderr, opts)
	}
	slog.SetDefault(slog.New(h))
}

// checkCollations is the image build's check (vdb-mysql#23): the engine's
// proven.yaml must have an entry for the image's mysqld release, or every
// non-binary string index of that image would read whole tables.
func checkCollations(release string) int {
	if engine.CollationsProven(release) {
		fmt.Printf("vdb-mysql: collations proven for mysqld %s\n", release)
		return 0
	}
	fmt.Fprintf(os.Stderr, "vdb-mysql: no proven collations for mysqld %s in vdb-mysql-engine's proven.yaml.\n"+
		"Run the collation proof suite for this release (vdb-tests: runner collations) and add its results to\n"+
		"vdb-mysql-engine/proven.yaml by pull request first.\n", release)
	return 1
}
