<!-- The banner is made by .github/scripts/generate_banner.sh. Its address is a full one, for Docker Hub -->
<!-- markdownlint-disable MD013 MD033 MD041 -->
<h1 align="center">
  <img src="https://raw.githubusercontent.com/zodac/LANCensus/main/assets/banner.svg" alt="LANCensus" width="400">
</h1>
<!-- markdownlint-enable MD013 MD033 MD041 -->

A small self-hosted device inventory for a home network. It scans your network, remembers every device it finds, and shows what is online.

<!-- The images come from the `readme-assets` release, which .github/workflows/readme-assets.yml refreshes after every release -->
<!-- markdownlint-disable MD013 MD033 -->
<p align="center">
  <picture>
    <source media="(prefers-color-scheme: light)" srcset="https://github.com/zodac/LANCensus/releases/download/readme-assets/devices-light.png">
    <img src="https://github.com/zodac/LANCensus/releases/download/readme-assets/devices-dark.png" alt="The list of devices, with their owner, room, IP address, vendor and status" width="800">
  </picture>
</p>
<!-- markdownlint-enable MD013 MD033 -->

- **Finds everything** on your subnets by ARP, also devices that ignore a ping, and tells you about new ones through
  [Apprise](https://github.com/caronc/apprise-api)
- **Names, categories, owners, rooms and notes** for each device, with search and filters
- **One laptop is one device:** merge its Wi-Fi and Ethernet, and split them again
- **Uptime** over 24 hours and 7, 30 and 90 days, that doesn't count a stopped scanner against a device
- **Notifications** about new, deleted, offline and returning devices, and failing scans, also as Discord embeds
- **Wake-on-LAN and a port scan** from a device's page
- **Sign-in** with a password or your own OpenID Connect provider, with viewers and administrators
- **An API,** which administrators can read about and try out inside the app
- **Small and private:** one container of about 20 MB beside PostgreSQL. It needs no internet access and works on a phone

<details>
<summary>More screenshots</summary>

<!-- markdownlint-disable MD013 MD033 -->
<p align="center">
  <picture>
    <source media="(prefers-color-scheme: light)" srcset="https://github.com/zodac/LANCensus/releases/download/readme-assets/device-light.png">
    <img src="https://github.com/zodac/LANCensus/releases/download/readme-assets/device-dark.png" alt="A device's page, with its uptime, addresses and notes" width="800">
  </picture>
</p>
<p align="center">
  <img src="https://github.com/zodac/LANCensus/releases/download/readme-assets/devices-phone.png" alt="The list of devices on a phone" width="260">
  <img src="https://github.com/zodac/LANCensus/releases/download/readme-assets/device-phone.png" alt="A device's page on a phone" width="260">
</p>
<!-- markdownlint-enable MD013 MD033 -->

</details>

## Quick start

You need a Linux machine on the network, `amd64` or `arm64`, with Docker. Docker Desktop on Windows or macOS can't scan, as its containers aren't on
your network. LANCensus finds devices by IPv4 only, and only on networks that this machine is connected to.

```sh
mkdir lancensus && cd lancensus
curl -o docker-compose.yml https://raw.githubusercontent.com/zodac/LANCensus/main/doc/docker-compose-example.yml
echo "POSTGRES_PASSWORD=$(openssl rand -hex 16)" > .env
docker compose up -d
```

Then open port 8282 of that machine, such as <http://192.168.1.5:8282>. The first scan takes a few seconds.

**Anybody who can reach that port can change everything** until you set up [sign-in](#sign-in). Behind a reverse proxy on the same machine, set `HOST`
to `127.0.0.1`.

To update, run `docker compose pull` and then `docker compose up -d`.

## Settings

Settings are environment variables in `docker-compose.yml`, which starts as a copy of
[doc/docker-compose-example.yml](doc/docker-compose-example.yml). The defaults below count where that file sets nothing.

The scan interval, the notifications and the labels can be changed in the app too: their variables only fill a new instance, and what you save in the
app is kept when you update or redeploy. LANCensus checks the settings when it starts, and its log lists everything that is wrong. Each one marked †
can come from a file instead, such as a Docker secret: add `_FILE` to its name, and give the path.

| Variable                                                      | Purpose                                                                                          | Default                     |
|---------------------------------------------------------------|--------------------------------------------------------------------------------------------------|-----------------------------|
| `DB_HOST`, `DB_PORT`                                          | Where PostgreSQL is: a host name or IP address, and its port                                     | `127.0.0.1`, `5432`         |
| `DB_NAME`, `DB_USER`                                          | The database, and the user that owns it                                                          | `lancensus` for both        |
| `DB_PASSWORD` †                                               | That user's password                                                                             | Required                    |
| `DB_SSL_MODE`                                                 | `disable`, `allow`, `prefer`, `require`, `verify-ca` or `verify-full`, as in PostgreSQL          | `disable`                   |
| `HOST`, `PORT`                                                | Where to listen. `HOST` is an IP address                                                         | `0.0.0.0`, `8282`           |
| `TZ`                                                          | Time zone, such as `Europe/London`                                                               | `UTC`                       |
| `LOG_LEVEL`                                                   | `debug`, `info`, `warn` or `error`                                                               | `info`                      |
| `IFACES`                                                      | Network interfaces to scan, separated by spaces                                                  | The default route's         |
| `SCANS`                                                       | More subnets to scan, separated by commas, such as `eth0:192.168.5.0/24`. The largest is a `/16` | None                        |
| `SCAN_INTERVAL`                                               | How often to scan. See [Scan interval](#scan-interval)                                           | `5m`                        |
| `OFFLINE_AFTER_MISSED_SCANS`                                  | How many scans in a row a device may miss before it is offline                                   | `3`                         |
| `PRESENCE_RETENTION_DAYS`                                     | How long to keep uptime data                                                                     | `365`                       |
| `CATEGORIES`                                                  | Categories that a new instance starts with. See [Labels](#labels)                                | A short list                |
| `OWNERS`                                                      | Owners that a new instance starts with, separated by commas. See [Labels](#labels)               | None                        |
| `ROOMS`                                                       | Rooms that a new instance starts with, separated by commas. See [Labels](#labels)                | None                        |
| `APPRISE_URL` †                                               | Where to send notifications, such as `http://127.0.0.1:8000/notify/lancensus`                    | None: off                   |
| `APPRISE_TAG`                                                 | Which of Apprise's services to use                                                               | Those without a tag         |
| `NOTIFY_EVENTS`                                               | What to notify about. See [Notifications](#notifications)                                        | All but `ip-changed`        |
| `NOTIFY_OFFLINE_HOURS`                                        | Hours a device that isn't new is offline before a notification                                   | `24`                        |
| `APP_URL`                                                     | How your browser reaches LANCensus, such as `https://lancensus.example.com`                      | Required for OpenID Connect |
| `APP_TITLE`                                                   | A name of your own for the app                                                                   | `LANCensus`                 |
| `APP_UPDATE_CHECK_ENABLED`                                    | Check for a newer version at startup. See [Updates](#updates)                                    | `false`                     |
| `APP_LOGO`, `APP_FAVICON`                                     | See [Your own logo](#your-own-logo)                                                              | Built in                    |
| `SESSION_LENGTH`                                              | How long a login lasts, from `5m` to `365d`                                                      | `7d`                        |
| `PASSWORD_AUTH_ENABLED`, `ADMIN_USERNAME`, `ADMIN_PASSWORD` † | See [With a password](#with-a-password)                                                          | Off                         |
| `OIDC_ENABLED` and the other `OIDC_` settings                 | See [With OpenID Connect](#with-openid-connect). `OIDC_CLIENT_SECRET` †                          | Off                         |

LANCensus is on the host's network, so it reaches other containers at `127.0.0.1` and a port that they publish, and never by their name.

### Scan interval

Change it under **Settings > Scanning**, which needs no restart. `SCAN_INTERVAL` sets it for a new instance. **It only counts at the first
start.** It takes one of these:

- **A length of time** from `1s` to `24h`, such as `30s`, `2m` or `1h`. LANCensus waits this long after each scan before the next.
- **A cron schedule**, such as `@hourly`, `@daily` or `*/15 * * * *`, in the time zone of `TZ`. In a Compose file it needs quotes:
  `SCAN_INTERVAL: "@hourly"`. A time that comes during a scan is skipped.

It also scans when it starts, and when you ask it to. The interval decides how soon a device shows as offline: with `@hourly` and the default
`OFFLINE_AFTER_MISSED_SCANS`, that takes two to three hours.

### Updates

`APP_UPDATE_CHECK_ENABLED: "true"` makes LANCensus ask GitHub once, each time it starts, whether there is a newer version. If so, the log says so and
administrators see an arrow beside the version in the sidebar, which leads to the new release. It is off by default, as GitHub then learns your IP
address and that you run LANCensus. Nothing else is sent, and nothing is updated by itself.

### Your own logo

`APP_LOGO` and `APP_FAVICON` name an image that you mount into the container: SVG, PNG, WebP, JPEG, GIF or ICO, up to 1 MB. Without a favicon the logo
is used for both. The container runs as user 10001, which must be able to read the file.

```yaml
    volumes:
      - ./logo.svg:/logo.svg:ro
    environment:
      APP_LOGO: /logo.svg
```

## Sign-in

There are two ways to log in, and you can enable either or both. Both are off in the example Compose file. A login lasts 7 days,
unless `SESSION_LENGTH` says otherwise.

**With neither, everybody who can reach LANCensus can change everything.** It then answers only at an IP address, a local name such as `nas` or
`nas.lan`, and `APP_URL`, so set that if you use a domain of your own.

### With a password

This gives one administrator. Set `PASSWORD_AUTH_ENABLED: "true"` and `ADMIN_USERNAME` in `docker-compose.yml`, and the password in `.env`, with at
least 12 characters. The single quotes keep a `$` as it is:

```sh
ADMIN_PASSWORD='a long password'
```

Beside OpenID Connect, this is also the way in when the provider is down. If the reverse proxy is down too, open LANCensus at the machine's own
address, such as `http://192.168.1.5:8282`. With `HOST: 127.0.0.1` that works only on the machine itself.

### With OpenID Connect

Any provider works that sends the groups somebody is in, such as Authelia, Authentik or Keycloak. Register LANCensus there as a confidential client,
with `https://YOUR_ADDRESS/auth/callback` as its redirect address. Both `APP_URL` and the provider's own address must be `https`, even on the same
machine. LANCensus itself serves only `http`, so put a reverse proxy that has a certificate in front of it. Then set
`OIDC_ENABLED: "true"`, `APP_URL` and the other `OIDC_` settings in `docker-compose.yml`, and the client's secret in `.env`:

```sh
OIDC_CLIENT_SECRET='a-long-secret'
```

| Variable                               | Purpose                                                                                  | Default                |
|----------------------------------------|------------------------------------------------------------------------------------------|------------------------|
| `OIDC_ISSUER_URL`                      | The provider's address, exactly as it writes it, with or without a slash at the end      | Required               |
| `OIDC_CLIENT_ID`, `OIDC_CLIENT_SECRET` | The client that you registered there                                                     | Required               |
| `OIDC_ADMIN_GROUP`                     | Who may do everything                                                                    | Required               |
| `OIDC_USER_GROUP`                      | Who may only look                                                                        | Nobody                 |
| `OIDC_PROVIDER_NAME`                   | The name on the login button                                                             | `OpenID Connect`       |
| `OIDC_LOGOUT_URL`                      | Where logging out leads, to log out of the provider too                                  | The login page         |
| `OIDC_SCOPES`                          | What to ask the provider for. `openid` is always added                                   | `email,groups,profile` |
| `OIDC_GROUPS_CLAIM`                    | What the provider calls the groups                                                       | `groups`               |

Members of `OIDC_ADMIN_GROUP` may do everything, and those of `OIDC_USER_GROUP` may only look at the devices. Somebody in neither can't get in. A
change of groups counts from the next login. If this is the only way to log in, LANCensus goes straight to the provider.

| If the provider                                 | Set                                                                                      |
|-------------------------------------------------|------------------------------------------------------------------------------------------|
| refuses a scope it doesn't know, often `groups` | `OIDC_SCOPES`, such as `email,profile`                                                   |
| sends the groups under another name             | `OIDC_GROUPS_CLAIM`, such as `roles`, or `realm_access.roles` for Keycloak's realm roles |

For Authelia, this is the client in its `configuration.yml`. Its secret is the hash that
`authelia crypto hash generate pbkdf2 --variant sha512 --password a-long-secret` prints:

```yaml
identity_providers:
  oidc:
    clients:
      - client_id: lancensus
        client_name: LANCensus
        client_secret: '$pbkdf2-sha512$...'
        authorization_policy: two_factor
        require_pkce: true
        pkce_challenge_method: S256
        redirect_uris: [ 'https://lancensus.example.com/auth/callback' ]
        scopes: [ openid, email, groups, profile ]
        token_endpoint_auth_method: client_secret_basic
```

## Uptime

A device's page shows how much of the last 24 hours and 7, 30 and 90 days it was online. Time when LANCensus wasn't scanning counts as neither online
nor offline. `PRESENCE_RETENTION_DAYS` sets how long this is kept: 365 days, unless you change it.

## Notifications

LANCensus sends them through your own [Apprise API](https://github.com/caronc/apprise-api) server. Choose what to hear about under
**Settings > Notifications**, where you can also send a test before you save. `APPRISE_URL`, `APPRISE_TAG`, `NOTIFY_EVENTS` and
`NOTIFY_OFFLINE_HOURS` set the same things for a new instance. **They only count at the first start.** After that, only the Settings
page changes them.

`NOTIFY_EVENTS` is `none`, or some of these, separated by commas:

| Event        | Tells you that                                                                                |
|--------------|-----------------------------------------------------------------------------------------------|
| `new`        | a new device was found                                                                        |
| `deleted`    | somebody deleted a device                                                                     |
| `offline`    | a device that isn't new hasn't been seen for `NOTIFY_OFFLINE_HOURS`                           |
| `returned`   | such a device is back online                                                                  |
| `scanning`   | a network can't be scanned, or can be again                                                   |
| `ip-changed` | a listed device has a new IP address. Off by default, as it can happen often                  |

To hear nothing about one device, open it, choose **Edit** and tick **Notifications off**.

For coloured embeds in **Discord**, add `?format=markdown` to its address in Apprise's own configuration, such as
`discord://WEBHOOK_ID/WEBHOOK_TOKEN?format=markdown`. Set `APP_URL` too, and each message links to LANCensus.

## Backups

**Export** under **Settings > Backup** downloads a file with your devices, their names, notes, last IP addresses and other details, and the
categories, owners and rooms. **Import** puts it back, also on a new system that has scanned already. It holds neither the scan interval, the
notification settings nor when each device was online. To keep those too, back up the database:

```sh
docker compose exec -T lancensus-db pg_dump -U lancensus -Fc lancensus > lancensus.dump
```

This puts such a copy back, and **replaces everything** that is in the database:

```sh
docker compose stop lancensus
docker compose exec -T lancensus-db pg_restore -U lancensus -d lancensus --clean --if-exists --single-transaction < lancensus.dump
docker compose start lancensus
```

## Labels

`CATEGORIES`, `OWNERS` and `ROOMS` fill a new instance when it starts for the first time. After that they do nothing: add, change and delete categories,
owners and rooms on the **Labels** page, where each gets a colour, and a category an icon
too. A colour is one of ten presets, or any other from a colour wheel or as RGB numbers.

In `CATEGORIES`, each one is a name and an icon: `Phone:smartphone,Laptop:laptop`.

**[All the icons are listed at lucide.dev](https://lucide.dev/icons).** Use the name that is shown there, such as `washing-machine`. They are built into
LANCensus, so it needs no internet access to draw them. An icon newer than your version of LANCensus is drawn as a plain one, and the log says so.

## Troubleshooting

- **A phone shows up as a new device again and again.** It uses a private Wi-Fi address, which is a MAC address that changes. Turn that off on the phone
  for your home network, or make it a fixed one. You can merge the devices that it already made.
- **No devices, or the wrong network.** **Settings > Scanning** shows each network that is scanned, and why one fails. Name the right interface in
  `IFACES`, as `ip address` lists them. The log has the details: `docker compose logs lancensus`.
- **A port is already in use.** For 8282, change `PORT`. For PostgreSQL's 5432, change both `DB_PORT` and the first 5432 under `ports`, such as
  `127.0.0.1:5433:5432`.
- **A forgotten password.** Set another `ADMIN_PASSWORD` in `.env` and run `docker compose up -d`.
- **PostgreSQL refuses the password.** `POSTGRES_PASSWORD` only counts when the database is made. Changing it later in `.env` doesn't change the
  database's own, so put the old one back.

## Development

Docker and Git are all you need. From the repository root:

```sh
git submodule update --init
.github/scripts/lint_and_tests.sh          # everything
.github/scripts/lint_and_tests.sh go       # one step: the names are at the top of the script
.github/scripts/lint_and_tests.sh --quiet  # only the results, and the end of the log of what fails
```

To try your changes, build the image under the name that the example Compose file uses, and copy that file to the root, where git ignores it. Set the
password in `.env` as in the [quick start](#quick-start):

```sh
docker build -t zodac/lancensus .
cp --no-clobber doc/docker-compose-example.yml docker-compose.yml
docker compose up -d
```

To work on the interface with that running, and see each change at once (Node.js 26):

```sh
cd frontend
npm ci
npm run dev
```

[.claude/spec](.claude/spec) describes how everything works and why.

The screenshots above aren't in this repository, but in its `readme-assets` release. To see what a change makes of them:

```sh
.github/scripts/generate_screenshots.sh zodac/lancensus readme-assets
```

To see what a change does to the speed and memory use, compare it with the last commit. This invents a home with 250 devices and a year of history,
and takes a few minutes:

```sh
.github/scripts/benchmark.sh HEAD .
```

## Releases

A push to `main` that changes the app is released on [GitHub](https://github.com/zodac/LANCensus/releases), and as
[`zodac/lancensus`](https://hub.docker.com/r/zodac/lancensus) on Docker Hub.

To report a security problem, see [SECURITY.md](SECURITY.md).

## Credits and licence

Inspired by [WatchYourLAN](https://github.com/aceberg/WatchYourLAN) by aceberg. The icons are [Lucide](https://lucide.dev)'s, and the font is
[Chivo](https://github.com/Omnibus-Type/Chivo) by Omnibus-Type. The API page is
[Swagger UI](https://github.com/swagger-api/swagger-ui) by SmartBear.

[BSD Zero Clause](LICENSE). The software compiled into the program is listed in [THIRD_PARTY_NOTICES.txt](THIRD_PARTY_NOTICES.txt).
