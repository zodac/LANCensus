// Package config reads every setting from environment variables, and checks all of them before anything starts.
package config

import (
	"cmp"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/zodac/LANCensus/internal/schedule"
)

// Config holds every setting, already checked.
type Config struct {
	Database *pgxpool.Config

	Listen   string // host:port
	Location *time.Location
	LogLevel slog.Level

	Interfaces              []string // empty: the default route's
	Scans                   []Scan
	ScanInterval            schedule.Schedule
	OfflineAfterMissedScans int
	PresenceRetentionDays   int
	MDNSNames               bool // ask devices themselves for their names, if DNS has none
	NamesAtOnce             int  // how many devices are looked up at the same time, by DNS and mDNS

	DeviceTypes []DeviceType
	Owners      []string
	Rooms       []string

	Notifications Notifications // of a new instance

	Inventory Inventory

	OIDC          OIDC
	Password      Password
	SessionLength time.Duration // of a sign-in, however it was made
	AppURL        string

	MCP         bool // let AI agents read the devices, with an API key
	UpdateCheck bool // ask GitHub at startup whether there is a newer version

	Title   string
	Logo    *Image // nil: the built-in one
	Favicon *Image // nil: the logo
}

// Image is a picture of the owner's, read at startup.
type Image struct {
	Type    string // such as image/png
	Content []byte
}

// Scan is an extra subnet to scan on an interface.
type Scan struct {
	Interface string
	Subnet    netip.Prefix
}

// DeviceType is one that a new database starts with.
type DeviceType struct {
	Name string
	Icon string
}

// Password is the administrator who signs in with a password, beside or without an OIDC provider.
type Password struct {
	Enabled  bool
	Username string
	Password string
}

// Inventory is where the items are that devices can be linked to. The key can often write too, though the app only reads.
type Inventory struct {
	Tool string // the ID of a supported one, or empty: there is none
	URL  string
	Key  string
}

// OIDC holds the sign-in settings.
type OIDC struct {
	Enabled      bool
	IssuerURL    string
	ClientID     string
	ClientSecret string
	UserGroup    string
	AdminGroup   string
	Scopes       []string
	GroupsClaim  string
	ProviderName string
	LogoutURL    string
}

// databaseConnections is fixed, as pgx's own limit grows with the processors, past what the database in doc/docker-compose-example-full.yml accepts.
const databaseConnections = 10

var sslModes = []string{"disable", "allow", "prefer", "require", "verify-ca", "verify-full"}

const (
	largestSubnetBits  = 16 // a /16 is 65,536 addresses, about a minute of requests
	shortestPassword   = 12
	largestImage       = 1 << 20
	shortestSession    = 5 * time.Minute
	longestSession     = 365 * 24 * time.Hour // browsers keep a cookie for 400 days at most
	maxInterfaceName   = 15                   // IFNAMSIZ, without its closing zero
	defaultDeviceTypes = "Phone:smartphone,Laptop:laptop,Desktop:monitor,Server:server,Network:network,TV:tv,Printer:printer,Smart home:house"
)

var imageTypes = map[string]string{
	".gif": "image/gif", ".ico": "image/x-icon", ".jpeg": "image/jpeg", ".jpg": "image/jpeg", ".png": "image/png", ".svg": "image/svg+xml",
	".webp": "image/webp",
}

var iconName = regexp.MustCompile(`^[a-z0-9-]{1,50}$`)

// LongestLabel is the most characters in the name of a device type, owner or room.
const LongestLabel = 200

// ValidIcon tells whether an icon can have this name. It needn't exist.
func ValidIcon(name string) bool { return iconName.MatchString(name) }

// Load reads the settings from the environment. Its error lists everything that is wrong, one problem to a line, and never
// holds the value of a secret.
func Load() (Config, error) {
	return load(os.LookupEnv)
}

// ListenAddress reads only HOST and PORT, for the health check, which needs nothing else.
func ListenAddress() (string, error) {
	r := reader{lookup: os.LookupEnv}
	return r.listen(), errors.Join(r.problems...)
}

