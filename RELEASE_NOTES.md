## Scanning

- Devices can now be asked for their own name using `mDNS` (off by default, enable with `ENABLE_MDNS_SCAN_FOR_DEVICE_NAMES`)
- Uptime now counts a device as online until the next scan is due, even if it only responded once
- Devices that use a randomised MAC address (common on smartphones and laptops) are now recognised, and mentioned in the notification for a new device

## Device List

- A device without a name is now shown by its DNS name, if it has one, instead of **Unnamed device**
- Added an **Open ports** column, with what the last port scans found (only appears once a device has an open port)
- Three or more neighbouring open ports are shown as a range, such as `8000–8059` (also on the device page)
- New devices with a randomised MAC address are now highlighted
- A new device without a name no longer has a taller row than the others in a narrow window

## Device Page

- A device with a randomised MAC address now has a hint that it may already be listed, and a **Merge with…** button to search for that device and merge them
- Removed the **Edit** button for a device and gave each field the ability to be clicked to edit
- Added an arrow to go back to the device list
- The **Delete** button is now an icon, and still asks for confirmation
- The open ports found by a port scan can now be copied as text, such as `22, 80, 443`
- The result of a port scan is now saved, and shown with the time of the scan
- A running port scan now shows how many ports have been checked
- Labels that aren't set are now always shown, so they can be set quickly

## Settings

- The ports of all online devices can now be scanned at once, with the progress of each device

## Miscellaneous

- Invisible, broken and misleading characters are removed from text in the UI, API and notifications
- Each new device is logged as soon as its name lookup is done, and before the scan is logged as finished
- The scan time in the log now includes the time taken to look up names
