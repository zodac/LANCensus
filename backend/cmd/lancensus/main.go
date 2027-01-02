// Command lancensus is a small device inventory for a home network.
package main

import (
	"context"
	"fmt"
	"io/fs"
	"log/slog"
	"net/url"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"
	_ "time/tzdata" // the image has no time zone files

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/zodac/LANCensus/internal/arp"
	"github.com/zodac/LANCensus/internal/auth"
	"github.com/zodac/LANCensus/internal/config"
	"github.com/zodac/LANCensus/internal/database"
	"github.com/zodac/LANCensus/internal/inventory"
	"github.com/zodac/LANCensus/internal/inventory/tools"
	"github.com/zodac/LANCensus/internal/monitor"
	"github.com/zodac/LANCensus/internal/notify"
	"github.com/zodac/LANCensus/internal/portscan"
	"github.com/zodac/LANCensus/internal/schedule"
	"github.com/zodac/LANCensus/internal/store"
	"github.com/zodac/LANCensus/internal/update"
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
		return run(ctx, time.Now())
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

func run(ctx context.Context, started time.Time) error {
	settings, items, err := configure()
	if err != nil {
		return err
	}
	pool, err := openDatabase(ctx, settings.Database)
	if err != nil {
		return err
	}
	defer pool.Close()
	devices := store.New(pool)
	seeded, interval, err := seed(ctx, devices, settings)
	if err != nil {
		return err
	}
	makers, err := vendors.Load()
	if err != nil {
		return err
	}

	ui, icons, err := openInterface()
	if err != nil {
		return err
	}
	if seeded {
		warnOfUnknownIcons(settings.DeviceTypes, icons)
	}

	// Either the scans or the web server ending ends the other, and everything finishes before the database closes
	ctx, stop := context.WithCancel(ctx)
	notifier := notify.New(ctx, devices.Notifications, settings.AppURL)
	defer notifier.Wait()
	var group sync.WaitGroup
	defer group.Wait()
	defer stop()

	options := scanOptions(settings)
	options.Interval, options.Vendor, options.Notifier = interval, makers.Name, notifier
	updates := update.New()
	api := newAPI(settings, devices)
	api.Inventory = items
	api.Newer, api.Icons, api.Ports, api.Vendor, api.Notifier = updates.Newer, icons, portscan.New(ctx), makers.Name, notifier
	if settings.OIDC.Enabled {
		go api.Auth.Check(ctx)
	}
	scans := monitor.New(devices, arp.Scanner{}, options)
	api.Scans = scans

	if settings.UpdateCheck {
		group.Go(func() { updates.Check(ctx, version) })
	}
	return web.Serve(ctx, settings.Listen, web.Handler(devices, api, ui), started, func() {
		group.Go(func() { scans.Run(ctx) })
	})
}

// scanOptions returns what the settings say about scanning.
func scanOptions(settings config.Config) monitor.Options {
	options := monitor.Options{
		Interfaces: settings.Interfaces, Scans: settings.Scans, Missed: settings.OfflineAfterMissedScans,
		Retention: time.Duration(settings.PresenceRetentionDays) * 24 * time.Hour,
		Lookup:    monitor.DNSName, NamesAtOnce: settings.NamesAtOnce,
	}
	if settings.MDNSNames {
		options.Lookup = monitor.DNSOrMDNSName
	}
	return options
}

// configure reads the settings, and returns the inventory that they name, which is nil if there is none.
func configure() (config.Config, *inventory.Inventory, error) {
	settings, err := config.Load()
	if err != nil {
		return config.Config{}, nil, fmt.Errorf("LANCensus can't start, as these settings are wrong:\n  - %s",
			strings.ReplaceAll(err.Error(), "\n", "\n  - "))
	}
	time.Local = settings.Location
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: settings.LogLevel})))
	slog.Info("Starting LANCensus", "version", version, "oidc", settings.OIDC.Enabled, "password", settings.Password.Enabled)
	if !settings.OIDC.Enabled && !settings.Password.Enabled {
		slog.Warn("There is no sign-in: everybody who can reach this address is an administrator", "address", settings.Listen)
	}
	if settings.MCP {
		slog.Info("The MCP server is enabled", "path", "/mcp")
	}
	var items *inventory.Inventory
	if from := settings.Inventory; from.Tool != "" {
		if items, err = tools.New(from.Tool, from.URL, from.Key); err != nil {
			return config.Config{}, nil, fmt.Errorf("LANCensus can't start, as this setting is wrong:\n  - %w", err)
		}
		slog.Info("Linked to inventory tool", "tool", items.Name(), "address", from.URL)
	}
	return settings, items, nil
}

