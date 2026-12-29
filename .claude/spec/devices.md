# Devices, labels, tools and backup

## Devices

- **List:** name, device type, owner, room, IP and DNS name (links to `http://<ip>` and `http://<name>`), MAC, vendor, last seen or online since,
  uptime of the last day, new, online. Refreshes without losing the search, filters, sort or an edit in progress. A change
  fetches only what it can have changed, and coming back to the browser's tab fetches everything, unless that was less than 10 seconds ago (Decided).
  Each minute the page asks for the status, and for the devices only if a scan has finished. It fetches everything if that was 15 minutes ago, for
  what somebody else changed, but not in a hidden tab, of which only the title shows. Relative times move on each minute without a request (Decided).
- **Search** by name, MAC, IP with its DNS name, and vendor (Decided). Every word must match. **Filter** by device type, owner, room, target, new and
  online, in any combination, and by several values of the first four at once (Decided). **Sort** by any column, with IPs in numeric order. Empty
  cells sort last. The browser remembers filters, sort and columns.
- **Counts** of total, online, offline and new devices, as the tiles in [Device list](interface.md#device-list) describe.
- **Edit** name, device type, owner, room, vendor, DNS name, notes, new and muted. The interface calls a device new until a person turns that off
  (Decided). The database and the API store the opposite, `known`. A typed vendor is shown, searched and sorted by instead of the scanned ones, until
  it is cleared (Decided). So is a typed DNS name (Decided), which must be a host's, as it becomes a link. It creates no record in DNS. Names may
  hold any character, `/` included. Saving a device or label sends only what was changed since the editing began, and nothing at all without a change
  (Decided).
- **Add** a device by hand from its MAC, with an optional name. It doesn't start as new. A MAC that already exists returns the existing device and
  changes nothing.
- **Delete** one or several, after a confirmation. A deleted device that is seen again returns as new.
- **Merge:** choose two or more devices and which to keep. Its details win and it takes the others' MACs. Merged MACs stay merged when next seen.
- **Split:** detach a MAC into a new device, with its own presence. A device's only MAC can't be detached.

## Device types, owners and rooms

The interface calls them labels. `DEVICE_TYPES`, `OWNERS` and `ROOMS` fill a new instance with them at its first start (Decided), and do nothing
after that. From then on all of them are added, changed and deleted in the app, and one that was deleted stays away. The database records that it
was filled, so an empty list of device types isn't taken for a new instance. A setting is refused if a restore would refuse it: names have at most
200 characters, and icons 50. Deleting a label leaves its devices without it.

Each has a colour: a preset, or a custom one from a colour wheel with a brightness slider, or as RGB numbers. One made without a colour, such as from
the settings, gets the next preset.

## Network tools

- **Port scan:** TCP connect, from the server, for a range of ports on one device, with a limit on simultaneous connections and a way to stop. Open
  ports are links, in one line of text with commas, so that they can be copied. It takes a device ID, never an address, and the device's address
  must be in a subnet that is being scanned, as a restored backup can hold any address. So the app can't be used to probe other machines. Stopping
  the app stops it.
- **While it runs**, it shows how many ports the server has checked, such as "12,400 of 65,535 (18%)", and only the percentage in a scan of all
  devices (Decided). A clock or moving dots would go on even if the scan hung. Screen readers aren't told of each change.
- **Its result is saved** (Decided). A finished scan replaces the open ports in its own range and leaves the others (Decided), so these can be older
  than the date shown, which is the last scan's. One that was stopped or cut off saves nothing. Nor does one of a device that isn't online: nothing
  answers there, or another device has the address by now. Merging keeps the result of the device that is kept, and a device that is split off
  starts without one.
- **What changed** since the last scan is shown on the device's page when a scan was saved, such as "Since the last scan: 23 opened; 8080 closed", in
  green, and fades like "Saved" (Decided). It compares only the ports that both scans covered, and says nothing after a first scan or if nothing
  changed. Changes send no notification (Decided).
- **The range** is every port, 1 to 65535, unless somebody types another (Decided). A field takes five digits at most, and a range that is wrong is
  refused when the scan starts (Decided).
- **All devices** can be scanned at once (Decided), from the Settings page. The browser asks for one device after another, and only for those that are
  online, so closing the app's tab ends it. What was scanned until then is saved. There are no automatic port scans (Decided).
- **Wake-on-LAN:** a magic packet for a device's MAC, broadcast on the interface that last saw it. It also takes a device ID.

## Inventory

A device can be linked to an item in an inventory tool, whose fields, photos and documents its page then shows. The only tool so far is
[Homebox](https://github.com/sysadminsmedia/homebox), v0.27.0 or later. It was written for v0.27.1, and tried with it.

- **Other tools** (Decided) can be added by contributors, as `CONTRIBUTING.md` describes. Each is a package below `backend/internal/inventory` that
  implements `inventory.Tool`, and only knows how to ask its server. All else is shared: the client, choosing, cleaning and limiting what comes back,
  the storage, the API and the interface, which takes the tool's name from the server. Every tool must pass `inventorytest.Check`.
- **One tool at a time** (Decided), which `INVENTORY_TOOL` names. A link and the chosen fields belong to a tool, so those of another one are kept, but
  count as none until it is set up again. Left out: a choice in the app, plugins that are loaded while it runs, and adapters outside of it.
- **IDs** can be any letters, digits, `-` and `_`, as they become part of an address. A tool can be stricter: Homebox's must be UUIDs.
- **Read only** (Decided). `inventory.Client` sends nothing but `GET`, from one function, and a test fails on anything else. Homebox has no
  read-only keys or roles yet, so the key could also write. That is an [accepted risk](api-security.md#security) for now (Decided). **Move to a
  read-only key once Homebox has them.**
- **Linking** is done by an administrator, who searches the tool from the device's page. The app never links or suggests by itself. Merging keeps the
  link of the device that is kept, and a device that is split off starts without one.
- **Fields:** an administrator chooses them and their order (Decided) in the settings, custom ones included, and everybody sees them. Only these are
  stored. Choosing others forgets the old values at once. Empty ones aren't shown. Homebox doesn't answer with the value of a custom field that is
  a time. The purchase price has the currency of the Homebox collection (`GET /groups`), and is written as the browser's language does, but
  with the short symbol: `$`, not `NZ$` (Decided). The description is always first, on a row of its own (Decided).
- **Notes:** the page of a linked device has no panel for LANCensus's own notes (Decided). They are kept, and are back once it is unlinked or the
  inventory is turned off. So Homebox's notes are among the fields that are shown from the start.
- **Long texts** (Decided): the description and the notes show 255 characters, and everything else 64, with the rest in a tooltip. A photo's title is
  cut where its line ends.
- **Untrusted:** a tool can be taken over, so its texts and IDs are read as types that must be cleaned or checked before use, and the number and size
  of everything is limited.
- **The copy** is kept in the database for 7 days (Decided), with the thumbnails. It is read again when somebody opens the page after that, or with
  **Refresh**, with 6 photos at a time. There is no job for it, so the name in the [list](interface.md#device-list) can be older. If the tool fails,
  the old copy stays, with the reason.
- **Failures** (Decided): users read, with the tool's name, "Homebox is unavailable" if it doesn't answer, or with a 3xx or 4xx, and "Homebox response
  cannot be parsed" for a 5xx or an answer that isn't Homebox's. The log has the request, the status, where a redirect goes and the start of the
  answer. A proxy can redirect to a status page while Homebox is down, so a redirect is never followed. After such a failure, or a 502 to 504, photos
  aren't asked for during a minute, so that a page with many of them asks and logs once. Reading an item always asks, and ends that when it works.
- **Photos** are a gallery, with Homebox's primary photo first (Decided). The original is fetched from Homebox when it is opened, and not kept. Only
  PNG, JPEG, GIF, WebP and BMP are handed on, by what they hold and not by what Homebox calls them. Of others, such as HEIC, only the thumbnail shows,
  and without one they are listed with the documents. Homebox calls photos from before its v0.20 `application/octet-stream`, so the start of those is
  read to know.
- **Documents** are links to the files in Homebox (Decided), whose own sign-in then decides: the browser sends Homebox's cookie, and LANCensus hands
  none on. Homebox shows a PDF and downloads what it doesn't know the type of. Only administrators see their names.
- **Links:** a field whose value is a web address as a whole, or `[text](address)` as in Homebox, is listed under **Links** by its name (Decided),
  beside the photos and documents. Only `http` and `https` are links.

## Backup and restore

- **Backup** is one JSON file, exported on the Settings page: device types, owners, rooms, and devices with every detail that a person entered (name,
  device type, owner, room, vendor, DNS name, notes, known, muted, its inventory item) and each MAC with its vendor, DNS name, first and last
  seen, and last IP on each target. A detail that becomes editable later goes in it too.
- The IPs are there because after a loss, not every device may be back yet. A restored device is "Unknown" until its target is scanned.
- It leaves out presence, coverage, port scans, the scan interval, the notification settings, the chosen inventory fields and
  the copies of its items. PostgreSQL's own `pg_dump` keeps everything. The README restores it into a
  new database, as `--clean` fails if there is a table that the dump doesn't know, from a later version.
- **Restore** works on a system that has scanned already. Devices are matched by MAC, and the backup wins: its details, and which MACs are one
  device. Devices that it doesn't hold stay, and so does whatever a scan saw more recently.
- A backup is checked completely first, and then stored completely or not at all. Restoring it twice changes nothing.
- Only one restore runs at a time, and another is refused (Decided), as two of the largest files don't fit in the memory.
- The file has a format version. A newer one than the program knows is refused. So is one before 7, from when device types were called
  categories: that was before the first release, so nothing reads them any more (Decided).