func load(lookup func(string) (string, bool)) (Config, error) {
	r := &reader{lookup: lookup}
	c := Config{
		Database:                r.database(),
		Listen:                  r.listen(),
		Location:                r.location(),
		LogLevel:                r.logLevel(),
		Interfaces:              r.interfaces(),
		Scans:                   r.scans(),
		ScanInterval:            r.schedule("SCAN_INTERVAL", "5m"),
		OfflineAfterMissedScans: r.number("OFFLINE_AFTER_MISSED_SCANS", 3, 1000),
		PresenceRetentionDays:   r.number("DEVICE_UPTIME_RETENTION_DAYS", 365, 36_500),
		DeviceTypes:             r.deviceTypes(),
		Owners:                  r.labels("OWNERS", r.list("OWNERS", "")),
		Rooms:                   r.labels("ROOMS", r.list("ROOMS", "")),
		Notifications:           r.notifications(),
		Inventory:               r.inventory(),
		OIDC:                    r.oidc(),
		Password:                r.password(),
		SessionLength:           r.length("SESSION_LENGTH", "7d"),
		AppURL:                  strings.TrimRight(r.webAddress("APP_URL"), "/"),
		MDNSNames:               r.boolean("ENABLE_MDNS_SCAN_FOR_DEVICE_NAMES"),
		NamesAtOnce:             r.number("MDNS_SCAN_DEVICES_AT_ONCE", 8, 256),
		MCP:                     r.boolean("MCP_ENABLED"),
		UpdateCheck:             r.boolean("APP_UPDATE_CHECK_ENABLED"),
		Title:                   r.text("APP_TITLE", "LANCensus"),
		Logo:                    r.image("APP_LOGO"),
		Favicon:                 r.image("APP_FAVICON"),
	}
	if c.OIDC.Enabled && r.text("APP_URL", "") == "" {
		r.problemf("APP_URL", "is required when OIDC_ENABLED is true")
	}
	if address, err := url.Parse(c.AppURL); c.OIDC.Enabled && err == nil && address.Scheme == "http" { // address refuses all but http and https
		r.problemf("APP_URL", "must start with https:// when OIDC_ENABLED is true: over http, others could read the sign-in cookie")
	}
	if c.MCP && !c.OIDC.Enabled && !c.Password.Enabled {
		r.problemf("MCP_ENABLED", "needs a way to sign in, as its API keys only exist with one: set OIDC_ENABLED or PASSWORD_AUTH_ENABLED to true")
	}
	if len(r.problems) > 0 {
		return Config{}, errors.Join(r.problems...)
	}
	return c, nil
}

// reader collects problems instead of stopping at the first, so that they can all be fixed at once.
type reader struct {
	lookup   func(string) (string, bool)
	problems []error
}

func (r *reader) problemf(name, format string, args ...any) {
	r.problems = append(r.problems, fmt.Errorf("%s "+format, append([]any{name}, args...)...))
}

// text returns a setting without surrounding space. An empty one counts as not set, as Compose files often pass those.
func (r *reader) text(name, fallback string) string {
	value, _ := r.lookup(name)
	return cmp.Or(strings.TrimSpace(value), fallback)
}

// secret returns a setting that can also come from the file named by its _FILE variant.
func (r *reader) secret(name string) string {
	value, path := r.text(name, ""), r.text(name+"_FILE", "")
	if path == "" {
		return value
	}
	if value != "" {
		r.problemf(name, "and %s_FILE are both set: use one", name)
		return ""
	}
	content, err := os.ReadFile(path) // #nosec G304 G703 -- the path is the administrator's own setting
	if err != nil {
		r.problemf(name+"_FILE", "can't be read: %v", err)
		return ""
	}
	if value = strings.TrimSpace(string(content)); value == "" {
		r.problemf(name+"_FILE", "names an empty file: %s", path)
	}
	return value
}

// number returns a whole number from 1 to highest.
func (r *reader) number(name string, fallback, highest int) int {
	value := r.text(name, strconv.Itoa(fallback))
	number, err := strconv.Atoi(value)
	if err != nil || number < 1 || number > highest {
		r.problemf(name, "must be a whole number from 1 to %d, not %q", highest, value)
		return fallback
	}
	return number
}

