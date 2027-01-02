# Settings

Startup checks all of them and stops with one clear message that lists everything wrong. Secrets, marked †, also accept a `_FILE` variant naming a
file, and setting both is an error. Unquoted numbers and booleans in a Compose file must work.

The [README](../../README.md#environment-variables) lists the variables with their purpose and default: add a new one there and in
`doc/docker-compose-example-full.yml`. `doc/docker-compose-example.yml` has only what is mandatory (Decided), and uses the
same volume, so that people can change from one to the other. The root `docker-compose.yml` is somebody's own copy, and isn't in git.
What is secret or personal (passwords, owners and rooms) comes from `.env`, whose template is `doc/.env.template` (Decided). It isn't an `env_file`,
which would give each container all of it.

This has only what the README leaves out.

| Variable | Rule or reason |
| -------- | -------------- |
| `DB_HOST`, `DB_PORT`, `DB_NAME`, `DB_USER` | The names diurnal uses. The connection is retried for a minute at startup, then the app exits with an error |
| `DB_PASSWORD` † | May hold any character |
| `DB_SSL_MODE` | Off by default, as the database is on the same machine |
| `PORT` | For the interface and the API. The app is on the host's network, so a common port like 8080 would often be taken |
| `MCP_ENABLED` | Off by default (Decided). Without a sign-in it stops startup: see [MCP server](api-security.md#mcp-server) |
| `SCAN_INTERVAL` | A wait from `1s` to `24h`, or a cron schedule. Only for a new instance |
| `ENABLE_MDNS_SCAN_FOR_DEVICE_NAMES` | Off by default (Decided). Reverse DNS is asked either way, and names that were found stay when it is turned off again |
| `MDNS_SCAN_DEVICES_AT_ONCE` | From 1 to 256. Named after the setting above (Decided), but it limits the whole lookup of a name, so reverse DNS too, even with mDNS off |
| `DEVICE_TYPES` | An unknown icon is drawn as a plain device, with a warning in the log. Each gets the next colour of the set |
| `APPRISE_URL` †, `APPRISE_TAG`, `NOTIFY_EVENTS`, `NOTIFY_OFFLINE_HOURS` | Only for a new instance. The hours go up to 8760. The events are in [Notifications](notifications.md#notifications) |
| `INVENTORY_TOOL`, `INVENTORY_URL`, `INVENTORY_API_KEY` † | All or none, and not one set for each tool (Decided). An unknown tool stops startup. [Never in the app](api-security.md#security). The address is also that of the links |
| `OIDC_ISSUER_URL`, `OIDC_CLIENT_ID`, `OIDC_CLIENT_SECRET` † | The provider's exact issuer, and the client registered there. Required with OIDC |
| `OIDC_USER_GROUP`, `OIDC_ADMIN_GROUP` | Who may view, and who may edit. The admin group is required with OIDC |
| `OIDC_GROUPS_CLAIM` | Default `groups`. Dots reach inside another claim, as in Keycloak's `realm_access.roles` |
| `OIDC_SCOPES` | Default `email,groups,profile`. `openid` is always added |
| `OIDC_PROVIDER_NAME`, `OIDC_LOGOUT_URL` | The name on the button "Log in with …", by default `OpenID Connect`; where logging out goes, by default the login page |
| `ADMIN_USERNAME`, `ADMIN_PASSWORD` † | Required with `PASSWORD_AUTH_ENABLED`. The password has at least 12 characters |
| `SESSION_LENGTH` | A number with `m`, `h` or `d` |
| `APP_URL` | For the OIDC callback and links in notifications. Without a sign-in, also the only public name that the app answers to. With OIDC it is `https` |
| `APP_UPDATE_CHECK_ENABLED` | The name diurnal uses |
| `APP_LOGO`, `APP_FAVICON` | Mounted files, read at startup, and not remote addresses |

The OIDC names match diurnal's. The app is on the host's network, so it reaches other containers at a fixed address or through `127.0.0.1` and a
published port, never by container name. Behind a reverse proxy, `HOST` is `127.0.0.1` for one outside Docker, and the gateway of a fixed internal
network for one in a container, which can't reach the machine's loopback. Other containers, and anything with a route to that network, still reach the
gateway (tested), so the README says that it doesn't replace a sign-in.
