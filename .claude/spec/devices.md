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

## Backup and restore

- **Backup** is one JSON file, exported on the Settings page: device types, owners, rooms, and devices with every detail that a person entered (name,
  device type, owner, room, vendor, DNS name, notes, known, muted) and each MAC with its vendor, DNS name, first and last seen, and last IP on each
  target. A detail that becomes editable later goes in it too.
- The IPs are there because after a loss, not every device may be back yet. A restored device is "Unknown" until its target is scanned.
- It leaves out presence, coverage, port scans, the scan interval and the notification settings. PostgreSQL's own `pg_dump` keeps everything.
- **Restore** works on a system that has scanned already. Devices are matched by MAC, and the backup wins: its details, and which MACs are one
  device. Devices that it doesn't hold stay, and so does whatever a scan saw more recently.
- A backup is checked completely first, and then stored completely or not at all. Restoring it twice changes nothing.
- The file has a format version. A newer one than the program knows is refused. So is one before 7, from when device types were called
  categories: that was before the first release, so nothing reads them any more (Decided).
