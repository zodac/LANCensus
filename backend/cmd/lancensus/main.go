// Command lancensus is a small device inventory for a home network.
package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"
	_ "time/tzdata" // the image has no time zone files

	"github.com/zodac/LANCensus/internal/config"
	"github.com/zodac/LANCensus/internal/database"
	"github.com/zodac/LANCensus/internal/web"
)

const databasePatience = time.Minute

// version is set by the Dockerfile.
var version = "development"

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	err := command(ctx, os.Args[1:])
	stop()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func command(ctx context.Context, args []string) error {
	switch {
	case len(args) == 0:
		return run(ctx)
	case len(args) == 1 && args[0] == "healthcheck":
		address, err := config.ListenAddress()
		if err != nil {
			return fmt.Errorf("settings: %w", err)
		}
		return web.CheckHealth(ctx, address)
	default:
		return fmt.Errorf("unknown arguments %q: lancensus takes none, or healthcheck", args)
	}
}

func run(ctx context.Context) error {
	settings, err := config.Load()
	if err != nil {
		return fmt.Errorf("LANCensus can't start, as these settings are wrong:\n  - %s", strings.ReplaceAll(err.Error(), "\n", "\n  - "))
	}
	time.Local = settings.Location
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: settings.LogLevel})))
	slog.Info("Starting LANCensus", "version", version)
	if !settings.OIDC.Enabled {
		slog.Warn("There is no sign-in: everybody who can reach this address is an administrator", "address", settings.Listen)
	}

	pool, err := database.Open(ctx, settings.Database, databasePatience)
	if err != nil {
		return err
	}
	defer pool.Close()
	if err = database.Migrate(ctx, pool); err != nil {
		return fmt.Errorf("update the database: %w", err)
	}
	return web.Serve(ctx, settings.Listen, web.Handler(pool))
}
