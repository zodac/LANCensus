## Device List

- The table no longer moves down when **Clear filters** appears
- An empty table no longer has a double border below the header
- An active search or filter is now in the URL
- The **Total**, **Online**, **Offline** and **New** tiles can now be clicked to filter the list
- On a phone, a small icon now shows whether a device is online or offline

## Device Page

- Added buttons to copy the IP and MAC address
- The back arrow to the device list now returns to where the list was scrolled

## Miscellaneous

- **Scan now** shows how many devices answered, and how many of them are new
- Tapping something on a phone no longer shows a highlight/overlay
- If Homebox is down, a reverse proxy's error page no longer hides the reason
- The dialog to link an item no longer says "Searching…" after a search failed

## API

- Requests that fail because of something else, such as Homebox, Apprise or the network, now return `424` instead of `502`
