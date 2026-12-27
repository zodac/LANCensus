## Scanning

- Devices can now be asked for their own name using `mDNS`, if your DNS server doesn't know it (off by default, enable with `ENABLE_MDNS_SCAN_FOR_DEVICE_NAMES`)
- `MDNS_SCAN_DEVICES_AT_ONCE` sets how many device names are looked up at once, using DNS or `mDNS` (default is `8`)
- Uptime now counts each answer as online until the next scan is due, so a device that answered only one scan no longer shows 0%
- Devices that use a randomised MAC address (common on smartphones and laptops) are now recognised, and mentioned in the notification for a new device

## Device List

- A device without a name is now shown by its DNS name, if it has one, instead of **Unnamed device** (also on the device page)
- Added an **Open ports** column, with what the last port scans found (it appears once a device has an open port)
- Three or more neighbouring open ports are shown as a range, such as `8000–8059` (also on the device page)
- An IP address without a DNS name is no longer cut short when other devices have one
- New devices with a randomised MAC address are now highlighted, until they are marked as known
- A new device without a name no longer has a taller row than the others in a narrow window

## Device Page

- A device with a randomised MAC address now has a hint that it may already be listed, and a **Merge with…** button to merge it with that device
- Removed the **Edit** button: each field is now edited by clicking on it or the pencil beside it, and saved when you press `Enter` or click elsewhere (`Escape` cancels)
- Labels (type, owner, room), **Known**/**New** and **Notifications** are changed and saved with a click
- **Known** is now blue instead of green, so that it isn't confused with **Online**
- The **Delete** button is now a trash can icon, and still asks for confirmation
- The open ports found by a port scan can now be copied as text, such as `22, 80, 443`
- The result of a port scan is now saved, and shown with the time of the scan
- A port scan now covers every port (`1` to `65535`) by default, instead of `1` to `1024`
- A long list of open ports is now shown in a box that scrolls
- A running port scan now shows how many ports have been checked
- After a port scan, the ports that opened or closed since the last scan are now shown for a few seconds
- Labels that aren't set are now always shown, so they can be set quickly

## Settings

- The ports of all online devices can now be scanned at once, with the progress of each device

## Miscellaneous

- Invisible, broken and misleading characters are removed from text in the UI, API and notifications
- Each new device is logged as soon as its name lookup is done, and before the scan is logged as finished
- The scan time in the log now includes the time taken to look up names
