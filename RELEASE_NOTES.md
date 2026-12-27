## Device List

- Updating filtering to allow filters to be cleared, and multiple labels to be filtered at once.
- Added ability to resize the device table columns.
- Label columns (type, owner, room) will be hidden if no devices have any label set for this type.

## Device Page

- Set a **DNS name** of your own, which is shown instead of the one that the scan finds.
- Edit a device in place, without the page moving around. Labels are chosen from a list in their own colours.
- The uptime shows failed scans in red, and a gap where there was no scan, instead of treating both the same.

## Everywhere Else

- The sidebar is narrower, and can be collapsed to its icons.
- The app asks the server for much less: saving without a change sends nothing, and an open page only fetches the devices again after a scan.
- In notifications, each MAC address links to its device, if `APP_URL` is set.
- The README explains how to run LANCensus behind a reverse proxy in Docker, such as Traefik.

# What Works Differently

- A new device no longer takes its DNS name as its own name. The DNS name is shown above the IP address instead. Names that devices already have stay.
- Scheduled scans are only logged with `LOG_LEVEL: "DEBUG"`. The scan at startup and those started by hand are still logged at `INFO`.
- Deleting a device type, owner or room asks for confirmation in its place, instead of in a dialog.
- The **About** page is gone. The version is at the bottom of the sidebar, and the credits are in the README.
- The example Compose file now keeps the database on an internal network, without a published port. You don't have to change yours.

# API

- Devices have a `dnsName`, which can be edited, and the uptime has `failures`. An hour in `hours` can also be `failed`.
- `/api/status` tells whether `notifications` are set up, and `/healthz` answers `{"status":"OK"}`.
