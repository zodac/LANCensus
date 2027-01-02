## Breaking Changes

Anything using the following APIs will need a change:

- `/api/devices/{id}/port-scan` is removed: start a scan with `POST /api/port-scan` and a `deviceId`, then get its result with `GET /api/port-scan`
- `/api/api-key` is now `/api/api-keys`, and a key is regenerated or deleted with `/api/api-keys/read-only` or `/api/api-keys/read-write`

## MCP Server

- Added an MCP server, so that an AI agent can answer questions about your devices (off by default, set `MCP_ENABLED` to `true` to enable it)
- An agent can find devices, see their details, uptime and labels, and see their Homebox entries and photos
- With the administrator API key, an agent can also open Homebox documents, scan the network, and scan ports
- See [MCP Server](https://github.com/zodac/LANCensus#mcp-server) in the README for how to connect an agent, and what each key allows

## Port Scans

- A port scan now continues when you close the page, and its progress is shown when you open it again
- Only one port scan can now run at a time

## Settings Page

- Added a second API key, **Viewer**, which can read everything a viewer can, and export a backup, but can't change anything
- The existing API key is now called **Administrator**, and continues to work as before
- API keys can now be deleted

## Sidebar

- The sidebar can no longer be resized: it is either open or collapsed
- The sidebar is now only as wide as its contents need, including a longer or shorter `APP_TITLE`

## API

- Added `/api/port-scan`, to scan the ports of one device or all online devices in the background, see the progress and result, or stop it