// newAPI returns the part of the API that only needs the settings and the database.
func newAPI(settings config.Config, devices *store.Store) *web.API {
	api := &web.API{
		Version: version, AppURL: settings.AppURL, Store: devices, Wake: arp.Wake,
		MCP:   settings.MCP,
		Brand: web.Brand{Title: settings.Title, Logo: settings.Logo, Favicon: settings.Favicon},
	}
	if !settings.OIDC.Enabled && !settings.Password.Enabled {
		return api
	}
	api.Auth = auth.New(settings.OIDC, settings.Password, settings.AppURL, settings.SessionLength, devices)
	if !strings.HasPrefix(strings.ToLower(settings.AppURL), "https://") {
		slog.Warn("APP_URL isn't https. Without https, others on the network could read passwords and the sign-in cookie")
	}
	return api
}

// openInterface returns the files of the interface, and the icons among them.
func openInterface() (fs.FS, web.Icons, error) {
	ui, err := web.EmbeddedUI()
	if err != nil {
		return nil, nil, fmt.Errorf("open the interface: %w", err)
	}
	icons, err := web.LoadIcons(ui)
	return ui, icons, err
}

// openDatabase connects to the database and brings its tables up to date.
func openDatabase(ctx context.Context, settings *pgxpool.Config) (*pgxpool.Pool, error) {
	pool, err := database.Open(ctx, settings, databasePatience)
	if err != nil {
		return nil, err
	}
	if err = database.Migrate(ctx, pool); err != nil {
		pool.Close()
		return nil, fmt.Errorf("update the database: %w", err)
	}
	return pool, nil
}

// seed stores the settings that only a new instance takes from the environment. It tells whether the labels were among them, and
// returns the scan interval in use.
func seed(ctx context.Context, devices *store.Store, settings config.Config) (bool, schedule.Schedule, error) {
	seeded, err := devices.Seed(ctx, settings.DeviceTypes, settings.Owners, settings.Rooms)
	if err != nil {
		return false, schedule.Schedule{}, fmt.Errorf("store the device types, owners and rooms: %w", err)
	}
	if seeded {
		slog.Info("The database is new, and was filled from the settings",
			"deviceTypes", len(settings.DeviceTypes), "owners", len(settings.Owners), "rooms", len(settings.Rooms))
	}
	if err = seedNotifications(ctx, devices, settings.Notifications); err != nil {
		return false, schedule.Schedule{}, err
	}
	interval, err := seedScanInterval(ctx, devices, settings.ScanInterval)
	return seeded, interval, err
}

// warnOfUnknownIcons does nothing without the interface, which has the icons.
func warnOfUnknownIcons(deviceTypes []config.DeviceType, icons web.Icons) {
	for _, deviceType := range deviceTypes {
		if _, ok := icons[deviceType.Icon]; !ok && len(icons) > 0 {
			slog.Warn("DEVICE_TYPES names an icon that doesn't exist, so a plain one is drawn",
				"deviceType", deviceType.Name, "icon", deviceType.Icon)
		}
	}
}

// seedScanInterval stores the interval of a new instance, and returns and logs the one in use.
func seedScanInterval(ctx context.Context, devices *store.Store, setting schedule.Schedule) (schedule.Schedule, error) {
	if _, err := devices.SeedScanInterval(ctx, setting); err != nil {
		return schedule.Schedule{}, err
	}
	used, err := devices.ScanInterval(ctx)
	if err != nil {
		return schedule.Schedule{}, err
	}
	slog.Info("Scan interval", "interval", used.String())
	if used.String() != setting.String() {
		slog.Info("SCAN_INTERVAL isn't used, as it only counts at the first start. The interval is changed on the Settings page")
	}
	return used, nil
}

// notificationFields returns what is logged about the settings: nothing that is empty, or that does nothing while notifications are off.
func notificationFields(used config.Notifications) []any {
	if used.URL == "" {
		return []any{"enabled", false}
	}
	address := "invalid"
	if parsed, err := url.Parse(used.URL); err == nil {
		address = parsed.Redacted() // without its password
	}
	fields := []any{"enabled", true, "url", address}
	if used.Tag != "" {
		fields = append(fields, "tag", used.Tag)
	}
	if len(used.Events) > 0 {
		fields = append(fields, "events", used.Events)
	}
	return append(fields, "offlineHours", used.OfflineHours)
}

// seedNotifications stores the settings of a new instance, and logs those in use.
func seedNotifications(ctx context.Context, devices *store.Store, settings config.Notifications) error {
	seeded, err := devices.SeedNotifications(ctx, settings)
	if err != nil {
		return err
	}
	used, err := devices.Notifications(ctx)
	if err != nil {
		return err
	}
	slog.Info("Notifications", notificationFields(used)...)
	if !seeded && settings.URL != "" && settings.URL != used.URL {
		slog.Info("APPRISE_URL isn't used, as it only counts at the first start. The address is changed on the Settings page")
	}
	return nil
}
