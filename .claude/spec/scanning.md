# Scanning, data and uptime

## Data model

A device is not a MAC address: it has one or more. Times are `timestamptz`, MACs use the `macaddr` type (which makes letter case irrelevant), and
addresses use `inet`. The API and backups write a MAC in small letters. Pages, notifications and the log show it in capitals.

| Table | Columns |
| ----- | ------- |
| `device` | `id`, `name`, `device_type_id`, `owner_id`, `room_id`, `vendor_name` (shown instead of its MACs' vendors, or empty), `dns_name` (the same for their DNS names), `notes`, `known`, `muted`, `open_ports`, `ports_scanned_at`, `ports_from` and `ports_to` (the last port scan and its range, or null), `offline_alert` (`sent` or `skipped` while it is offline for long, otherwise `none`), `created_at` |
| `device_mac` | `mac` (primary key), `device_id`, `vendor`, `dns_name`, `first_seen`, `last_seen`, `tracked_from` (when the scans here first saw it) |
| `mac_address` | `mac` and `target` (primary key together), `ip`, `last_seen`, `missed` (successful scans in a row without an answer) |
| `presence` | `mac`, `online_from`, `online_until` (null while online) |
| `coverage` | `target`, `covered_from`, `covered_until` |
| `failure` | `target`, `failed_from`, `failed_until` (the first and the last failed scan in a row) |
| `device_type` | `id`, `name` (unique), `icon`, `colour` |
| `owner`, `room` | `id`, `name` (unique), `colour` |
| `seeded` | One row, once the settings have filled the database with its first device types, owners and rooms |
| `scanning` | One row: `interval`, as `SCAN_INTERVAL` has it |
| `notification` | One row: `url`, `tag`, `events`, `offline_hours` |
| `session` | `id` (hash of the cookie), `issuer`, `subject`, `display_name`, `role`, `expires_at` |
| `api_key` | One row, once a key was made: `value` |

- **Presence belongs to the MAC**, not the device. A device is online if any of its MACs is, and merging or splitting never rewrites history.
- **Coverage** records when each scan target was being scanned successfully. It is what separates "offline" from "we weren't looking".
- **Failure** records when scans of a target failed, so that the bars can tell that from no scan at all (Decided). Nothing else uses it. After a
  start, before the subnets are known, its target is only the interface, or empty for all of them.
- They are written only on a change, or by moving an end time forward. There is never a row per device per scan.
- `target` is a scan target: an interface and a subnet. A MAC has one address for each target that has seen it, because a router often answers on
  several subnets with the same MAC. The MAC alone still identifies the device.
- Migrations are never edited once released: a change is a new one. 1.0.0 began again with one, `0001_schema.sql`, so a database of a version
  before it is refused (Decided).
- An owner is a label for a person. It isn't linked to who signs in.
- A room is where a device is. Like an owner it has a name and a colour, but no icon.
- A colour is the name of one of ten presets, or a code such as `#1e90ff`.

## Scanning

1. One loop scans every target, then waits for the next time of the scan interval. Different interfaces are scanned at the same time, and the targets
   of one interface take turns. Never two rounds at once: a rescan request wakes the loop, or does nothing if a scan is already running.
2. With `NETWORK_INTERFACES_TO_SCAN` empty, scan the interface of the default route. Otherwise scan each listed interface's own subnet.
3. `ADDITIONAL_SUBNETS_TO_SCAN` adds other subnets on an interface. Where the host has no address in the subnet, requests are sent from `0.0.0.0`,
   because some devices ignore a sender outside their own subnet.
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
8. A new MAC creates a device with `known` false and an empty name, which only a person fills (Decided). Its DNS name is kept with the MAC and shown
   beside the IP. Pages and notifications also call the device by it, in full, until a person names it (Decided). It comes from reverse DNS, and if
   that has none, from the device itself by mDNS, only with `ENABLE_MDNS_SCAN_FOR_DEVICE_NAMES` (Decided): the same question goes to its port 5353 and
   to the group `224.0.0.251`, as some devices answer only one of them, and only an answer from its own address counts. Both have a short timeout and
   never delay the scan loop. A found name is refused unless it is a host's, as for a typed one, of at most 200 characters, before it is stored,
   logged or sent (see [Untrusted text](api-security.md#untrusted-text)). An mDNS answer is read up to 9,000 bytes, and at most 20 of one device.
   NetBIOS, SMB, LLMNR, UPnP and listening for DHCP are left out: `scripts/lan_names.py` compares them, and on the owner's network they gave no host
   name that mDNS didn't. A MAC is looked up when it is new or has another address. Once a device is known, a name that was found stays, whatever DNS
   says later (Decided). Online MACs without a DNS name are also looked up again at the
   first scan that finds a device after a start, and then once a day. `MDNS_SCAN_DEVICES_AT_ONCE` limits how many are looked up at once.
9. The vendor comes from an embedded copy of the IEEE list, refreshed by the monthly update workflow, and each scan writes it again.
   A person can give a device another one to show, which no scan touches (Decided). Subnets larger than a
   `/16` are refused.
   A **randomised MAC** is one that a device made up, as phones do for privacy. One bit of it says so (the second digit is 2, 6, A or E), so nothing
   is stored, and the API works it out. Virtual machines and containers have them too. It is scanned like any other, and one that changes is a new
   device, which a person can merge.
10. An interface that is down or has its cable out is a failed target, as a scan on it would hear nothing and make every device look offline.
11. The machine that runs LANCensus never answers its own requests, so each successful scan adds its MAC and address on that interface and subnet.
12. **False answers** fail the target, and nothing of that scan is stored: more than 4 MACs that claim one address, or more MACs than the subnet has
    addresses (at least 16). One device that makes up answers could otherwise fill the memory and the database.
13. Each thing that a scan asks of the database has 30 seconds. If it takes longer, the target has failed, and the next scan tries again. A database
    that hangs without closing the connection would otherwise stop the scans.
14. A target that is no longer scanned can't keep a device online. A device is "Unknown" only if none of its targets is being scanned.

## Uptime

- Percentages for 24 hours and 7, 30 and 90 days: time online, divided by time covered, since the scans here first saw the device. A date in a
  restored backup doesn't count, as a backup has no presence. A device with several MACs is online for the union of their times. Time without
  coverage counts as neither. With no coverage at all, show "no data", not 0%. A figure is rounded away from 0% and 100%, which mean never and
  always.
- **An answer counts as online until the next scan was due** (Decided), as a scan only sees a moment. That is one scan interval, with the time a
  round takes, after the last answer of each online period. Without it a device that answered one scan would show 0%, and each period would be
  about an interval too short. Most monitoring tools count the same. The interval is the current one, also for older history. That of a cron
  schedule is the shortest of its next few, so a planned pause doesn't count. It is an hour at most, and never counts for time without coverage. It
  can reach into the next bar. Only the percentages and the bars of the device page and the list use it: `online_until`, "last seen", the status and
  the notifications don't.
- The list shows the last 24 hours as one status each. They are whole hours of the clock in `TZ`, without the current one, which is still being
  scanned: at 5:03 the last is from 4:00 to 5:00. An hour is online, partly online if the device was also offline for at least a minute of that hour,
  offline if it was scanned but never answered, failed if all that is known is that a scan failed (Decided), and otherwise unknown. Offline means what
  it does everywhere, so fewer missed scans than `OFFLINE_AFTER_MISSED_SCANS` don't show. Sorting counts a partly online hour as half. It comes from
  the same presence and coverage.
- PostgreSQL multiranges (`range_agg`, `*`) work out the online and offline periods in the query, and the percentages are sums of them.
- The device page has the same bars, by the same rules, for the chosen period (Decided). A bar is an hour for 24 hours, 2 hours for 7 days, 6 hours
  for 30 days and a day for 90 days. They follow the browser's clock, and the last one is the current one, up to now.
- The database plans each query with its real values (`plan_cache_mode`, set by the app). One plan for both one device and all of them would read
  the whole history for the list: 250 ms instead of 5 ms, with 250 devices and a year of history.
- Presence, coverage and failures older than `DEVICE_UPTIME_RETENTION_DAYS` are deleted daily. A presence that is still open is kept, and
  coverage that goes on is cut there, as without presence it would count as offline.
