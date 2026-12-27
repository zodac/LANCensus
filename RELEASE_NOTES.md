## Scanning

- Devices can now be asked for their own name using `mDNS`, if your DNS server doesn't know it (off by default, enable with `ENABLE_MDNS_SCAN_FOR_DEVICE_NAMES`)
- `MDNS_SCAN_DEVICES_AT_ONCE` sets how many device names are looked up at once, using DNS or `mDNS` (default is `8`)

## Device List

- A device without a name is now shown by its DNS name, if it has one, instead of **Unnamed device** (also on the device page)

## Device Page

- Removed the **Edit** button: each field is now edited by clicking on it or the pencil beside it, and saved when you press `Enter` or click elsewhere (`Escape` cancels)
- Labels (type, owner, room), **Known**/**New** and **Notifications** are changed and saved with a click
- The **Delete** button is now a trash can icon, and still asks for confirmation
- The open ports found by a port scan can now be copied as text, such as `22, 80, 443`
- Labels that aren't set are now always shown, so they can be set quickly

## Miscellaneous

- Invisible, broken and misleading characters are removed from text in the UI, API and notifications
- Each new device is logged as soon as its name lookup is done, and before the scan is logged as finished
- The scan time in the log now includes the time taken to look up names
