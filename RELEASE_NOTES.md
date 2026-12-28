## New Integration

- A device can now be linked to its item in [Homebox](https://homebox.software), v0.27.0 or later (enable with `INVENTORY_TOOL`, `INVENTORY_URL` and `INVENTORY_API_KEY`)

## Settings

- The notification events are now in a list that is collapsed until you open it

## Miscellaneous

- The **API** link is now at the bottom of the sidebar

## API

- Added `/api/inventory/fields` and `/api/inventory/items`, to choose the fields to show and to search for items
- Added `/api/devices/{id}/inventory`, to read, link, refresh and unlink the item of a device, and to get its photos
- Devices and `/api/status` now have an `inventory` field
