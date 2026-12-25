# LANCensus specification

A small self-hosted device inventory for a home network. It scans the network, lets you name and categorise devices and give them owners and rooms,
joins the several MAC addresses of one device, shows uptime, and signs you in through your own OpenID Connect provider, such as Authelia.

This is a new application. It replaces a fork of [WatchYourLAN](https://github.com/aceberg/WatchYourLAN) by aceberg, whose behaviour it keeps where
listed below. During development the fork's code is in `reference/`, which git ignores. **Write everything from scratch:** WatchYourLAN is an
inspiration for behaviour, and none of its code or design is copied. Only the owner's own build scripts are reused. This document is complete without
it.

**Status words:** *Decided* sections are settled with the owner. Points marked **Proposed** are recommendations that can still change.

## Principles

Decided.

- **Minimal.** Anything that doesn't serve the purpose above needs a reason to be there, and so does every dependency.
- **Environment variables configure a clean install, and administrators change settings in the app** (Decided). What the app can change is stored in
  the database: its variables only fill a new instance, and what was saved in the app wins from then on, also after a redeployment. So far these are
  the notifications and the scan interval. Categories, owners and rooms are data, not settings, and work the same way. The other settings are only
  variables, and there is no config file.
- **Go and PostgreSQL.** No other database, no cache, no metrics export.
- **One container**, on the host's network, beside a PostgreSQL container.
- **Works with no internet access.** No CDN, remote fonts or remote icons. Only the [update check](#update-check), which is off, needs it.

| Limit | Value | Prototype |
| ----- | ----- | --------- |
| Program | 15 MB | 11.5 MB |
| Image, unpacked | 25 MB | 20 MB |
| Third-party Go modules | 15 | 9 |

The gate enforces these. They are guidelines: raise one when a feature is worth it. The prototype had a web server, PostgreSQL, OIDC and its own ARP
scan, and found the same devices as `arp-scan`.

**Left out:** agents on other networks, VLAN tags, `nmap`, IPv6 discovery, Home Assistant packaging, merge suggestions, bulk edit, importing from
WatchYourLAN, CSV files, IP history, API tokens, Linux packages, 32-bit builds, selectable themes, translations.

## Technology

| Part | Choice |
| ---- | ------ |
| Web server | `net/http` |
| Database | `jackc/pgx/v5` with plain SQL. Numbered migrations embedded in the program and run at startup. Built with the tag `nopgxregisterdefaulttypes`, which saves 1.4 MB (Decided): so never use `QueryExecModeExec` or `QueryExecModeSimpleProtocol`, which need what it leaves out |
| Sign-in | `coreos/go-oidc` and `golang.org/x/oauth2`. Sign-ins at the same time share one request for the provider's configuration, with `golang.org/x/sync`, which `pgx` needs anyway |
| Cron schedules | `robfig/cron/v3`, only to read them and find the next time. It has no dependencies |
| Logging | `log/slog` |
| Scanner | ARP over a raw `AF_PACKET` socket. Written from the protocol, not from `arp-scan`'s code, which is GPL |
| Frontend | SolidJS 1.9 (the stable Vite plugin doesn't support 2 yet), TypeScript 6 (nor does its linter 7) and Vite, built in the Dockerfile and embedded in the program, with scripts and styles compressed. The build output is never committed |
| Styling | One small stylesheet of our own (see [Interface](#interface)) |
| API page | [Swagger UI](https://github.com/swagger-api/swagger-ui), from its `swagger-ui-dist` package: about 0.5 MB compressed, and only the [API page](#api-page) loads it. It is by far the largest part of the interface, and worth it (Decided) |
| Icons | [Lucide](https://lucide.dev/icons), from its `lucide-static` package: all of them, about 1 MB with their search words, or 0.2 MB as they are kept, compressed. Built in, as the app works with no internet access. The server hands out one at a time from `/icons/`, so a browser fetches only those it draws. The search words load with the category form. GitHub's logo, which Lucide lacks, is from Simple Icons (CC0) |

Go lives in `backend/` (module `github.com/zodac/LANCensus`, program `lancensus`), the UI in `frontend/`.

## Data model

A device is not a MAC address: it has one or more. Times are `timestamptz`, MACs use the `macaddr` type (which makes letter case irrelevant), and
addresses use `inet`. The API and backups write a MAC in small letters. Pages, notifications and the log show it in capitals.

| Table | Columns |
| ----- | ------- |
| `device` | `id`, `name`, `category_id`, `owner_id`, `room_id`, `notes`, `known`, `muted`, `offline_alert` (`sent` or `skipped` while it is offline for long, otherwise `none`), `created_at` |
| `device_mac` | `mac` (primary key), `device_id`, `vendor`, `dns_name`, `first_seen`, `last_seen`, `tracked_from` (when the scans here first saw it) |
| `mac_address` | `mac` and `target` (primary key together), `ip`, `last_seen`, `missed` (successful scans in a row without an answer) |
| `presence` | `mac`, `online_from`, `online_until` (null while online) |
| `coverage` | `target`, `covered_from`, `covered_until` |
| `category` | `id`, `name` (unique), `icon`, `colour` |
| `owner`, `room` | `id`, `name` (unique), `colour` |
| `seeded` | One row, once the settings have filled the database with its first categories, owners and rooms |
| `scanning` | One row: `interval`, as `SCAN_INTERVAL` has it |
| `notification` | One row: `url`, `tag`, `events`, `offline_hours` |
| `session` | `id` (hash of the cookie), `issuer`, `subject`, `display_name`, `role`, `expires_at` |

- **Presence belongs to the MAC**, not the device. A device is online if any of its MACs is, and merging or splitting never rewrites history.
- **Coverage** records when each scan target was being scanned successfully. It is what separates "offline" from "we weren't looking".
- Both are written only on a change, or by moving an end time forward. There is never a row per device per scan.
- `target` is a scan target: an interface and a subnet. A MAC has one address for each target that has seen it, because a router often answers on
  several subnets with the same MAC. The MAC alone still identifies the device.
- Migrations are never edited once released: a change is a new one.
- An owner is a label for a person. It isn't linked to who signs in.
- A room is where a device is. Like an owner it has a name and a colour, but no icon.
- A colour is the name of one of ten presets, or a code such as `#1e90ff`.

## Behaviour

### Scanning

1. One loop scans every target, then waits for the next time of the scan interval. Different interfaces are scanned at the same time, and the targets
   of one interface take turns. Never two rounds at once: a rescan request wakes the loop, or does nothing if a scan is already running.
2. With `IFACES` empty, scan the interface of the default route. Otherwise scan each listed interface's own subnet.
3. `SCANS` adds other subnets on an interface. Where the host has no address in the subnet, requests are sent from `0.0.0.0`, because some devices
   ignore a sender outside their own subnet.
4. **A failed target never makes a device offline.** Its coverage stops, and the UI shows the error and when it began. Its devices keep their state
   for the grace period in 6, and then show as "Unknown" until the target is scanned again.
5. A MAC that answers is online. Update its vendor, its `last_seen`, and its IP for that target. If it answers from several IPs on one target, keep
   the lowest, so that it doesn't flip between scans. Where there is room for one address, show the lowest of those most recently seen.
6. A MAC is offline once `OFFLINE_AFTER_MISSED_SCANS` successful scans in a row of every target that has seen it bring no reply. `online_until` is
   then its `last_seen`, not the time it was noticed.
7. When a gap in coverage is longer than that grace period, close open presence at `last_seen` and start again from the next scan. A restart is
   treated the same way, so a short one changes nothing. With a cron schedule the grace period counts back over the scheduled times, so a
   planned pause, such as a night, is never a gap. A new interval counts from when it is saved, without a restart. Until the round after that ends,
   the longer grace period of the old and the new one counts, so that a shorter interval doesn't take the wait so far for a gap.
8. A new MAC creates a device with `known` false, named from reverse DNS if there is a name, and otherwise with an empty name. Reverse DNS has a
   short timeout and never delays the scan loop. A MAC is looked up when it is new or has another address. Online MACs without a DNS name are also
   looked up again at the first scan that finds a device after a start, and then once a day.
9. The vendor comes from an embedded copy of the IEEE list, refreshed by the monthly update workflow. Subnets larger than a
   `/16` are refused.
10. An interface that is down or has its cable out is a failed target, as a scan on it would hear nothing and make every device look offline.
11. The machine that runs LANCensus never answers its own requests, so each successful scan adds its MAC and address on that interface and subnet.
12. **False answers** fail the target, and nothing of that scan is stored: more than 4 MACs that claim one address, or more MACs than the subnet has
    addresses (at least 16). One device that makes up answers could otherwise fill the memory and the database.
13. A target that is no longer scanned can't keep a device online. A device is "Unknown" only if none of its targets is being scanned.

### Devices

- **List:** name, category, owner, room, IP (a link to `http://<ip>`), MAC, vendor, last seen or online since, uptime of the last day, known,
  online. Refreshes every minute without losing the search, filters, sort or an edit in progress.
- **Search** by any text shown except times, and by DNS name. Every word must match. **Filter** by category, owner, room, target, known and online, in
  any combination. **Sort** by any column, with IPs in numeric order. Empty cells sort last. The browser remembers filters,
  sort and columns.
- **Counts** of total, online, offline and new devices, as the tiles in [Device list](#device-list) describe.
- **Edit** name, category, owner, room, notes, known and muted. Names may hold any character, `/` included.
- **Add** a device by hand from its MAC, with an optional name. It starts as known. A MAC that already exists returns the existing device and changes
  nothing.
- **Delete** one or several, after a confirmation. A deleted device that is seen again returns as new and unknown.
- **Merge:** choose two or more devices and which to keep. Its details win and it takes the others' MACs. Merged MACs stay merged when next seen.
- **Split:** detach a MAC into a new device, with its own presence. A device's only MAC can't be detached.

### Categories, owners and rooms

The interface calls them labels. `CATEGORIES`, `OWNERS` and `ROOMS` fill a new instance with them at its first start (Decided), and do nothing after
that. From then on all of them are added, changed and deleted in the app, and one that was deleted stays away. The database records that it was filled,
so an empty list of categories isn't taken for a new instance. A setting is refused if a restore would refuse it: names have at most 200
characters, and icons 50. Deleting a label leaves its devices without it.

Each has a colour: a preset, or a custom one from a colour wheel with a brightness slider, or as RGB numbers. One made without a colour, such as from
the settings, gets the next preset.

### Uptime

- Percentages for 24 hours and 7, 30 and 90 days: time online, divided by time covered, since the scans here first saw the device. A date in a
  restored backup doesn't count, as a backup has no presence. A device with several MACs is online for the union of their times. Time without
  coverage counts as neither. With no coverage at all, show "no data", not 0%. A figure is rounded away from 0% and 100%, which mean never and
  always.
- The list shows the last 24 hours as one status each. They are whole hours of the clock in `TZ`, without the current one, which is still being
  scanned: at 5:03 the last is from 4:00 to 5:00. An hour is online, partly online if the device was also offline for at least a minute of that
  hour, offline if it was scanned but never answered, and otherwise unknown. Offline means what it does everywhere, so fewer missed scans than
  `OFFLINE_AFTER_MISSED_SCANS` don't show. Sorting counts a partly online hour as half. It comes from the same presence and coverage, so nothing
  more is stored.
- PostgreSQL multiranges (`range_agg`, `*`) work out the online and offline periods in the query, and the percentages are sums of them.
- The device page has a timeline with online, offline and unknown time.
- Presence and coverage older than `PRESENCE_RETENTION_DAYS` are deleted daily. A presence that is still open is kept, and
  coverage that goes on is cut there, as without presence it would count as offline.

### Notifications

- One HTTP request to the owner's own [Apprise API](https://github.com/caronc/apprise-api) server. The program holds no service credentials.
- Each event has a switch, for all devices together (Decided). The only choice for one device is to mute it, which stops everything about it.

  | Event | Sent when | Default |
  | ----- | --------- | ------- |
  | `new` | A scan finds a MAC that isn't in the list | On |
  | `deleted` | Somebody deletes a device, with who did | On |
  | `offline` | A known device was last seen `NOTIFY_OFFLINE_HOURS` ago or longer | On |
  | `returned` | A device is online again after an `offline` notification was sent. Otherwise its return isn't news | On |
  | `scanning` | A target begins to fail, or works again. Not when only the reason changes. A restart forgets it, so one that still fails is sent again | On |
  | `ip-changed` | A MAC that is in the list already answers from another IP on the same target. It is never a new device | Off |

- `offline` also needs `OFFLINE_AFTER_MISSED_SCANS` missed scans, even just after an outage of the scanner. "Unknown" sends none. What was sent is
  stored, so a restart neither repeats a notification nor loses the change. A device that goes offline while there is a reason not to tell (unknown,
  muted, or the event or all notifications off) is remembered as skipped, so that a changed setting doesn't bring up old news. So is one that was
  just split off or restored.
- What one scan finds goes in one message for each event, and so do devices that are deleted within a few seconds. A message names at most 10 devices,
  with their IP, MAC and other details. New devices, changed addresses and what is sent as offline or returned are also logged.
- **Format:** Markdown, with Apprise's type `info`, `success`, `warning` or `failure`. With `?format=markdown` on Apprise's Discord address this gives
  an embed (Decided): the type is its colour, and each device a field. Apprise shows a field as code, so nothing in one is escaped, and the link to
  the app is above them. Names, DNS names and vendors are untrusted, so characters that could make a link or mention somebody are replaced.
- Sent outside the scan loop, with a timeout and a few retries. A stopped Apprise never delays a scan.
- A test button on the Settings page reports whether Apprise accepted the message. It tries the address and tag in the form, without saving them.
- **The address can be changed in the app** (Decided), and is stored in the database, as it is. An administrator can so make the server send a
  message to any address. It can hold a password, so only administrators see it (Decided), and no log line or backup ever has it. Saving it empty
  turns notifications off.

### Network tools

- **Port scan:** TCP connect, from the server, for a range of ports on one device, with a limit on simultaneous connections and a way to stop. Open
  ports are links. It takes a device ID, never an address, and the device's address must be in a subnet that is being scanned, as a restored backup
  can hold any address. So the app can't be used to probe other machines. Stopping the app stops it.
- **Wake-on-LAN:** a magic packet for a device's MAC, broadcast on the interface that last saw it. It also takes a device ID.

### Backup and restore

- **Backup** is one JSON file, exported on the Settings page: categories, owners, rooms, and devices with every detail that a person entered (name,
  category, owner, room, notes, known, muted) and each MAC with its vendor, DNS name, first and last seen, and last IP on each target. A detail that
  becomes editable later, such as the vendor, goes in it too.
- The IPs are there because after a loss, not every device may be back yet. A restored device is "Unknown" until its target is scanned.
- It leaves out presence, coverage, the scan interval and the notification settings. PostgreSQL's own `pg_dump` keeps everything.
- **Restore** works on a system that has scanned already. Devices are matched by MAC, and the backup wins: its details, and which MACs are one
  device. Devices that it doesn't hold stay, and so does whatever a scan saw more recently.
- A backup is checked completely first, and then stored completely or not at all. Restoring it twice changes nothing.
- The file has a format version. A newer one than the program knows is refused. One from before there were rooms leaves them alone, and
  one from before owners and rooms had colours leaves those alone. The alerts that devices had before they could be muted are ignored.

### Log

- **Error and warning:** something that failed or that the owner should fix. What stays wrong is logged once, not at every scan: a failing target when
  it begins, when its reason changes and when it works again, and too many wrong passwords once.
- **Info:** the start with its main settings, and the stop; each round of scans, as `startup`, `scheduled` or `manual`, when it starts and when
  it ends, with how many devices answered (each once), how many were new, how many targets failed and how long it took; the scan targets, at
  first and when they change; new devices, changed addresses and alerts; signing in and out; and everything that a person does in the app:
  adding, editing and deleting devices and labels, merging, splitting, port scans, Wake-on-LAN, backup and restore, the scan interval, the
  notification settings and test notifications. With a sign-in it names who did it. A test that fails is an error.
- **Debug:** each target's scan and how long it took, migrations, notifications sent, deleting old uptime data, and refused requests, which anybody can
  cause. Ordinary requests aren't logged.
- No password, secret or notification address is ever logged.

### Update check

Off by default (Decided), as in diurnal, and turned on with `APP_UPDATE_CHECK_ENABLED`, since GitHub then learns the machine's public address and that
it runs LANCensus.

- One anonymous request to GitHub's list of releases at each start, in the background and with a timeout. It is never repeated, so what it found can
  be out of date. A failure is one warning in the log, and nothing is shown.
- The highest version among the newest 30 releases counts, pre-releases included. Tags that aren't a version, such as `readme-assets`, don't.
- The server tells only administrators of a newer version. Without a sign-in, that is everybody.

### Settings and About pages

- **Settings** has a form for the notifications, with the test; one for the scan interval, as a number with a unit or as a cron schedule, above the
  scan targets with the state of the last scan; and **Export** and **Import** for a backup. It has no explanations, and doesn't name the environment
  variables (Decided). Without an Apprise address the other notification settings are disabled. Each **Save** is disabled until something
  differs from what is saved (Decided). Only an administrator sees this page.
- **About** has the version, and credits with links to WatchYourLAN, Lucide, Chivo and Swagger UI.
- Neither ever shows an address or secret of PostgreSQL or OIDC. The Settings page shows the Apprise address, as it is typed there.

## Interface

The look and layout follow [LanLens](https://github.com/AlexRosbach/LanLens) (Decided), cut down to this app's features. Its device list and device
page are in `reference/docs/ui-reference/`. Those pictures show the style: where they differ from this section, this section wins.

**Take its design, not its code.** LanLens uses React and Tailwind, with 17,000 lines of interface. Ours is SolidJS with a small stylesheet. If any
of its code or images are ever copied into the app, its MIT notice must go with them.

### Layout

- **Sidebar**, on the left: logo and title, a bar showing how many devices are online, then **Devices**, **Labels** (categories, owners and
  rooms), **Settings**, **API** and **About**. The logo and title lead to the devices. The version is at the bottom, with
  GitHub's logo, and leads to the repository. After it, only for administrators, an arrow leads to a newer release, if the
  [update check](#update-check) found one. The sidebar's edge can be dragged, or moved with the
  arrow keys, to make it wider or narrower, and the browser remembers that. On a phone it is hidden behind a menu button.
- **Top bar:** devices online out of the total, a "new" count, **Scan now**, a button for dark or light mode, and the signed-in user with a
  sign-out menu. On a narrow phone **Scan now** is only its icon. A failed scan shows here on every page.
- **Content:** panels with rounded corners and a thin border on a slightly darker page. No shadows or gradients.

### Device list

The home page, from top to bottom:

1. Tiles for total (with how many are unknown, if any), online, offline and new. They follow the search and menus, but not the tabs.
2. A row of controls, which wraps in a narrow window: tabs for all, online, offline and new, of which one is chosen at a time; search; and menus for
   category, owner, room and scan target. Then **Add device**. On a phone the search and menus are hidden until a **Filter** button beside the tabs
   is pressed, which also shows how many of them are in use, and **Add device** is a plus sign on the same line. On a narrow phone **Filter** is
   only its icon.
3. The table. The **device** column holds the category's icon, the name, a "New" badge, the MAC in small monospaced text ("+1" if there are more)
   and the category as a coloured pill. Then owner, room, IP, vendor, status as a pill with a dot, uptime as a bar for each of
   the last 24 hours, and last seen as relative time, with the exact time
   on hover. Clicking a row opens the device, and clicking an IP opens it in the browser.

Dragging a column's header with a mouse moves the column. A menu at the right end of the header, which stays there while the table scrolls, shows,
hides and moves columns, also from the keyboard, and resets them. The device column can't be hidden. Hidden columns are still searched.

"New" means not yet known. Clicking the badge marks the device as known. Ticking rows shows a bar with **Merge** and **Delete**, which
only ever act on ticked rows that the filters show. The table takes the whole width of the window, and scrolls inside its panel where the columns need
more. The columns are as wide as all devices need, also those that the search, menus and tabs hide, so filtering never changes the widths. A phone
has the same columns and menu, and the page itself never scrolls sideways.

### Device page

It opens with a short animation, except where the browser asks for reduced motion.

1. A header panel: icon, name, category, owner, room and status, with small boxes for IP, MAC, last seen or online since, and 30-day uptime.
2. Panels below, all on one page without tabs: **Uptime** (percentages, which choose the period of the timeline below them, and the same
   times as a list), **Addresses** (each MAC with its IP on each target, vendor, DNS name if it has one, first and last seen, and **Split**), **Notes**,
   and **Network tools** (Wake-on-LAN and port scan).
3. **Edit**, in the header, turns the details into fields where they are, without a dialog (Decided): name, category, owner, room, known and
   notifications off in the header, and the notes in their panel. **Edit** and **Delete** become **Save**, in the main button's colour, and **Cancel**.
   A MAC can't be split off meanwhile.
4. **Delete**, next to it, asks without a dialog (Decided): **Edit** and **Delete** become **Confirm**, in the colour of **Delete**, and **Cancel**.
   **Cancel** is exactly where **Delete** was, so that a double click deletes nothing. **Confirm** then returns to the list.

### API page

Swagger UI shows every request of the [API](#api), and sends them from the page, as the user who is signed in and with real effects (Decided). It is a
page of its own, `/swagger-ui`, in a frame inside the app, so that its styles and the app's don't mix. It has the app's dark or light mode and panel
colour. The frame fills the window below the title and scrolls inside. Only administrators have this page.
With a sign-in, a lock marks each request that needs a login. Swagger UI's own dialog for that is left out (Decided): it would ask for the session's
cookie, which no page can set, and the browser sends it anyway.

### Colours and type

The logo's slate and sky replace LanLens's indigo. The theme follows the browser's light or dark setting, until the button in
the top bar switches to the other one (Decided). The browser remembers that. Switching back follows its setting again.

| Use | Dark | Light |
| --- | ---- | ----- |
| Page | `#0f172a` | `#f1f5f9` |
| Panel | `#1e293b` | `#ffffff` |
| Border | `#334155` | `#e2e8f0` |
| Text | `#f1f5f9` | `#0f172a` |
| Quieter text | `#94a3b8` | `#475569` |
| Accent: links, selected item | `#38bdf8` | `#0369a1` |
| Main button | `#38bdf8` with `#0f172a` text | `#0369a1` with white text |
| Online, and what a form did | `#4ade80` | `#166534` |
| New | `#fbbf24` | `#92400e` |
| Partly online, in the bars of the last day | `#fbbf24` | `#c08400` |
| Errors, delete | `#fca5a5` | `#b91c1c` |

- **Proposed:** offline is the quieter text colour, not LanLens's red. A phone or laptop being off is normal at home, so red is kept for problems.
- Pills are rectangles with slightly rounded corners, always one line, and a label too long for that is cut short. Pills use their colour as text on a
  faint tint of it. The presets are readable in both themes. A custom
  colour keeps its hue, and is drawn lighter in the dark theme or darker in the light one as far as reading it needs. Colour is never the
  only sign: every status also has a word.
- The font is Chivo, with Chivo Mono for addresses, so the app looks the same on every device. Every zero has a slash, to tell it from an O.
  Both are built in: all Latin letters in weights 400 to 700, about 85 KB. Other scripts use the system's font. `generate_fonts.sh` makes the
  files, as the ready-made web versions have no slashed zero.
- Everything works from the keyboard with a visible focus outline, and text meets WCAG AA contrast.

### Left out of LanLens's interface

Dashboards, topology map, services directory, DHCP monitor, deep scan, notification list, forms for other settings, archived devices, connect buttons,
and a language switch.

## API

JSON, under `/api`, compressed unless it is short. Errors have a real status code and `{"error": "..."}`. Reads are `GET`; nothing that changes
state is. A misspelt field in a request is an error. So is a body that takes longer than a minute to arrive. The browser does the searching,
filtering, sorting and counting, from the one list of devices.

`backend/internal/web/openapi.json` describes all of it, by hand, for the [API page](#api-page). Change it with the API: the tests compare it with every
route, and with the requests and answers of the other tests.

A port scan answers with a line of JSON for each open port as it is found, then `{"done": true}`. Closing the request stops it.

| Request | Does |
| ------- | ---- |
| `GET /healthz` | 200 if the database answers. No sign-in, no details |
| `GET /api/devices`, `GET /api/devices/{id}` | List; one device with its MACs, uptime and timeline |
| `POST /api/devices` | Add by MAC |
| `PATCH /api/devices/{id}`, `DELETE /api/devices/{id}` | Edit; delete |
| `POST /api/devices/{id}/merge` | Take over the MACs of the device IDs in the body |
| `POST /api/devices/{id}/split` | Detach the MAC in the body |
| `POST /api/devices/{id}/wake`, `POST /api/devices/{id}/port-scan` | Network tools |
| `GET`, `POST /api/categories`; `PATCH`, `DELETE /api/categories/{id}` | The same four exist for `/api/owners` and `/api/rooms` |
| `GET /api/status`, `POST /api/scan` | Version, a newer one (only for administrators), scan interval, targets and last scan; scan now |
| `PATCH /api/scanning` | Change the scan interval |
| `GET`, `PATCH /api/notifications` | The notification settings, with the address; change some of them. Only for administrators |
| `GET /api/backup`, `POST /api/restore` | Download a backup, only for administrators; restore the one in the body, and count the devices added and updated |
| `POST /api/notifications/test` | Send a test, with the address and tag in the body, or the saved ones |
| `GET /api/openapi.json` | The description of the API, with the running version. Only for administrators |
| `GET /auth/login`, `GET /auth/callback`, `POST /auth/logout`, `POST /auth/password`, `GET /api/me` | Sign-in; which ways of signing in are on, who is signed in, and their role |

## Security

1. Everything needs a session except `/healthz`, the login routes, `/api/me` (which says only whether the visitor is signed in) and the interface's own
   files. A route that nobody listed as open is protected. A test walks every route and proves it.
2. OIDC uses the authorisation code flow with PKCE, `state` and `nonce`. A user is identified by issuer and subject, never by email.
   Nothing is specific to one provider, and a real Authelia was tried. There is one provider at a time (Decided), and a second would need only its
   own settings, as sessions already name their issuer.
3. Access comes from groups: `OIDC_USER_GROUP` may view the devices and the About page, and `OIDC_ADMIN_GROUP` may do everything. Viewers have no
   Labels, Settings or API page (Decided), and the server refuses them the notification settings, the backup, and Swagger UI with the description of
   the API. Neither group means no access. Groups are the only way in (Decided), so a provider without them, such as Google, can't be used. They are
   read from the ID token or the user info, in the claim `OIDC_GROUPS_CLAIM`.
4. **It fails closed.** With OIDC enabled and the provider unreachable, nobody new signs in, and it is tried again at each sign-in. A missing OIDC
   setting stops startup. So does an issuer over http, even on this machine (Decided), as its answers could be forged, and an `APP_URL` over http
   (Decided), as others could read the session cookie. The app serves only http, so OIDC needs a reverse proxy or similar in front of it.
5. **A password** can be used instead of OIDC, or beside it: `PASSWORD_AUTH_ENABLED` lets the one administrator in the settings in. Beside OIDC it
   is also the way in when the provider is down, so it works over plain http at the machine's own address too, as the reverse proxy may be down as
   well. After 10 wrong passwords in a minute, everybody waits. Changing the username or password ends its sessions.
6. The login page offers what is enabled. With only OIDC it goes straight to the provider, except after a failure or logging out. With neither
   enabled, everybody who can reach the port is an administrator, and each startup warns of it. Each startup also warns if there is only a password
   and `APP_URL` isn't `https`.
   When a session ends while the app is open, a dialog that can't be dismissed covers it, with a link to log in again.
7. The session cookie is random, `HttpOnly`, `SameSite=Lax`, and `Secure` when `APP_URL` is `https`. Only its hash is stored.
   A session lasts `SESSION_LENGTH`, and a changed group counts from the next sign-in. The provider can't set it, as OpenID Connect has no field
   for it: the expiry of an ID token is about the token.
8. State-changing requests are refused from other origins (`http.CrossOriginProtection`). Without a sign-in, a request whose `Host` is neither an IP
   address, a name that only a local network can have (`nas`, `nas.lan`), nor `APP_URL`'s is refused too, except for `/healthz`. A website could
   otherwise point its own name at the app (DNS rebinding).
9. Every answer, refusals included, has a content security policy that allows only the app's own files, and `Cross-Origin-Resource-Policy`,
   `Referrer-Policy` and `X-Content-Type-Options`. Names, DNS names and vendors are untrusted text. `X-Forwarded-` headers are never read, as anybody
   can send them, and a request's headers have at most about 64 KB. HSTS is left to the reverse proxy, which has the certificate. No page may be in
   a frame but Swagger UI's, in the app itself. That one's policy also allows the pictures inside its style sheet (`data:`).
10. No setting reaches a command line, as the app runs no commands. Every setting is parsed strictly.
11. The image is `FROM scratch`: the program, time zones and certificates. It runs as a non-root user with a read-only filesystem and every capability
    dropped but `NET_RAW`, which the program also needs as a file capability. `no-new-privileges` is on: scanning was tested with it on Docker 29.
12. In `docker-compose.yml` the database is hardened the same way, runs as its own user, with no capabilities, and keeps its data in a named volume.
    The file's format and hardening follow diurnal's.

Accepted risks (Decided), after a review in December 2026:

- `docker-compose.yml` turns on the password sign-in, with a known password until `ADMIN_PASSWORD` is set in `.env`.
- The release pipeline pins GitHub Actions by tag, and the monthly update takes new versions at once.
- Wrong passwords from one machine make everybody wait.
- A session can't be ended by an administrator, and lasts after a change of `OIDC_ADMIN_GROUP` or `OIDC_USER_GROUP`.

## Settings

Startup checks all of them and stops with one clear message that lists everything wrong. Secrets, marked †, also accept a `_FILE` variant naming a
file, and setting both is an error. Unquoted numbers and booleans in a Compose file must work.

| Variable | Purpose | Default |
| -------- | ------- | ------- |
| `DB_HOST`, `DB_PORT`, `DB_NAME`, `DB_USER` | Where PostgreSQL is, with the names diurnal uses. Retried for a minute at startup, then the app exits with an error | `127.0.0.1`, `5432`, `lancensus`, `lancensus` |
| `DB_PASSWORD` † | Its password, which may hold any character | Required |
| `DB_SSL_MODE` | PostgreSQL's `sslmode`. Off by default, as the database is on the same machine | `disable` |
| `HOST`, `PORT` | Listening address. `HOST` is an IP address | `0.0.0.0`, `8282`, for the interface and the API. The app is on the host's network, so a common port like 8080 would often be taken |
| `TZ`, `LOG_LEVEL` | Time zone; `debug`, `info`, `warn` or `error` | `UTC`, `info` |
| `IFACES` | Interfaces to scan, separated by spaces | The default route's |
| `SCANS` | Extra subnets, separated by commas, such as `eth0:192.168.5.0/24` | None |
| `SCAN_INTERVAL` | When to scan: a wait after each scan from `1s` to `24h`, or a cron schedule such as `@hourly`, in the time zone of `TZ`. It only counts for a new instance, or at the first start after an update from 0.8.1 or earlier | `5m` |
| `OFFLINE_AFTER_MISSED_SCANS` | Grace period | `3` |
| `PRESENCE_RETENTION_DAYS` | How long to keep uptime data | `365` |
| `CATEGORIES` | Categories of a new instance, with icons, such as `Phone:smartphone,Laptop:laptop`. The icons are Lucide's, and any other name is drawn as a plain device, with a warning in the log. Each gets the next colour of the set | A short built-in list |
| `OWNERS`, `ROOMS` | Owners and rooms of a new instance, separated by commas | None |
| `APPRISE_URL` † | Full notify address, such as `http://127.0.0.1:8000/notify/lancensus` | None (off). This and the next three only count for a new instance, or at the first start after an update from 0.8 or earlier |
| `APPRISE_TAG` | Which of Apprise's services to use | None (untagged ones) |
| `NOTIFY_EVENTS` | The events of [Notifications](#notifications), separated by commas, or `none` | `new,deleted,offline,returned,scanning` |
| `NOTIFY_OFFLINE_HOURS` | How long a known device is offline before a notification, up to 8760 | `24` |
| `OIDC_ENABLED` | Let people log in with an OpenID Connect provider | `false` |
| `OIDC_ISSUER_URL`, `OIDC_CLIENT_ID`, `OIDC_CLIENT_SECRET` † | The provider's exact issuer, and the client registered there | Required with OIDC |
| `OIDC_USER_GROUP`, `OIDC_ADMIN_GROUP` | Who may view, and who may edit | Admin group required with OIDC |
| `OIDC_GROUPS_CLAIM` | The claim that holds the groups. Dots reach inside another claim, as in Keycloak's `realm_access.roles` | `groups` |
| `OIDC_SCOPES` | Scopes to request. `openid` is always added | `email,groups,profile` |
| `OIDC_PROVIDER_NAME`, `OIDC_LOGOUT_URL` | The provider's name, for the button "Log in with …"; where logging out goes | `OpenID Connect`; the login page |
| `PASSWORD_AUTH_ENABLED` | Let an administrator log in with a password, with or without OIDC | `false` |
| `ADMIN_USERNAME`, `ADMIN_PASSWORD` † | That administrator. The password has at least 12 characters | Required with it |
| `SESSION_LENGTH` | How long a login lasts, from `5m` to `365d`: a number with `m`, `h` or `d` | `7d` |
| `APP_URL` | Public address, for the OIDC callback and links in notifications. Without a sign-in, also the only public name that the app answers to | Required with OIDC, and then `https` |
| `APP_UPDATE_CHECK_ENABLED` | Ask GitHub at each start whether there is a newer version, with the name diurnal uses | `false` |
| `APP_TITLE`, `APP_LOGO`, `APP_FAVICON` | Branding. The images are mounted files of at most 1 MB, read at startup, and not remote addresses. Without a favicon the logo is used for both | Built in |

The OIDC names match diurnal's. The app is on the host's network, so it reaches other containers through `127.0.0.1` and a published port, never by
container name. Document `HOST=127.0.0.1` for use behind a reverse proxy.

## Mistakes not to repeat

Each was found in the old app, and each needs a test here.

| Old behaviour | Covered by |
| ------------- | ---------- |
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

## Build, test and release

Adapt the workflows and scripts in `reference/.github`, which follow the owner's other projects.

- `VERSION` holds the bare next version. An image built by hand takes its version from there too. `RELEASE_NOTES.md` is optional
  text for the top of the next GitHub release, and is emptied after it.
- **Releases:** a push to `main` that changes the app is a release. The gate runs, `THIRD_PARTY_NOTICES.txt` is regenerated, the image is built for
  `amd64` and `arm64`, the commit is tagged, a GitHub release is created, and `VERSION` moves to the next patch. A minor or major release is a hand
  edit of `VERSION`.
- **Before 1.0.0** the GitHub release is a pre-release, and no image is published. From 1.0.0, `zodac/lancensus:<version>` and `latest` go to Docker
  Hub.
- The publish workflow can also be started by hand. It is then a dry run unless told otherwise, and releases nothing.
- **The gate**, `.github/scripts/lint_and_tests.sh`, runs the same locally and on GitHub: workflows, shell, Go tests with the race detector and
  `golangci-lint`, `govulncheck`, frontend types, lint and tests, licence notices, Dockerfile lint, image scan, size limits, Markdown,
  and the image in a real browser on a network without internet access.
- Independent gate steps run at the same time. Tests that need PostgreSQL start a throwaway container.
- The scanner sits behind an interface so that its rules are tested without a network. Its packets are tested for real between network namespaces
  or containers.
- Linter settings come from the `code-quality-config` submodule, except Go's (`backend/.golangci.yml`), which it doesn't have. A monthly workflow
  updates dependencies and the vendor list.
- Needed on GitHub: variables `DOCKERHUB_USERNAME` and `GH_INTEGRATION_APP_CLIENT_ID`, secrets `DOCKERHUB_TOKEN` and `APP_PRIVATE_KEY`, and the GitHub
  App installed on the repository.
- The README's header is `assets/banner.svg`: the logo and the name in Chivo, made by `.github/scripts/generate_banner.sh`. It has its own
  background, so that one file suits light and dark pages.
- **The README's screenshots aren't in git** (Decided). As in the owner's other projects they are files of a release, `readme-assets`, that isn't a
  software release. After each release a workflow takes them again, of the real app with invented devices, and replaces them in place. GitHub's
  "Immutable releases" setting must stay off for that.
- Commit messages are `[Category] message`. Work on `main`, without feature branches.

## Licence

BSD Zero Clause. LANCensus takes ideas and behaviour from WatchYourLAN (MIT) but none of its code, so its notice isn't needed. The README and the
About page credit it, and Lucide (ISC and MIT), Chivo (OFL 1.1) and Swagger UI (Apache 2.0) too. The image carries the licence
texts of everything compiled into the program.

## Build order

In order, each finished and tested before the next. Versions stay at 0.x, as pre-releases, until every step is done.
Finishing a step raises the minor version.

| Step | Contents | Done when |
| ---- | -------- | --------- |
| 1. VLAN trial | A throwaway program that sends ARP requests over a raw socket and reads the replies | **Done.** It found 21 devices on the owner's network, so `arp-scan` isn't needed. Tags worked on a virtual network, but the owner's has none, so VLANs were dropped |
| 2. Foundation | Repository layout, gate, settings, database and migrations, `/healthz`, Dockerfile | The empty app starts in a `scratch` image as non-root, and the gate passes with the size limits |
| 3. Core | Scanner, devices, presence and coverage, API, Apprise, network tools | Everything under Behaviour works through the API, except uptime percentages and branding |
| 4. Interface | Device list, device page, categories, owners, rooms, merge and split, About | It matches the Interface section, and works offline, on a phone, in light and dark. A laptop's Wi-Fi and Ethernet show as one device |
| 5. Backup | Backup and restore of devices, categories, owners and rooms. It replaces an import from WatchYourLAN, which isn't needed | A fresh system that restores a backup gives the same backup again |
| 6. Sign-in | OIDC with any provider that sends groups, roles, a password, a README example of the client | The route test passes, against a fake issuer |
| 7. Uptime | Percentages, timeline, retention, offline notifications | A 30-day figure survives a restart and a scanner outage |
| 8. Finish | Branding settings, README, screenshots, then the owner's review and tuning | The owner calls it 1.0.0. Until then it stays a pre-release |

Without sign-in enabled, firewall the port or keep the app behind the reverse proxy's own sign-in.
