package config

import (
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/zodac/LANCensus/internal/schedule"
)

// loadWith loads the settings with a database password, plus or overridden by the given pairs.
func loadWith(pairs ...string) (Config, error) {
	env := map[string]string{"DB_PASSWORD": "hunter2"}
	for i := 0; i < len(pairs); i += 2 {
		env[pairs[i]] = pairs[i+1]
	}
	return load(func(name string) (string, bool) {
		value, ok := env[name]
		return value, ok
	})
}

func write(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "secret")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestDefaults(t *testing.T) {
	c, err := loadWith()
	if err != nil {
		t.Fatal(err)
	}
	if c.Listen != "0.0.0.0:8282" || c.Location != time.UTC || c.LogLevel != slog.LevelInfo {
		t.Errorf("listen %q, location %v, log level %v", c.Listen, c.Location, c.LogLevel)
	}
	if c.ScanInterval != schedule.Every(5*time.Minute) || c.OfflineAfterMissedScans != 3 || c.PresenceRetentionDays != 365 {
		t.Errorf("interval %v, missed scans %d, retention %d", c.ScanInterval, c.OfflineAfterMissedScans, c.PresenceRetentionDays)
	}
	if len(c.Interfaces) != 0 || len(c.Scans) != 0 || len(c.Owners) != 0 || len(c.Rooms) != 0 ||
		len(c.DeviceTypes) == 0 || c.Title != "LANCensus" || c.UpdateCheck || c.MDNSNames || c.NamesAtOnce != 8 {
		t.Errorf("unexpected defaults: %+v", c)
	}
	if want := []string{"openid", "email", "groups", "profile"}; !slices.Equal(c.OIDC.Scopes, want) {
		t.Errorf("scopes %v, want %v", c.OIDC.Scopes, want)
	}
}

func TestValues(t *testing.T) {
	c, err := loadWith(
		"HOST", "127.0.0.1", "PORT", "9000", "TZ", "Europe/Berlin", "LOG_LEVEL", "DEBUG", "SCAN_INTERVAL", " 30s ",
		"NETWORK_INTERFACES_TO_SCAN", "eth0  wlan0", "ADDITIONAL_SUBNETS_TO_SCAN", "eth0:192.168.5.0/24, br-lan:10.0.0.0/16",
		"DEVICE_TYPES", "Phone:phone, Smart home:home", "OWNERS", "Ann, Bob", "ROOMS", "Kitchen, Living room",
		"APP_URL", "https://lan.example.com/", "APP_UPDATE_CHECK_ENABLED", "true", "ENABLE_MDNS_SCAN_FOR_DEVICE_NAMES", "true",
		"MDNS_SCAN_DEVICES_AT_ONCE", "32",
	)
	if err != nil {
		t.Fatal(err)
	}
	if c.Listen != "127.0.0.1:9000" || c.Location.String() != "Europe/Berlin" || c.LogLevel != slog.LevelDebug ||
		c.ScanInterval != schedule.Every(30*time.Second) {
		t.Errorf("unexpected values: %+v", c)
	}
	if !slices.Equal(c.Interfaces, []string{"eth0", "wlan0"}) || !slices.Equal(c.Owners, []string{"Ann", "Bob"}) {
		t.Errorf("interfaces %v, owners %v", c.Interfaces, c.Owners)
	}
	if !slices.Equal(c.Rooms, []string{"Kitchen", "Living room"}) {
		t.Errorf("rooms %v", c.Rooms)
	}
	if len(c.Scans) != 2 || c.Scans[1].Interface != "br-lan" || c.Scans[1].Subnet.String() != "10.0.0.0/16" {
		t.Errorf("scans %v", c.Scans)
	}
	if want := []DeviceType{{"Phone", "phone"}, {"Smart home", "home"}}; !slices.Equal(c.DeviceTypes, want) {
		t.Errorf("device types %v, want %v", c.DeviceTypes, want)
	}
	if !c.MDNSNames || c.NamesAtOnce != 32 {
		t.Errorf("mDNS is %t, for %d at once", c.MDNSNames, c.NamesAtOnce)
	}
	if !c.UpdateCheck {
		t.Error("the update check is off")
	}
	if c.AppURL != "https://lan.example.com" {
		t.Errorf("app URL %q", c.AppURL)
	}
}