// length reads a time such as 30m, 12h or 7d.
func (r *reader) length(name, fallback string) time.Duration {
	length, ok := schedule.Length(r.text(name, fallback))
	if !ok || length < shortestSession || length > longestSession {
		r.problemf(name, "must be a time from 5m to 365d, such as 30m, 12h or 7d")
	}
	return length
}

func (r *reader) schedule(name, fallback string) schedule.Schedule {
	value := r.text(name, fallback)
	parsed, err := schedule.Parse(value)
	if err != nil {
		r.problemf(name, "%w, not %q", err, value)
	}
	return parsed
}

func (r *reader) boolean(name string) bool {
	switch value := strings.ToLower(r.text(name, "false")); value {
	case "true":
		return true
	case "false":
		return false
	default:
		r.problemf(name, "must be true or false, not %q", value)
		return false
	}
}

// list splits a setting at its commas.
func (r *reader) list(name, fallback string) []string {
	items := []string{}
	for item := range strings.SplitSeq(r.text(name, fallback), ",") {
		if item = strings.TrimSpace(item); item != "" {
			items = append(items, item)
		}
	}
	return items
}

func (r *reader) unique(name string, items []string) []string {
	seen := map[string]bool{}
	for _, item := range items {
		if seen[item] {
			r.problemf(name, "lists %q twice", item)
		}
		seen[item] = true
	}
	return items
}

// labels refuses names that a restore would refuse too, as a backup has to work.
func (r *reader) labels(name string, items []string) []string {
	for _, item := range items {
		if !utf8.ValidString(item) {
			r.problemf(name, "holds %q, which isn't valid UTF-8", item)
		}
		if utf8.RuneCountInString(item) > LongestLabel {
			r.problemf(name, "holds a name longer than %d characters: %s", LongestLabel, item)
		}
	}
	return r.unique(name, items)
}

// address checks a web address. It is never repeated in the problem, as it can hold a password.
func (r *reader) address(name, value string) string {
	if value == "" {
		return ""
	}
	if !ValidAddress(value) {
		r.problemf(name, "must be a full address starting with http:// or https://")
		return ""
	}
	return value
}

// webAddress returns a setting that is a web address, and no secret.
func (r *reader) webAddress(name string) string { return r.address(name, r.text(name, "")) }

func (r *reader) image(name string) *Image {
	path := r.text(name, "")
	if path == "" {
		return nil
	}
	kind := imageTypes[strings.ToLower(filepath.Ext(path))]
	info, err := os.Stat(path)
	switch {
	case err != nil:
		r.problemf(name, "must name a mounted file: %v", err)
	case !info.Mode().IsRegular():
		r.problemf(name, "must name a file, and %s isn't one", path)
	case kind == "":
		r.problemf(name, "must name a .svg, .png, .webp, .jpg, .gif or .ico file, not %s", path)
	case info.Size() > largestImage:
		r.problemf(name, "names a file larger than 1 MB: %s", path)
	default:
		content, err := os.ReadFile(path) // #nosec G304 G703 -- the path is the administrator's own setting
		if err != nil {
			r.problemf(name, "can't be read: %v", err)
			return nil
		}
		return &Image{Type: kind, Content: content}
	}
	return nil
}

