## Device List

- Updating filtering to allow filters to be cleared, and multiple labels to be filtered at once
- Added ability to resize the device table columns
- Label columns (type, owner, room) will be hidden if no devices have any label set for this type

## Device Page

- Modifying the UI elements on the device **Edit** page
- Set a **DNS name** of your own, in case the scan doesn't pick one up
- The uptime shows failed scans in red, and a gap where there was no scan, instead of treating both the same

## Miscellaneous

- The sidebar can now be collapsed
- Reduced unnecessary data being sent between UI and server
- Apprise notifications now link each MAC address to the device page directly
- Scheduled scans are only logged at `DEBUG` level (the scan at startup and those started by hand are still logged at `INFO`)

## API

- Devices have a modifiable field `dnsName`, and the device uptime has a `failures` field
- `/api/status` tells whether `notifications` are set up
- `/healthz` provides a JSON output in addition to a HTTP status code, for example: `{"status":"OK"}`

## Documentation

- The [docker-compose-example.yml](https://github.com/zodac/LANCensus/blob/main/doc/docker-compose-example.yml) file now keeps the database on an internal network, without a published port (optional)