func TestEmptyCountsAsNotSet(t *testing.T) {
	c, err := loadWith("PORT", "", "TZ", " ", "OIDC_ENABLED", "")
	if err != nil || c.Listen != "0.0.0.0:8282" {
		t.Errorf("listen %q, error %v", c.Listen, err)
	}
}

func TestNotifications(t *testing.T) {
	for events, want := range map[string][]Event{
		"": {EventNew, EventDeleted, EventOffline, EventReturned, EventScanning}, "none": {}, "Offline, ip-changed": {EventOffline, EventAddress},
	} {
		c, err := loadWith("NOTIFY_EVENTS", events, "APPRISE_URL", "http://apprise/notify/x")
		if err != nil || !slices.Equal(c.Notifications.Events, want) || c.Notifications.OfflineHours != 24 {
			t.Errorf("%q gave %+v, error %v", events, c.Notifications, err)
		}
	}
	n := Notifications{Events: Events}
	if n.Wants(EventNew) {
		t.Error("an event is wanted without an address")
	}
}

func TestAppriseAddress(t *testing.T) {
	for _, address := range []string{
		"http://127.0.0.1:8000/notify/lancensus", "https://user:secret@example.com/notify/a_b-C9/", "http://[::1]:8000/notify/x",
		"https://example.com/apps/apprise.v2/notify/key",
	} {
		if !ValidAppriseAddress(address) {
			t.Errorf("%s is refused", address)
		}
	}
	for _, address := range []string{
		"", "apprise:8000", "ftp://apprise/notify/x", "http:///notify/x", "http://:8000/notify/x", "http://apprise", "http://apprise/notify",
		"http://apprise/notify/", "http://apprise/notify/x/y", "http://apprise/xnotify/x", "http://apprise/containers/x/stop",
		"http://apprise/notify/../containers/x/stop", "http://apprise/../notify/x", "http://apprise/./notify/x", "http://apprise/notify/..",
		"http://apprise/notify/%2e%2e", "http://apprise/a%2fb/notify/x", "http://apprise/notify/%78", "http://apprise//notify/x",
		"http://apprise/a;b/notify/x", "http://apprise/admin.php/notify/x?action=delete", "http://apprise/stop?/notify/x",
		"http://apprise/stop#/notify/x", "http://apprise/notify/x?", `http://apprise/a\notify/x`, "http://apprise/notify/x y",
		"http://apprise/notify/" + strings.Repeat("x", 129),
	} {
		if ValidAppriseAddress(address) {
			t.Errorf("%s is allowed", address)
		}
	}
}

