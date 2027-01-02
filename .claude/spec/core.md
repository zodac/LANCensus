# Core

## Principles

Decided.

- **Minimal.** Anything that doesn't serve the purpose in `CLAUDE.md` needs a reason to be there, and so does every dependency.
- **Environment variables configure a clean install, and administrators change settings in the app** (Decided). What the app can change is stored in
  the database: its variables only fill a new instance, and what was saved in the app wins from then on, also after a redeployment. So far these are
  the notifications and the scan interval. Device types, owners and rooms are data, not settings, and work the same way. The other settings are only
  variables, and there is no config file.
- **Go and PostgreSQL.** No other database, no cache, no metrics export.
- **One container**, on the host's network, beside a PostgreSQL container.
- **Works with no internet access.** No CDN, remote fonts or remote icons. Only the [update check](notifications.md#update-check), which is off, needs
  it. The [inventory](inventory.md) is on the local network, and off too.

| Limit | Value |
| ----- | ----- |
| Program | 20 MB |
| Image, unpacked | 25 MB |
| Third-party Go modules | 20 |

The gate enforces these. They are guidelines: raise one when a feature is worth it.

**Left out:** agents on other networks, VLAN tags, `nmap`, IPv6 discovery (for now), Home Assistant packaging, merge suggestions, bulk edit,
importing from WatchYourLAN, CSV files, IP history, API keys beyond the two, Linux packages, 32-bit builds, selectable themes, translations, a topology
map, a list of the notifications sent, archived devices, writing to an inventory, several inventories at once, pointing out
two devices that use one IP, which is up to the DHCP server, and deleting old devices by itself, as the goal is a full census.

### Future options

Not planned: don't build them without asking.

- **IPv6 discovery.** A `/64` is too large to ask each address. Ping `ff02::1` once, match the answers by MAC, then confirm each known address with a
  Neighbour Solicitation, and perhaps listen for the devices that ignore the ping, as Windows normally does. It could be one more scan target, such
  as `eth0` with `fe80::/64`, with a fixed limit on false answers, and at first store only the link-local address. It would mostly add addresses to
  known devices. So first compare it with ARP on the owner's network with a script, such as `scripts/lan_names.py`, and build it only if it finds
  devices or answers that ARP misses.
- **Latency and packet loss.** Ping the known address of a device a few times per scan. Chosen for each device, as a phone's power saving makes it
  look bad. Most of the work is to store and chart the results.
- **AdGuard Home.** The owner means to add this eventually. A device's page would show its DNS queries, how many were blocked and its top domains.
  Like the [inventory](inventory.md): optional, on the local network, and read only. Proposed: only administrators see it, and nothing is
  stored, as it is browsing history. Domains are untrusted text. First check in its `openapi/openapi.yaml` what it can answer for one client, and how
  that matches a device with several addresses.

ICMP pings to find IPv4 devices or tell whether they are online add nothing to ARP: a ping needs ARP first, and many devices drop it.

## Technology

| Part | Choice |
| ---- | ------ |
| Web server | `net/http` |
| Database | `jackc/pgx/v5` with plain SQL. Numbered migrations embedded in the program and run at startup. Built with the tag `nopgxregisterdefaulttypes`, which saves 1.4 MB (Decided): so never use `QueryExecModeExec` or `QueryExecModeSimpleProtocol`, which need what it leaves out |
| Sign-in | `coreos/go-oidc` and `golang.org/x/oauth2`. Sign-ins at the same time share one request for the provider's configuration, with `golang.org/x/sync`, which `pgx` needs anyway |
| MCP | `modelcontextprotocol/go-sdk`, the official one, for the [MCP server](api-security.md#mcp-server). It adds about 2 MB, also when that is off. Writing the protocol by hand would take less, but it still changes too often |
| Cron schedules | `robfig/cron/v3`, only to read them and find the next time. It has no dependencies |
| Logging | `log/slog` |
| Unicode | `golang.org/x/text`, only to join letters with their accents. `pgx` needs it anyway |
| Scanner | ARP over a raw `AF_PACKET` socket. Written from the protocol, not from `arp-scan`'s code, which is GPL |
| Frontend | SolidJS 1.9 and TypeScript 6 (see [Held back](#held-back)) and Vite, built in the Dockerfile and embedded in the program, with scripts and styles compressed. The build output is never committed |
| Styling | Plain CSS of our own, in `frontend/src/styles/`, which the build joins into one small file (see [Interface](interface.md)) |
| API page | [Swagger UI](https://github.com/swagger-api/swagger-ui), from its `swagger-ui-dist` package: about 0.5 MB compressed, and only the [API page](interface.md#api-page) loads it. It is by far the largest part of the interface, and worth it (Decided) |
| Icons | [Lucide](https://lucide.dev/icons), from its `lucide-static` package: all of them, about 1 MB with their search words, or 0.2 MB as they are kept, compressed. Built in, as the app works with no internet access. The server hands out one at a time from `/icons/`, so a browser fetches only those it draws. The search words load with the device type form. GitHub's logo, which Lucide lacks, is from Simple Icons (CC0) |

Go lives in `backend/` (module `github.com/zodac/LANCensus`, program `lancensus`), the UI in `frontend/`.

### Held back

As of December 2026:

- **SolidJS 2** waits until it is more stable (Decided). It needs another Vite plugin: `@solidjs/vite-plugin`
  replaces `vite-plugin-solid`, whose stable versions only support SolidJS 1. `@solidjs/web` is new too, and `eslint-plugin-solid` has a `v2`
  configuration. The plugin's compiler, `@solidjs/compiler`, has no native build for Alpine (musl), which the Dockerfile builds the interface on. There
  it falls back to WebAssembly, with a warning that this is experimental. If that is still so, use a Debian image for that stage. A value that was
  just set reads as the old one until the next update, which no compiler error shows, so check the code for it.
- **TypeScript 7** waits until `typescript-eslint` accepts it as its `typescript`. The code already passes its type check. Installing both versions
  isn't worth it.

## Regressions to guard against

Each needs a test.

| Behaviour | Covered by |
| --------- | ---------- |
| A failed scan marked every device offline | Scanning 4 |
| A rescan started a second loop beside the first, sharing state without locks | Scanning 1 |
| Editing and deleting were unauthenticated `GET`s | Security 1 and 8 |
| Scan options went to a command run as root, and could write files | Security 10 |
| The API returned the notification address, password included, to anybody | Security 3 |
| Settings saved in the UI were overridden by the environment at restart | Principles |
| `port: 8840` without quotes crashed the app | Settings |
| MACs that differed only in case made two devices | Data model |
| A `/` in a name cut it short | Devices, Edit |
| With PostgreSQL unreachable, it silently used an empty SQLite database | Settings, `DB_HOST` |
