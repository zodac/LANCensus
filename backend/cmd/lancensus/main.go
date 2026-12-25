// Command lancensus is a small device inventory for a home network.
package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"
	_ "time/tzdata" // the image has no time zone files

	"github.com/zodac/LANCensus/internal/arp"
	"github.com/zodac/LANCensus/internal/auth"
	"github.com/zodac/LANCensus/internal/config"
	"github.com/zodac/LANCensus/internal/database"
	"github.com/zodac/LANCensus/internal/monitor"
	"github.com/zodac/LANCensus/internal/notify"
	"github.com/zodac/LANCensus/internal/portscan"
	"github.com/zodac/LANCensus/internal/store"
	"github.com/zodac/LANCensus/internal/vendors"
	"github.com/zodac/LANCensus/internal/web"
)

const databasePatience = time.Minute

// version is set by the Dockerfile, from the VERSION file.
var version = "0.0.0-development"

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
	slog.Info("Starting LANCensus", "version", version, "scanInterval", settings.ScanInterval.String(),
		"notifications", settings.AppriseURL != "", "oidc", settings.OIDC.Enabled, "password", settings.Password.Enabled)
	if !settings.OIDC.Enabled && !settings.Password.Enabled {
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
	devices := store.New(pool)
	seeded, err := devices.Seed(ctx, settings.Categories, settings.Owners, settings.Rooms)
	if err != nil {
		return fmt.Errorf("store the categories, owners and rooms: %w", err)
	}
	if seeded {
		slog.Info("The database is new, and was filled from the settings",
			"categories", len(settings.Categories), "owners", len(settings.Owners), "rooms", len(settings.Rooms))
	}
	makers, err := vendors.Load()
	if err != nil {
		return err
	}

	ui, err := web.EmbeddedUI()
	if err != nil {
		return fmt.Errorf("open the interface: %w", err)
	}
	icons, err := web.LoadIcons(ui)
	if err != nil {
		return err
	}
	for _, category := range settings.Categories {
		if _, ok := icons[category.Icon]; !ok && len(icons) > 0 && seeded {
			slog.Warn("CATEGORIES names an icon that doesn't exist, so a plain one is drawn", "category", category.Name, "icon", category.Icon)
		}
	}

	options := monitor.Options{
		Interfaces: settings.Interfaces, Scans: settings.Scans, Interval: settings.ScanInterval, Missed: settings.OfflineAfterMissedScans,
		Retention: time.Duration(settings.PresenceRetentionDays) * 24 * time.Hour,
		AppURL:    settings.AppURL, Vendor: makers.Name, Lookup: monitor.LookupName,
	}
	api := &web.API{
		Version: version, ScanInterval: settings.ScanInterval.String(), NotifyTag: settings.AppriseTag, AppURL: settings.AppURL,
		Brand: web.Brand{Title: settings.Title, Logo: settings.Logo, Favicon: settings.Favicon}, Icons: icons,
		Store: devices, Ports: portscan.New(ctx), Vendor: makers.Name, Wake: arp.Wake,
	}
	if settings.AppriseURL != "" {
		apprise := notify.New(settings.AppriseURL, settings.AppriseTag)
		options.Notifier, api.Notify = apprise, apprise.Send
	}
	if settings.OIDC.Enabled || settings.Password.Enabled {
		api.Auth = auth.New(settings.OIDC, settings.Password, settings.AppURL, settings.SessionLength, devices)
	}
	if api.Auth != nil && !strings.HasPrefix(strings.ToLower(settings.AppURL), "https://") {
		slog.Warn("APP_URL isn't https. Without https, others on the network could read passwords and the sign-in cookie")
	}
	if settings.OIDC.Enabled {
		go api.Auth.Check()
	}
	scans := monitor.New(devices, arp.Scanner{}, options)
	api.Scans = scans

	// Either one ending ends the other, and both finish before the database closes
	ctx, stop := context.WithCancel(ctx)
	var group sync.WaitGroup
	defer group.Wait()
	defer stop()
	group.Go(func() { scans.Run(ctx) })
	return web.Serve(ctx, settings.Listen, web.Handler(devices, api, ui))
}