func TestInvalid(t *testing.T) {
	directory := t.TempDir()
	for _, test := range []struct{ name, value, want string }{
		{"DB_PASSWORD", "", "is required"},
		{"DB_HOST", "db:5432", "without a port"},
		{"DB_HOST", "postgres://db", "must be a host name"},
		{"DB_PORT", "x", "from 1 to 65535"},
		{"DB_SSL_MODE", "yes", "must be one of disable"},
		{"HOST", "example.com", "must be an IP address"},
		{"PORT", "0", "from 1 to 65535"},
		{"PORT", "8282x", "from 1 to 65535"},
		{"PORT", "8282.0", "from 1 to 65535"},
		{"MDNS_SCAN_DEVICES_AT_ONCE", "0", "from 1 to 256"},
		{"TZ", "Mars/Olympus", "must be a time zone"},
		{"LOG_LEVEL", "loud", "must be DEBUG, INFO, WARN or ERROR"},
		{"SCAN_INTERVAL", "120", "must be a time from 1s to 24h"},
		{"SCAN_INTERVAL", "0 0 30 2 *", "never comes"},
		{"NETWORK_INTERFACES_TO_SCAN", "eth0,eth1:1", "can't be an interface name"},
		{"NETWORK_INTERFACES_TO_SCAN", "../../etc", "can't be an interface name"},
		{"NETWORK_INTERFACES_TO_SCAN", "eth0 eth0", "twice"},
		{"ADDITIONAL_SUBNETS_TO_SCAN", "192.168.5.0/24", "must look like"},
		{"ADDITIONAL_SUBNETS_TO_SCAN", "eth0:192.168.5.0", "must look like"},
		{"ADDITIONAL_SUBNETS_TO_SCAN", "eth0:fd00::/64", "must look like"},
		{"ADDITIONAL_SUBNETS_TO_SCAN", "eth0:192.168.5.7/24", "did you mean eth0:192.168.5.0/24?"},
		{"ADDITIONAL_SUBNETS_TO_SCAN", "eth0:10.0.0.0/8", "too large"},
		{"DEVICE_TYPES", "Phone", "a name and an icon"},
		{"DEVICE_TYPES", "Phone:<b>", "a name and an icon"},
		{"DEVICE_TYPES", "Phone:a,Phone:b", "twice"},
		{"DEVICE_TYPES", "Phone:" + strings.Repeat("a", 51), "a name and an icon"},
		{"DEVICE_TYPES", strings.Repeat("ö", 201) + ":phone", "longer than 200"},
		{"OWNERS", "Ann,Ann", "twice"},
		{"OWNERS", strings.Repeat("ö", 201), "longer than 200"},
		{"OWNERS", "Zo\xeb", "UTF-8"},
		{"ROOMS", "Kitchen,Kitchen", "twice"},
		{"APPRISE_URL", "127.0.0.1:8000", "must look like https://"},
		{"APPRISE_URL", "http://127.0.0.1:2375/containers/x/stop", "must look like https://"},
		{"NOTIFY_EVENTS", "new,sneeze", "holds \"sneeze\""},
		{"NOTIFY_EVENTS", "none,new", "holds \"none\""},
		{"NOTIFY_EVENTS", "new,new", "twice"},
		{"NOTIFY_OFFLINE_HOURS", "0", "whole number"},
		{"APP_URL", "ftp://example.com", "must be a full address"},
		{"APP_LOGO", "/nonexistent.svg", "must name a mounted file"},
		{"APP_LOGO", directory, "must name a file"},
		{"APP_FAVICON", "config.go", "must name a .svg"},
		{"OIDC_ENABLED", "yes", "must be true or false"},
	} {
		t.Run(test.name+"="+test.value, func(t *testing.T) {
			_, err := loadWith(test.name, test.value)
			if err == nil || !strings.Contains(err.Error(), test.name) || !strings.Contains(err.Error(), test.want) {
				t.Errorf("got %v, want an error about %s with %q", err, test.name, test.want)
			}
		})
	}
}

