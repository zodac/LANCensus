<!-- The banner is made by .github/scripts/generate_banner.sh -->
<!-- The introduction and the list of features are also the Docker Hub overview (.github/scripts/generate_docker_hub_overview.sh) -->
<!-- markdownlint-disable-file MD013 MD033 MD041 -->
<h1 align="center">
  <img src="https://raw.githubusercontent.com/zodac/LANCensus/main/assets/banner.svg" alt="LANCensus" width="400">
</h1>

## Table of Contents

- [Introduction](#introduction)
- [Features](#features)
    - [Device List](#device-list)
    - [Device Page](#device-page)
    - [Network Scans](#network-scans)
    - [Port Scans](#port-scans)
    - [Labels](#labels)
    - [Notifications](#notifications)
    - [Integrations](#integrations)
    - [API](#api)
    - [MCP Server](#mcp-server)
- [Quick Start](#quick-start)
    - [The Full Compose File](#the-full-compose-file)
- [Environment Variables](#environment-variables)
    - [Database](#database)
    - [Application](#application)
    - [Scanning](#scanning)
    - [Label Variables](#label-variables)
    - [Notification Variables](#notification-variables)
    - [Inventory Variables](#inventory-variables)
    - [Sign-in](#sign-in)
    - [Reverse Proxy](#reverse-proxy)
- [Performance Tuning](#performance-tuning)
    - [Recovering Disk Space](#recovering-disk-space)
- [Backups](#backups)
    - [Export and Import](#export-and-import)
    - [Database Dump](#database-dump)
- [Contributing](#contributing)
- [Credits](#credits)
- [License](#license)

## Introduction

[LANCensus](https://github.com/zodac/LANCensus) is a small, self-hosted device inventory for a home network. It scans your network for connected
devices, and stores uptime stats for each. You can name and categorise devices, and configure notifications for changes to your network.

<!-- The images come from the `readme-assets` release, which .github/workflows/readme-assets.yml refreshes after every release -->
<p align="center">
  <picture>
    <source media="(prefers-color-scheme: light)" srcset="https://github.com/zodac/LANCensus/releases/download/readme-assets/devices-light.png">
    <img src="https://github.com/zodac/LANCensus/releases/download/readme-assets/devices-dark.png" alt="The list of devices, with their owner, room, IP address, vendor and status" width="800">
  </picture>
</p>

## Features

- Finds devices on your network using `ARP`
- Ability to merge entries (such as a laptop's Wi-Fi and Ethernet) into one device
- Add labels to your devices, for device types, owners, and rooms
- Uptime stats for all devices
- Notifications sent through [Apprise](https://github.com/caronc/apprise-api) for new devices, devices going offline, and other options
- Show a device's details, photos and documents from [Homebox](https://homebox.software)
- OIDC and password authentication
- Name devices automatically, if your DNS server knows their name, or optionally by asking them using `mDNS`
- Point out devices that use a randomised MAC address, which may be a device that you already have
- An optional MCP server so your AI agents can look up your devices
- Trigger Wake-on-LAN or a port scan for a device, or scan the ports of all devices at once

### Device List

Search for devices by name, MAC address, IP address, DNS name or vendor, and filter by status, device type, owner, room or network.
Press **/** to go to the search, and **ESC** to empty it.

<p align="center">
  <img src="https://github.com/zodac/LANCensus/releases/download/readme-assets/devices-phone.png" alt="The list of devices on a phone" width="260">
  <img src="https://github.com/zodac/LANCensus/releases/download/readme-assets/device-phone.png" alt="A device's page on a phone" width="260">
</p>

### Device Page

Each device has its own page, showing details like its MAC/IP addresses, device vendor, notes, uptime, a button to wake it up, and a scan for open
ports. Click a name, vendor, label or note to change it, or the pencil beside it. Each change is saved when you click the save icon
or leave the field.

A device without a name is shown by its DNS name, such as `laptop.lan`, if your DNS server has one. You can set your own name instead too.

Many home routers don't know these names. Set `ENABLE_MDNS_SCAN_FOR_DEVICE_NAMES` to `true` to also ask the devices themselves, using `mDNS`. Many
Apple devices, TVs, printers and NAS devices answer with a name such as `iPad.local`, while a Linux machine usually needs `avahi-daemon`.

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: light)" srcset="https://github.com/zodac/LANCensus/releases/download/readme-assets/device-light.png">
    <img src="https://github.com/zodac/LANCensus/releases/download/readme-assets/device-dark.png" alt="A device's page, with its uptime, addresses, notes and network tools" width="800">
  </picture>
</p>

### Network Scans

LANCensus asks every address on your network for a reply, every 5 minutes by default (`SCAN_INTERVAL`). A device is considered 'online' as
soon as it responds. However, since some requests might be missed intermittently (due to sleeping phones, or a weak Wi-Fi signal, for example), we
only mark a device as 'offline' after it misses 3 scans in a row (`OFFLINE_AFTER_MISSED_SCANS`).

For a device, its uptime is a visualisation of how frequently the device was online. Since a scan is only one moment in time, we assume that a
device that responds stays 'online' until the next scan is due (for an hour at most). Time when LANCensus wasn't running, or failed to scan, isn't
counted.

#### Randomised MAC Addresses

Many smartphones and laptops use a randomised MAC address for privacy. The vendor of such a device isn't known, and if its address changes, the
next scan lists it as a new device. New devices with a randomised MAC address are highlighted with a violet bar. LANCensus can't tell which device it
is, so check whether it's one that you already have:

- If it is, click **Merge with…** on its page, search for the other device, and choose which entry should be the 'master'. The device you keep now
  lists all MAC addresses and merges the uptime, and the other is deleted.
- If it isn't, mark it as `Known` to remove the highlight.

### Port Scans

For each device, you may scan it for open TCP ports from its page (or scan all online devices in the **Settings** page). Port scans are not scheduled,
and must be run manually. Only one can run at a time.

A port scan continues if you close the page, and you can see its progress or stop it when you come back.

### Labels

Add, change, and delete device types, owners and rooms on the **Labels** page. Device types also have icons using Lucide,
see [Label Variables](#label-variables).

<details>
<summary>Screenshot: the Labels page</summary>

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: light)" srcset="https://github.com/zodac/LANCensus/releases/download/readme-assets/labels-light.png">
    <img src="https://github.com/zodac/LANCensus/releases/download/readme-assets/labels-dark.png" alt="The device types, owners and rooms, with their colours" width="800">
  </picture>
</p>

</details>

### Notifications

LANCensus sends notifications using [Apprise](https://github.com/caronc/apprise-api). You can choose which notification events to send under
**Settings > Notifications**.

You can also disable notifications on a device level from its own page.

For coloured embeds in **Discord**, add `?format=markdown` to its address in Apprise's own configuration, such as
`discord://WEBHOOK_ID/WEBHOOK_TOKEN?format=markdown`. If `APP_URL` is set, each message also links back to LANCensus, and
from each MAC address to its device.

<details>
<summary>Screenshot: the Settings page</summary>

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: light)" srcset="https://github.com/zodac/LANCensus/releases/download/readme-assets/settings-light.png">
    <img src="https://github.com/zodac/LANCensus/releases/download/readme-assets/settings-dark.png" alt="The settings for notifications, scanning and backups" width="800">
  </picture>
</p>

</details>

### Integrations

LANCensus works on its own, and each of these is optional:

| Service                                                                             | What it is used for                                  | Documentation                     |
|-------------------------------------------------------------------------------------|------------------------------------------------------|-----------------------------------|
| [Apprise](https://github.com/caronc/apprise-api)                                    | Send notifications to Discord, email and many others | [Notifications](#notifications)   |
| [Homebox](https://homebox.software)                                                 | Show the details, photos and documents of a device   | [Homebox](#homebox)               |
| OIDC providers, such as [Authelia](https://www.authelia.com), Authentik or Keycloak | Sign in with your existing accounts                  | [OpenID Connect](#openid-connect) |
| Reverse proxies, such as [Traefik](https://traefik.io/traefik)                      | Reach LANCensus over HTTPS, at a name of your own    | [Reverse Proxy](#reverse-proxy)   |

#### Homebox

[Homebox](https://homebox.software) is "a simple home inventory management software". You may link a device in LANCensus to an entry in Homebox, and
show:

- Fields of your choosing
- Item links
- A photo gallery
- Manuals, receipts and other documents

These replace the **Notes** panel of the device. The device list has an **Inventory** column with the name of each entry, which links to it in
Homebox.

To set it up, with Homebox (v0.27.0 or later):

1. Create an API key in your Homebox profile (please review [the risk](#the-risk-of-the-api-key) first)
2. Set the [variables](#inventory-variables) in your Compose file, and redeploy LANCensus:

   ```yaml
   INVENTORY_API_KEY: "${INVENTORY_API_KEY:-}"
   INVENTORY_TOOL: "homebox"
   INVENTORY_URL: "http://192.168.1.5:7745"  # as in your browser
   ```

3. Choose the fields and their order under **Settings > Homebox**
4. Open a device, click **Link to an item…** and search for it

LANCensus keeps a copy of each linked item. If it is more than 7 days old when somebody opens the device's page, the item is read again, or you can
click **Refresh** to force a re-sync. Please note that 'Viewers' in LANCensus can see device pages, including fields from Homebox. Documents (such as
receipts) are not shown to them, but an [API key](#api-keys) can read their names.

##### The Risk of the API Key

LANCensus only ever reads from Homebox, but Homebox has no read-only API keys yet, so the key itself can technically change and delete things.

The key is never stored in the database, included in exports, shown in the app or logged. As an environment variable, though, anybody who can run
Docker commands on the machine can see it with `docker inspect`. To avoid that, mount it as a Docker secret, and set `INVENTORY_API_KEY_FILE` instead
of `INVENTORY_API_KEY`.

#### Other Inventory Tools

Homebox is the only inventory tool that LANCensus supports so far. If you use another one, you can
[add it](CONTRIBUTING.md#adding-an-inventory-tool).

### API

The application's Swagger API is available for administrators.

<details>
<summary>Screenshot: the API page</summary>

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: light)" srcset="https://github.com/zodac/LANCensus/releases/download/readme-assets/api-light.png">
    <img src="https://github.com/zodac/LANCensus/releases/download/readme-assets/api-dark.png" alt="The API page, with the requests that it describes" width="800">
  </picture>
</p>

</details>

#### API Keys

If password or OIDC [sign-in](#sign-in) has been configured, scripts need an API key to use the API. You can generate two under **Settings > API
Keys**:

- **Viewer:** can read device info, and can download [backups](#automated-export). Cannot modify devices, start a scan, or open documents.
- **Administrator:** can do anything an administrator can, except modify API keys.

Send the key with each request:

```sh
curl -H "Authorization: Bearer YOUR_API_KEY" http://127.0.0.1:8282/api/devices
```

### MCP Server

An AI agent that supports the [Model Context Protocol](https://modelcontextprotocol.io) can answer questions about your network, such as "which
devices in the Office are offline?". It can list devices and labels, look at one device (with its uptime, open ports, and Homebox entry and photos),
scan the network, and scan ports.

The MCP server is off by default. To use it:

1. Generate a viewer [API key](#api-keys) (requires a [sign-in](#sign-in) to be enabled)
2. Set `MCP_ENABLED: "true"`, and redeploy LANCensus
3. Add the address and the key to your agent, such as for Claude Code:

   ```sh
   claude mcp add --transport http lancensus http://192.168.1.5:8282/mcp --header "Authorization: Bearer YOUR_API_KEY"
   ```

What the agent can do depends on its key:

| Action                                                  | Viewer key | Administrator key |
|---------------------------------------------------------|------------|-------------------|
| Find devices, and see their details, uptime and labels  | Yes        | Yes               |
| See the Homebox entry, and the names of its documents   | Yes        | Yes               |
| Open Homebox photos                                     | Yes        | Yes               |
| Open Homebox documents, such as receipts, of up to 5 MB | No         | Yes               |
| Scan the network                                        | No         | Yes               |
| See the progress and result of the last port scan       | Yes        | Yes               |
| Scan the ports of one device, or of all online devices  | No         | Yes               |
| Edit or delete devices, labels and settings             | No         | No                |

LANCensus tells the agent to open photos and documents only when you ask for what is in them, but can't enforce it. To have Claude Code ask you before
it opens one, add this to `.claude/settings.json` in the directory that you start it in, or to `~/.claude/settings.json` for all of them (`lancensus`
is the name that you gave the server above):

```json
{
  "permissions": {
    "ask": [
      "mcp__lancensus__open_file"
    ]
  }
}
```

Use `deny` instead of `ask` to never let it open any.

Before you turn it on:

- A device configures its own DNS name, which could hold instructions meant for the AI
    - LANCensus tells the agent not to follow them, but that is no guarantee
- The administrator key can also change everything through the [API](#api-keys), outside the MCP server. Use a **Viewer** key unless necessary
- LANCensus logs when an agent connects, but individual requests are logged at **DEBUG** log level
- An agent in the cloud, such as a connector on claude.ai, can only reach LANCensus if it is open to the internet

## Quick Start

You need a Linux machine on the network with Docker. LANCensus finds devices by IPv4 only, and only on networks that the machine running the container
is connected to.

**1. Download the [example Compose file](doc/docker-compose-example.yml), and the [template for `.env`](doc/.env.template) with a new database
password:**

```sh
mkdir lancensus && cd lancensus
curl -o docker-compose.yml https://raw.githubusercontent.com/zodac/LANCensus/main/doc/docker-compose-example.yml
curl -o .env https://raw.githubusercontent.com/zodac/LANCensus/main/doc/.env.template
sed -i "s/^POSTGRES_PASSWORD=.*/POSTGRES_PASSWORD=$(openssl rand -hex 16)/" .env
```

`.env` holds secret or personal information, and the command above will populate the DB password.

**2. Start it:**

```sh
docker compose up -d
```

**3. Open port 8282 of that machine,** such as <http://127.0.0.1:8282>. The first scan takes a few seconds.

### The Full Compose File

The example above has only what LANCensus needs to run. The [full example](doc/docker-compose-example-full.yml) also has every setting, limits on
memory and processors, a hardened setup (such as read-only containers with few privileges), and a setup for a reverse proxy.

## Environment Variables

- **†** can come from a file instead, such as a Docker secret: add `_FILE` to its name, and give the path.
- **‡** is only used on a fresh installation. After that, change it through the app UI.

### Database

| Variable        | Default     | Description                                                |
|-----------------|-------------|------------------------------------------------------------|
| `DB_HOST`       | `127.0.0.1` | Host name or IP address of PostgreSQL                      |
| `DB_NAME`       | `lancensus` | The database                                               |
| `DB_PASSWORD` † | Required    | The password of `DB_USER`                                  |
| `DB_PORT`       | `5432`      | Port that PostgreSQL listens on                            |
| `DB_SSL_MODE`   | `disable`   | PostgreSQL's `sslmode`, such as `require` or `verify-full` |
| `DB_USER`       | `lancensus` | The user that owns the database                            |

LANCensus is on the host's network, so it reaches another container at a fixed IP address, or at `127.0.0.1` and a published port, and never by its
container name. The short example Compose file publishes the database's port on `127.0.0.1`, for that machine alone. If port `5432` is
already in use, publish another, such as `127.0.0.1:5433:5432`, and set `DB_PORT` to it.

The full example publishes no port, and gives the database the address `172.16.82.10` on an internal network. If `docker compose up` says
`Pool overlaps`, or your LAN or VPN uses that subnet, change the subnet, gateway, `ipv4_address` and `DB_HOST` there.

### Application

| Variable                   | Default     | Description                                                          |
|----------------------------|-------------|----------------------------------------------------------------------|
| `APP_FAVICON`              | The logo    | Path of your own favicon in the container                            |
| `APP_LOGO`                 | Built in    | Path of [your own logo](#your-own-logo) in the container             |
| `APP_TITLE`                | `LANCensus` | A name of your own for the app                                       |
| `APP_UPDATE_CHECK_ENABLED` | `false`     | Look for a [newer version](#update-check) at startup                 |
| `APP_URL`                  |             | The address in your browser, such as `https://lancensus.example.com` |
| `HOST`                     | `0.0.0.0`   | IP address to listen on. See [Reverse Proxy](#reverse-proxy)         |
| `LOG_LEVEL`                | `INFO`      | `DEBUG`, `INFO`, `WARN` or `ERROR`                                   |
| `MCP_ENABLED`              | `false`     | Let AI agents look up devices, with the [MCP server](#mcp-server)    |
| `PORT`                     | `8282`      | Port to listen on                                                    |
| `TZ`                       | `UTC`       | Time zone, such as `Europe/London`                                   |

#### Your Own Logo

`APP_LOGO` and `APP_FAVICON` name an image that you mount into the container: SVG, PNG, WebP, JPEG, GIF or ICO, up to 1 MB. The container runs as
user `10001`, which must be able to read the file.

A phone that adds LANCensus to its home screen uses `APP_TITLE` and the favicon too. An iPhone can't show an SVG or ICO there, so use a PNG for that.

```yaml
    volumes:
      - ./logo.svg:/logo.svg:ro
    environment:
      APP_LOGO: /logo.svg
```

#### Update Check

LANCensus can check for an available update each time it starts. If so, the log says so and administrators see an arrow beside the version in the
sidebar.

It is off by default to avoid unnecessary connections, as it sends `User-Agent: lancensus-update-check` to GitHub as part of this request. No
additional information is sent, and the app is not updated by itself even with this setting enabled.

The example Compose files name a fixed version. To update, change it in the `image` line of `lancensus`, and run `docker compose up -d`.

#### Checking the Image

Each image is signed by the workflow that built it. With the [GitHub CLI](https://cli.github.com), logged in, you can check that an image comes from
this repository and wasn't replaced on Docker Hub:

```sh
gh attestation verify oci://docker.io/zodac/lancensus:latest --repo zodac/LANCensus
```

Versions prior to 1.4.1 weren't signed. The image also holds an SBOM, a list of the Go modules in it, which vulnerability scanners can read:

```sh
docker buildx imagetools inspect zodac/lancensus:latest --format '{{ json .SBOM }}'
```

### Scanning

| Variable                            | Default   | Description                                                      |
|-------------------------------------|-----------|------------------------------------------------------------------|
| `ADDITIONAL_SUBNETS_TO_SCAN`        | None      | More subnets, separated by commas, such as `eth0:192.168.5.0/24` |
| `DEVICE_UPTIME_RETENTION_DAYS`      | `365`     | How long to keep uptime data                                     |
| `ENABLE_MDNS_SCAN_FOR_DEVICE_NAMES` | `false`   | Ask devices for their [names](#device-page) using `mDNS`         |
| `MDNS_SCAN_DEVICES_AT_ONCE`         | `8`       | How many devices to look up names for at once, also using DNS    |
| `NETWORK_INTERFACES_TO_SCAN`        | Automatic | Network interfaces, separated by spaces, such as `eth0 wlan0`    |
| `OFFLINE_AFTER_MISSED_SCANS`        | `3`       | How many scans in a row a device may miss before it is offline   |
| `SCAN_INTERVAL` ‡                   | `5m`      | How often to scan: a length of time or a cron schedule           |

**Most people don't need to choose what to scan.** LANCensus scans the network that the machine uses to reach the internet, which is normally your
home network. Set `NETWORK_INTERFACES_TO_SCAN` if the machine is on several networks, or the wrong one is scanned: `ip -brief address` lists the
names. `ADDITIONAL_SUBNETS_TO_SCAN` is for additional address ranges.

`SCAN_INTERVAL` defines the interval between network scans, and can also be configured using **Settings > Scanning** in the app UI.

- **A length of time** from `1s` to `24h`, such as `30s`, `2m` or `1h`
- **A cron schedule**, such as `@hourly`, `@daily` or `*/15 * * * *`

### Label Variables

| Variable         | Default      | Description                                                  |
|------------------|--------------|--------------------------------------------------------------|
| `DEVICE_TYPES` ‡ | A short list | Names with an icon, such as `Phone:smartphone,Laptop:laptop` |
| `OWNERS` ‡       |              | Names, separated by commas                                   |
| `ROOMS` ‡        |              | Names, separated by commas                                   |

**[All the icons are listed at lucide.dev](https://lucide.dev/icons).** Use the name that is shown there, such as `washing-machine`.

<details>
<summary>Screenshot: editing a device type and its icon</summary>

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: light)" srcset="https://github.com/zodac/LANCensus/releases/download/readme-assets/device-type-light.png">
    <img src="https://github.com/zodac/LANCensus/releases/download/readme-assets/device-type-dark.png" alt="The form of a device type, with its name, icons to choose from and colours" width="460">
  </picture>
</p>

</details>

### Notification Variables

| Variable                 | Default              | Description                                                                             |
|--------------------------|----------------------|-----------------------------------------------------------------------------------------|
| `APPRISE_TAG` ‡          |                      | Which of Apprise's services to use                                                      |
| `APPRISE_URL` † ‡        |                      | Such as `http://127.0.0.1:8000/notify/lancensus`. An empty value disables notifications |
| `NOTIFY_EVENTS` ‡        | All but `ip-changed` | `none`, or some of the events below, separated by commas                                |
| `NOTIFY_OFFLINE_HOURS` ‡ | `24`                 | Hours a non-new device needs to be offline to send a notification (if enabled)          |

| Event        | Tells you that                                                                    |
|--------------|-----------------------------------------------------------------------------------|
| `new`        | a new device was found                                                            |
| `deleted`    | somebody deleted a device                                                         |
| `offline`    | a device hasn't been seen for `NOTIFY_OFFLINE_HOURS` (non-new devices only)       |
| `returned`   | a device that went offline is now online (non-new devices only)                   |
| `scanning`   | errors when performing a scan                                                     |
| `ip-changed` | a listed device has a new IP address (can happen often depending on your network) |

### Inventory Variables

Set all of them, or none.

| Variable              | Default | Description                                                                |
|-----------------------|---------|----------------------------------------------------------------------------|
| `INVENTORY_API_KEY` † |         | An API key of the tool. See [its risk](#the-risk-of-the-api-key)           |
| `INVENTORY_TOOL`      |         | Which tool it is. Only `homebox` so far, for [Homebox](#homebox)           |
| `INVENTORY_URL`       |         | The address of the tool in your browser, such as `http://192.168.1.5:7745` |

### Sign-in

There are two ways to log in, and you can enable either or both. Both are off in the example Compose files. In this default state, administrator
permissions are exposed.

| Variable                | Default | Description                                   |
|-------------------------|---------|-----------------------------------------------|
| `ADMIN_PASSWORD` †      |         | At least 12 characters                        |
| `ADMIN_USERNAME`        |         | The administrator username                    |
| `OIDC_ENABLED`          | `false` | Log in with [OpenID Connect](#openid-connect) |
| `PASSWORD_AUTH_ENABLED` | `false` | Log in with a password                        |
| `SESSION_LENGTH`        | `7d`    | How long a login lasts, from `5m` to `365d`   |

<details>
<summary>Screenshot: the login page</summary>

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: light)" srcset="https://github.com/zodac/LANCensus/releases/download/readme-assets/login-light.png">
    <img src="https://github.com/zodac/LANCensus/releases/download/readme-assets/login-dark.png" alt="The login page, with both ways to log in" width="500">
  </picture>
</p>

</details>

#### OpenID Connect

You can configure OIDC authentication against an IdP, such as Authelia, Authentik, or Keycloak:

1. Register LANCensus as a confidential client, with `https://lancensus.example.com/auth/callback` as its redirect address.
2. Set `OIDC_ENABLED: "true"`, `APP_URL`, and the settings below in `docker-compose.yml`, and `OIDC_CLIENT_SECRET` in `.env`.
3. Both `APP_URL` and the provider's own address must be `https`.

| Variable               | Default                | Description                                     |
|------------------------|------------------------|-------------------------------------------------|
| `OIDC_ADMIN_GROUP`     | Required               | Admins who may do everything                    |
| `OIDC_CLIENT_ID`       | Required               | The OIDC client ID                              |
| `OIDC_CLIENT_SECRET` † | Required               | The OIDC client secret                          |
| `OIDC_GROUPS_CLAIM`    | `groups`               | What the provider calls the groups attribute    |
| `OIDC_ISSUER_URL`      | Required               | The provider's address                          |
| `OIDC_LOGOUT_URL`      | The login page         | Where logging out leads                         |
| `OIDC_PROVIDER_NAME`   | `OpenID Connect`       | The name on the login button                    |
| `OIDC_SCOPES`          | `email,groups,profile` | In addition to `openid` scope                   |
| `OIDC_USER_GROUP`      | Nobody                 | Users who may only look at the device inventory |

<details>
<summary>Example: Authelia</summary>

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

</details>

#### Password

Set `PASSWORD_AUTH_ENABLED: "true"` and `ADMIN_USERNAME` in `docker-compose.yml`, and `ADMIN_PASSWORD` in `.env`. This creates a single administrator
with password login.

This can be used as a backup to OIDC if your IdP/reverse proxy is down.

### Reverse Proxy

The [full example Compose file](doc/docker-compose-example-full.yml) has the settings for Traefik in Docker, commented out, which are also a guide for
other proxies.

If this application is behind a reverse proxy, set `APP_URL` to its address for LANCensus, and `HOST` so that LANCensus listens for the proxy alone:

- **On the machine itself,** or in a container with `network_mode: host`: `HOST: "127.0.0.1"`.
- **In a Docker container on another Docker network:** it won't be able to reach `127.0.0.1`, so give the two a network with a fixed address:

```sh
docker network create --internal --subnet 172.16.82.0/29 --gateway 172.16.82.1 lancensus-proxy
```

Add that network to the proxy's container, as an `external` one in its Compose file, and keep LANCensus on `network_mode: host`, with
`HOST: "172.16.82.1"`. The proxy then finds it at `http://172.16.82.1:8282`. Traefik needs that address in a label, as it can't work it out:

```yaml
labels:
  traefik.enable: "true"
  traefik.http.routers.lancensus.rule: "Host(`lancensus.example.com`)"
  traefik.http.services.lancensus.loadbalancer.server.url: "http://172.16.82.1:8282"
```

This is no substitute for a [sign-in](#sign-in): other containers, and a device with a route to that subnet, can still reach LANCensus.

## Performance Tuning

The [full example Compose file](doc/docker-compose-example-full.yml) suits a home network on a small machine, such as a Raspberry Pi, and most people
need to change nothing. The short one sets none of these.

| Setting                                     | Default  | When to change it                                   |
|---------------------------------------------|----------|-----------------------------------------------------|
| `memory` and `memswap_limit` of `lancensus` | `256M`   | Assumes about 250 devices                           |
| `GOMEMLIMIT`                                | `200MiB` | Match the limit above, keep it to 80% of `memory`   |
| `random_page_cost`                          | `1.1`    | Set it to `4` if the database is on a spinning disk |
| `effective_cache_size`                      | `192MB`  | If `memory` changes                                 |

A longer `SCAN_INTERVAL` means less work for the network and the disk, and a shorter `DEVICE_UPTIME_RETENTION_DAYS` means a smaller database.

### Recovering Disk Space

PostgreSQL reuses the space of deleted data by itself, so there is normally nothing to do. However, if you have removed many devices at once and want
that space back right away, stop LANCensus and compact the database:

```sh
docker compose stop lancensus
docker compose exec lancensus-db vacuumdb --full --analyze -U lancensus lancensus
docker compose up -d lancensus
```

## Backups

### Export and Import

**Settings > Backup** allows you to download a file with your devices, their names, notes, last IP addresses and other details, and the
device types, owners and rooms. You may use this as a backup, or **Import** puts it back, also on a new system that has scanned already.

#### Automated Export

A script can download the same file, with the viewer [API key](#api-keys) if you use a sign-in:

```sh
curl -fsS -H "Authorization: Bearer YOUR_API_KEY" -o "lancensus-$(date +%F).json" http://127.0.0.1:8282/api/backup
```

Without a sign-in, leave out the `-H` part.

### Database Dump

This holds everything, including uptime and any settings changed in the app:

```sh
docker compose exec -T lancensus-db pg_dump -U lancensus -Fc lancensus > lancensus.dump
```

This puts such a copy back, and **replaces everything** that is in the database, by making it anew:

```sh
docker compose stop lancensus
docker compose exec lancensus-db dropdb -U lancensus lancensus
docker compose exec lancensus-db createdb -U lancensus lancensus
docker compose exec -T lancensus-db pg_restore -U lancensus -d lancensus --single-transaction < lancensus.dump
docker compose start lancensus
```

## Contributing

[CONTRIBUTING.md](CONTRIBUTING.md) covers building, testing and trying out a change, and how releases are made. To report a security problem, see
[SECURITY.md](SECURITY.md).

## Credits

- Inspired by [WatchYourLAN](https://github.com/aceberg/WatchYourLAN) and [LanLens](https://github.com/AlexRosbach/LanLens)
- The icons are from [Lucide](https://lucide.dev)
- The font is [Chivo](https://github.com/Omnibus-Type/Chivo) by Omnibus-Type
- The API page is [Swagger UI](https://github.com/swagger-api/swagger-ui) by SmartBear

## License

[BSD Zero Clause](LICENSE). The software compiled into the program is listed in [THIRD_PARTY_NOTICES.txt](THIRD_PARTY_NOTICES.txt).