func (r *reader) database() *pgxpool.Config {
	before := len(r.problems)
	host := r.text("DB_HOST", "127.0.0.1")
	if _, err := netip.ParseAddr(host); err != nil && strings.ContainsAny(host, "/:@,?#%[] \t\n") {
		r.problemf("DB_HOST", "must be a host name or an IP address alone, without a port, not %q", host)
	}
	port := r.number("DB_PORT", 5432, 65_535)
	name, user := r.text("DB_NAME", "lancensus"), r.text("DB_USER", "lancensus")
	mode := r.text("DB_SSL_MODE", "disable")
	if !slices.Contains(sslModes, mode) {
		r.problemf("DB_SSL_MODE", "must be one of %s, not %q", strings.Join(sslModes, ", "), mode)
	}
	beforePassword := len(r.problems)
	password := r.secret("DB_PASSWORD")
	if password == "" && len(r.problems) == beforePassword {
		r.problemf("DB_PASSWORD", "is required")
	}
	if len(r.problems) > before {
		return nil
	}
	// As a URL, so that every special character is escaped
	address := url.URL{
		Scheme: "postgres", User: url.UserPassword(user, password), Host: net.JoinHostPort(host, strconv.Itoa(port)), Path: "/" + name,
		RawQuery: url.Values{"sslmode": {mode}}.Encode(),
	}
	parsed, err := pgxpool.ParseConfig(address.String())
	if err != nil {
		// Not the error itself, which repeats parts of the address
		r.problemf("DB_HOST", "and the other DB_ settings don't make a valid PostgreSQL address")
		return nil
	}
	parsed.MaxConns = databaseConnections
	// PostgreSQL otherwise keeps one plan for a query about one device and about all of them, and the list of devices then reads the
	// whole history. Planning each time costs far less
	parsed.ConnConfig.RuntimeParams["plan_cache_mode"] = "force_custom_plan"
	return parsed
}

func (r *reader) listen() string {
	host := r.text("HOST", "0.0.0.0")
	if _, err := netip.ParseAddr(host); err != nil {
		r.problemf("HOST", "must be an IP address, not %q", host)
	}
	return net.JoinHostPort(host, strconv.Itoa(r.number("PORT", 8282, 65_535)))
}

func (r *reader) location() *time.Location {
	name := r.text("TZ", "UTC")
	location, err := time.LoadLocation(name)
	if err != nil {
		r.problemf("TZ", "must be a time zone such as Europe/London, not %q", name)
		return time.UTC
	}
	return location
}

func (r *reader) logLevel() slog.Level {
	levels := map[string]slog.Level{"debug": slog.LevelDebug, "info": slog.LevelInfo, "warn": slog.LevelWarn, "error": slog.LevelError}
	value := r.text("LOG_LEVEL", "info")
	level, ok := levels[strings.ToLower(value)]
	if !ok {
		r.problemf("LOG_LEVEL", "must be DEBUG, INFO, WARN or ERROR, not %q", value)
	}
	return level
}

func validInterface(name string) bool {
	return name != "" && len(name) <= maxInterfaceName && name != "." && name != ".." && !strings.ContainsAny(name, "/: \t\n")
}

func (r *reader) interfaces() []string {
	names := strings.Fields(r.text("NETWORK_INTERFACES_TO_SCAN", ""))
	for _, name := range names {
		if !validInterface(name) {
			r.problemf("NETWORK_INTERFACES_TO_SCAN", "holds %q, which can't be an interface name. Separate names with spaces", name)
		}
	}
	return r.unique("NETWORK_INTERFACES_TO_SCAN", names)
}

func (r *reader) scans() []Scan {
	scans := []Scan{}
	for _, item := range r.unique("ADDITIONAL_SUBNETS_TO_SCAN", r.list("ADDITIONAL_SUBNETS_TO_SCAN", "")) {
		name, subnet, _ := strings.Cut(item, ":")
		prefix, err := netip.ParsePrefix(subnet)
		switch {
		case !validInterface(name) || err != nil || !prefix.Addr().Is4():
			r.problemf("ADDITIONAL_SUBNETS_TO_SCAN", "holds %q, which must look like eth0:192.168.5.0/24", item)
		case prefix != prefix.Masked():
			r.problemf("ADDITIONAL_SUBNETS_TO_SCAN", "holds %q: did you mean %s:%s?", item, name, prefix.Masked())
		case prefix.Bits() < largestSubnetBits:
			r.problemf("ADDITIONAL_SUBNETS_TO_SCAN", "holds %q, which is too large to scan: the largest is a /%d", item, largestSubnetBits)
		default:
			scans = append(scans, Scan{Interface: name, Subnet: prefix})
		}
	}
	return scans
}

