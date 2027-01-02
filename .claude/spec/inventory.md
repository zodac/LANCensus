# Inventory

A device can be linked to an item in an inventory tool, whose fields, photos and documents its page then shows. The only tool so far is
[Homebox](https://github.com/sysadminsmedia/homebox), v0.27.0 or later. It was written for v0.27.1, and tried with it.

- **Other tools** (Decided) can be added by contributors, as `CONTRIBUTING.md` describes. Each is a package below `backend/internal/inventory` that
  implements `inventory.Tool`, and only knows how to ask its server. All else is shared: the client, choosing, cleaning and limiting what comes back,
  the storage, the API and the interface, which takes the tool's name from the server. Every tool must pass `inventorytest.Check`.
- **One tool at a time** (Decided), which `INVENTORY_TOOL` names. A link and the chosen fields belong to a tool, so those of another one are kept, but
  count as none until it is set up again. Left out: a choice in the app, plugins that are loaded while it runs, and adapters outside of it.
- **IDs** can be any letters, digits, `-` and `_`, as they become part of an address. A tool can be stricter: Homebox's must be UUIDs.
- **Read only** (Decided). `inventory.Client` sends nothing but `GET`, from one function, and a test fails on anything else. Homebox has no
  read-only keys or roles yet, so the key could also write. That is an [accepted risk](api-security.md#security) for now (Decided). **Move to a
  read-only key once Homebox has them.**
- **Linking** is done by an administrator, who searches the tool from the device's page. The app never links or suggests by itself. Merging keeps the
  link of the device that is kept, and a device that is split off starts without one.
- **Fields:** an administrator chooses them and their order (Decided) in the settings, custom ones included, and everybody sees them. Only these are
  stored. Choosing others forgets the old values at once. Empty ones aren't shown. Homebox doesn't answer with the value of a custom field that is
  a time. The purchase price has the currency of the Homebox collection (`GET /groups`), and is written as the browser's language does, but
  with the short symbol: `$`, not `NZ$` (Decided). The description is always first, on a row of its own (Decided).
- **Notes:** the page of a linked device has no panel for LANCensus's own notes (Decided). They are kept, and are back once it is unlinked or the
  inventory is turned off. So Homebox's notes are among the fields that are shown from the start.
- **Long texts** (Decided): the description and the notes show 255 characters, and everything else 64, with the rest in a tooltip. A photo's title is
  cut where its line ends.
- **Untrusted:** a tool can be taken over, so its texts and IDs are read as types that must be cleaned or checked before use, and the number and size
  of everything is limited.
- **The copy** is kept in the database for 7 days (Decided), with the thumbnails. It is read again when somebody opens the page after that, or with
  **Refresh**, with 6 photos at a time. There is no job for it, so the name in the [list](device-list.md) can be older. If the tool fails,
  the old copy stays, with the reason.
- **Failures** (Decided): users read, with the tool's name, "Homebox is unavailable" if it doesn't answer, or with a 3xx or 4xx, and "Homebox response
  cannot be parsed" for a 5xx or an answer that isn't Homebox's. The log has the request, the status, where a redirect goes and the start of the
  answer. A proxy can redirect to a status page while Homebox is down, so a redirect is never followed. After such a failure, or a 502 to 504, photos
  aren't asked for during a minute, so that a page with many of them asks and logs once. Reading an item always asks, and ends that when it works.
- **Photos** are a gallery, with Homebox's primary photo first (Decided). The original is fetched from Homebox when it is opened, and not kept. Only
  PNG, JPEG, GIF, WebP and BMP are handed on, by what they hold and not by what Homebox calls them. Of others, such as HEIC, only the thumbnail shows,
  and without one they are listed with the documents. Homebox calls photos from before its v0.20 `application/octet-stream`, so the start of those is
  read to know.
- **Documents** are links to the files in Homebox (Decided), whose own sign-in then decides: the browser sends Homebox's cookie, and LANCensus hands
  none on. Homebox shows a PDF and downloads what it doesn't know the type of. Administrators and API keys see their names, but viewers
  don't. An AI agent with the administrator key can [open them](api-security.md#mcp-server) through LANCensus (Decided).
- **Links:** a field whose value is a web address as a whole, or `[text](address)` as in Homebox, is listed under **Links** by its name (Decided),
  beside the photos and documents. Only `http` and `https` are links.
