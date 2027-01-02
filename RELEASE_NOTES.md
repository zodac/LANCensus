## MCP Server

- Added an MCP server, so that an AI agent can answer questions about your devices (off by default, set `MCP_ENABLED` to `true` to enable it)
- An agent can find devices, see their details, uptime and labels, and see their Homebox entries and photos
- With the administrator API key, an agent can also open Homebox documents, scan the network, and scan ports
- See [MCP Server](https://github.com/zodac/LANCensus#mcp-server) in the README for how to connect an agent, and what each key allows

## Port Scans

- Only one port scan can now run at a time

## Settings Page

- Added a second API key, **Viewer**, which can read everything a viewer can, and export a backup, but can't change anything
- The existing API key is now called **Administrator**, and continues to work as before
- API keys can now be deleted

## API

- Added `/api/port-scan`, to scan the ports of one device or all online devices in the background, see the progress and result, or stop it
- `/api/api-key` is now `/api/api-keys`, and a key is regenerated or deleted with `/api/api-keys/read-only` or `/api/api-keys/read-write`