func (r *reader) deviceTypes() []DeviceType {
	deviceTypes, names := []DeviceType{}, []string{}
	for _, item := range r.list("DEVICE_TYPES", defaultDeviceTypes) {
		name, icon, found := strings.Cut(item, ":")
		name, icon = strings.TrimSpace(name), strings.TrimSpace(icon)
		if name == "" || !found || !ValidIcon(icon) {
			r.problemf("DEVICE_TYPES", "holds %q, which must be a name and an icon, such as Phone:smartphone", item)
			continue
		}
		deviceTypes, names = append(deviceTypes, DeviceType{Name: name, Icon: icon}), append(names, name)
	}
	r.labels("DEVICE_TYPES", names)
	return deviceTypes
}

func (r *reader) inventory() Inventory {
	before := len(r.problems)
	i := Inventory{
		Tool: strings.ToLower(r.text("INVENTORY_TOOL", "")), Key: r.secret("INVENTORY_API_KEY"),
		URL: strings.TrimRight(r.webAddress("INVENTORY_URL"), "/"),
	}
	if address, err := url.Parse(i.URL); err == nil && (address.User != nil || address.RawQuery != "" || address.Fragment != "") {
		r.problemf("INVENTORY_URL", "must be an address alone, as everybody who may see the devices sees it")
	}
	if none := i.Tool == ""; len(r.problems) == before && ((i.URL == "") != none || (i.Key == "") != none) {
		r.problemf("INVENTORY_TOOL", "and INVENTORY_URL and INVENTORY_API_KEY need each other: set all of them, or none")
	}
	return i
}

func (r *reader) password() Password {
	p := Password{
		Enabled: r.boolean("PASSWORD_AUTH_ENABLED"), Username: r.text("ADMIN_USERNAME", ""), Password: r.secret("ADMIN_PASSWORD"),
	}
	if !p.Enabled {
		return p
	}
	if p.Username == "" {
		r.problemf("ADMIN_USERNAME", "is required when PASSWORD_AUTH_ENABLED is true")
	}
	if len([]rune(p.Password)) < shortestPassword {
		r.problemf("ADMIN_PASSWORD", "must have at least %d characters when PASSWORD_AUTH_ENABLED is true", shortestPassword)
	}
	return p
}

func (r *reader) oidc() OIDC {
	o := OIDC{
		Enabled:      r.boolean("OIDC_ENABLED"),
		IssuerURL:    r.webAddress("OIDC_ISSUER_URL"),
		ClientID:     r.text("OIDC_CLIENT_ID", ""),
		ClientSecret: r.secret("OIDC_CLIENT_SECRET"),
		UserGroup:    r.text("OIDC_USER_GROUP", ""),
		AdminGroup:   r.text("OIDC_ADMIN_GROUP", ""),
		Scopes:       r.list("OIDC_SCOPES", "email,groups,profile"),
		GroupsClaim:  r.text("OIDC_GROUPS_CLAIM", "groups"),
		ProviderName: r.text("OIDC_PROVIDER_NAME", ""),
		LogoutURL:    r.webAddress("OIDC_LOGOUT_URL"),
	}
	if !slices.Contains(o.Scopes, "openid") {
		o.Scopes = append([]string{"openid"}, o.Scopes...)
	}
	if !o.Enabled {
		return o
	}
	for _, name := range []string{"OIDC_ISSUER_URL", "OIDC_CLIENT_ID", "OIDC_ADMIN_GROUP"} {
		if r.text(name, "") == "" {
			r.problemf(name, "is required when OIDC_ENABLED is true")
		}
	}
	if r.text("OIDC_CLIENT_SECRET", "") == "" && r.text("OIDC_CLIENT_SECRET_FILE", "") == "" {
		r.problemf("OIDC_CLIENT_SECRET", "is required when OIDC_ENABLED is true")
	}
	if issuer, err := url.Parse(o.IssuerURL); err == nil && issuer.Scheme == "http" { // address refuses all but http and https
		r.problemf("OIDC_ISSUER_URL", "must start with https://: over http, others could change the provider's answers, and sign in as anybody")
	}
	return o
}