func TestImages(t *testing.T) {
	path := filepath.Join(t.TempDir(), "Logo.PNG")
	if err := os.WriteFile(path, []byte("picture"), 0o600); err != nil {
		t.Fatal(err)
	}
	c, err := loadWith("APP_LOGO", path)
	if err != nil || c.Logo == nil || c.Logo.Type != "image/png" || string(c.Logo.Content) != "picture" || c.Favicon != nil {
		t.Errorf("got %+v, error %v", c.Logo, err)
	}
	if err = os.WriteFile(path, make([]byte, largestImage+1), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err = loadWith("APP_LOGO", path); err == nil || !strings.Contains(err.Error(), "larger than 1 MB") {
		t.Errorf("got %v", err)
	}
}

func TestEveryProblemIsListed(t *testing.T) {
	_, err := loadWith("PORT", "x", "SCAN_INTERVAL", "x", "TZ", "x")
	if err == nil || len(strings.Split(err.Error(), "\n")) != 3 {
		t.Errorf("want three lines, got: %v", err)
	}
}

func TestDatabase(t *testing.T) {
	c, err := loadWith()
	if err != nil {
		t.Fatal(err)
	}
	got := c.Database.ConnConfig
	if got.Host != "127.0.0.1" || got.Port != 5432 || got.Database != "lancensus" || got.User != "lancensus" ||
		got.TLSConfig != nil || c.Database.MaxConns != databaseConnections {
		t.Errorf("unexpected defaults: %s:%d, %s, %s", got.Host, got.Port, got.Database, got.User)
	}
	if mode := got.RuntimeParams["plan_cache_mode"]; mode != "force_custom_plan" {
		t.Errorf("plan_cache_mode is %q, so the list of devices would read the whole history", mode)
	}
	// Nothing needs escaping
	const special = `p@ss:w/o?r#d%zz &=+'"\$ö`
	for _, host := range []string{"db.example.com", "lancensus-db", "fd00::1"} {
		c, err = loadWith("DB_HOST", host, "DB_PORT", "6000", "DB_NAME", "my/db?x", "DB_USER", "a@b:c",
			"DB_PASSWORD", special, "DB_SSL_MODE", "require")
		if err != nil {
			t.Fatal(err)
		}
		got = c.Database.ConnConfig
		if got.Host != host || got.Port != 6000 || got.Database != "my/db?x" || got.User != "a@b:c" ||
			got.Password != special || got.TLSConfig == nil {
			t.Errorf("got %s:%d, %s, %s, %s", got.Host, got.Port, got.Database, got.User, got.Password)
		}
	}
}

func TestSecretFromFile(t *testing.T) {
	c, err := loadWith("DB_PASSWORD", "", "DB_PASSWORD_FILE", write(t, "from a file\n"))
	if err != nil || c.Database.ConnConfig.Password != "from a file" {
		t.Errorf("the password wasn't read from the file: %v", err)
	}
	for name, pairs := range map[string][]string{
		"both set": {"DB_PASSWORD_FILE", write(t, "hunter2")},
		"empty":    {"APPRISE_URL_FILE", write(t, "\n")},
		"missing":  {"APPRISE_URL_FILE", "/nonexistent"},
	} {
		if _, err = loadWith(pairs...); err == nil || len(strings.Split(err.Error(), "\n")) != 1 {
			t.Errorf("%s: want one problem, got: %v", name, err)
		}
	}
}

func TestSecretsAreNeverRepeated(t *testing.T) {
	for _, pair := range [][2]string{
		{"DB_HOST", "a b"}, // DB_PASSWORD is hunter2 here
		{"DB_PORT", "x"},
		{"APPRISE_URL", "hunter2"},
	} {
		if _, err := loadWith(pair[0], pair[1]); err == nil || strings.Contains(err.Error(), "hunter2") {
			t.Errorf("%s: got %v", pair[0], err)
		}
	}
}

func TestSignInNeedsItsSettings(t *testing.T) {
	_, err := loadWith("OIDC_ENABLED", "true")
	if err == nil {
		t.Fatal("OIDC_ENABLED=true was accepted without the rest")
	}
	for _, want := range []string{"OIDC_ISSUER_URL", "OIDC_CLIENT_ID", "OIDC_CLIENT_SECRET", "OIDC_ADMIN_GROUP", "APP_URL"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("%q isn't in: %v", want, err)
		}
	}
	c, err := loadWith("OIDC_ENABLED", "true", "OIDC_ISSUER_URL", "https://auth.example.com/", "OIDC_CLIENT_ID", "lancensus",
		"OIDC_CLIENT_SECRET", "hunter2", "OIDC_ADMIN_GROUP", "admins", "APP_URL", "https://lan.example.com/")
	if err != nil {
		t.Fatal(err)
	}
	// Some providers' issuers end in a slash, and it must match exactly
	if c.OIDC.IssuerURL != "https://auth.example.com/" || c.OIDC.GroupsClaim != "groups" || c.AppURL != "https://lan.example.com" {
		t.Errorf("got %+v, %s", c.OIDC, c.AppURL)
	}
}

func TestIssuerOverHTTP(t *testing.T) {
	for issuer, valid := range map[string]bool{
		"https://auth.example.com": true, "HTTPS://127.0.0.1:9091": true,
		"http://auth.example.com": false, "HTTP://192.168.1.5:9091": false, "http://127.0.0.1:9091": false, "http://localhost:9091": false,
	} {
		_, err := loadWith("OIDC_ENABLED", "true", "OIDC_ISSUER_URL", issuer, "OIDC_CLIENT_ID", "lancensus",
			"OIDC_CLIENT_SECRET", "hunter2", "OIDC_ADMIN_GROUP", "admins", "APP_URL", "https://lan.example.com")
		if (err == nil) != valid || (err != nil && !strings.Contains(err.Error(), "OIDC_ISSUER_URL must start with https://")) {
			t.Errorf("%s: %v", issuer, err)
		}
	}
}

func TestAppURLOverHTTP(t *testing.T) {
	for address, valid := range map[string]bool{
		"https://lan.example.com": true, "HTTPS://192.168.1.5": true,
		"http://lan.example.com": false, "HTTP://192.168.1.5:8282": false, "http://localhost:8282": false,
	} {
		_, err := loadWith("OIDC_ENABLED", "true", "OIDC_ISSUER_URL", "https://auth.example.com", "OIDC_CLIENT_ID", "lancensus",
			"OIDC_CLIENT_SECRET", "hunter2", "OIDC_ADMIN_GROUP", "admins", "APP_URL", address)
		if (err == nil) != valid || (err != nil && !strings.Contains(err.Error(), "APP_URL must start with https://")) {
			t.Errorf("%s: %v", address, err)
		}
		// Without OIDC, either will do
		if _, err := loadWith("APP_URL", address); err != nil {
			t.Errorf("%s without OIDC: %v", address, err)
		}
	}
}

func TestSessionLength(t *testing.T) {
	for value, want := range map[string]time.Duration{
		"": 7 * 24 * time.Hour, "5m": 5 * time.Minute, "12h": 12 * time.Hour, "365d": 365 * 24 * time.Hour,
	} {
		if c, err := loadWith("SESSION_LENGTH", value); err != nil || c.SessionLength != want {
			t.Errorf("%q: got %s, error %v", value, c.SessionLength, err)
		}
	}
	for _, value := range []string{"7", "0d", "4m", "366d", "-7d", "1.5h", "7 d", "7D", "1h30m", "99999d"} {
		if _, err := loadWith("SESSION_LENGTH", value); err == nil || !strings.Contains(err.Error(), "SESSION_LENGTH must") {
			t.Errorf("%q: got %v", value, err)
		}
	}
}

func TestPassword(t *testing.T) {
	// It needs no OIDC
	c, err := loadWith("PASSWORD_AUTH_ENABLED", "true", "ADMIN_USERNAME", "boss", "ADMIN_PASSWORD", "twelve chars")
	if err != nil || c.Password != (Password{true, "boss", "twelve chars"}) || c.OIDC.Enabled {
		t.Errorf("got %+v, error %v", c.Password, err)
	}
	_, err = loadWith("PASSWORD_AUTH_ENABLED", "true", "ADMIN_PASSWORD", "hunter2")
	if err == nil || !strings.Contains(err.Error(), "ADMIN_USERNAME is required") ||
		!strings.Contains(err.Error(), "at least 12") || strings.Contains(err.Error(), "hunter2") {
		t.Errorf("got %v", err)
	}
	if c, err = loadWith("ADMIN_USERNAME", "boss", "ADMIN_PASSWORD", ""); err != nil || c.Password.Enabled {
		t.Errorf("while it is off: got %+v, error %v", c.Password, err)
	}
}

func TestInventory(t *testing.T) {
	c, err := loadWith("INVENTORY_TOOL", "Homebox", "INVENTORY_URL", "http://box.lan:7745/", "INVENTORY_API_KEY_FILE", write(t, "key\n"))
	if err != nil || c.Inventory != (Inventory{Tool: "homebox", URL: "http://box.lan:7745", Key: "key"}) {
		t.Errorf("got %+v, error %v", c.Inventory, err)
	}
	for _, pairs := range [][]string{
		{"INVENTORY_TOOL", "homebox"},
		{"INVENTORY_URL", "http://box.lan"},
		{"INVENTORY_API_KEY", "hunter3"},
		{"INVENTORY_URL", "http://box.lan", "INVENTORY_API_KEY", "hunter3"},
		{"INVENTORY_TOOL", "homebox", "INVENTORY_URL", "http://box.lan"},
		{"INVENTORY_TOOL", "homebox", "INVENTORY_API_KEY", "hunter3"},
		{"INVENTORY_TOOL", "homebox", "INVENTORY_URL", "box.lan", "INVENTORY_API_KEY", "hunter3"},
		{"INVENTORY_TOOL", "homebox", "INVENTORY_URL", "http://me:hunter3@box.lan", "INVENTORY_API_KEY", "hunter3"},
	} {
		if _, err := loadWith(pairs...); err == nil || !strings.Contains(err.Error(), "INVENTORY_") || strings.Contains(err.Error(), "hunter3") {
			t.Errorf("%v gave %v", pairs, err)
		}
	}
}

func TestMCPNeedsASignIn(t *testing.T) {
	if c, err := loadWith(); err != nil || c.MCP {
		t.Errorf("by default got %t, error %v", c.MCP, err)
	}
	if _, err := loadWith("MCP_ENABLED", "true"); err == nil || !strings.Contains(err.Error(), "MCP_ENABLED needs a way to sign in") {
		t.Errorf("without a sign-in got %v", err)
	}
	c, err := loadWith("MCP_ENABLED", "true", "PASSWORD_AUTH_ENABLED", "true", "ADMIN_USERNAME", "boss", "ADMIN_PASSWORD", "twelve chars")
	if err != nil || !c.MCP {
		t.Errorf("with a password got %t, error %v", c.MCP, err)
	}
}
