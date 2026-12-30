# Interface

## Layout

- **Sidebar**, on the left: logo and title, a bar showing how many devices are online, then **Devices**, **Labels** (device types, owners and rooms),
  and **Settings**. The logo and title lead to the devices. **API** is at the bottom (Decided), above the version with GitHub's logo, which leads to
  the repository. After it, only for administrators, an arrow leads to a newer release, if the [update check](notifications.md#update-check) found
  one. The sidebar is at first as narrow as it can be (Decided). Its edge can be dragged, or moved with the arrow keys, to make it wider. A small tab
  on that edge, halfway down, collapses it to its icons, and its arrow turns around (Decided): the names are then tooltips, the network is only the
  count above its bar, and the arrow of a newer release is still beside GitHub's logo. Nothing in it moves up or down (Decided), so a long title is
  cut short. Its width changes gradually (Decided). The browser remembers both. On a phone it is hidden behind a menu button instead, which stays
  above the open sidebar, beside the logo, to close it again. Its icon turns by a quarter, clockwise to open and back to close (Decided), except where
  the browser asks for reduced motion.
- **Top bar:** devices online out of the total, a "new" count, **Scan now**, a button for dark or light mode, and the signed-in user with a sign-out
  menu, which **Escape** closes. On a narrow phone **Scan now** is only its icon. Beside it, what a scan that was asked for found, such as "30
  devices answered, 1 new", fades after 10 seconds. On a phone it takes the place of the counts meanwhile, so that nothing moves (Decided). A failed
  scan shows below it on every page. So does a server that can't be reached, with a countdown to the next try: the request of every minute, or 5
  seconds later while the app is starting (Decided). It scrolls away with the page (Decided).
- **Moving between pages:** the devices, labels, settings and API open with the animation of a [device's page](#device-page), but shorter (Decided).
- **The browser's title** is the app's, after the device's name or that of the labels, settings or API page. For the list it has the number of new
  devices instead.
- **On a phone's home screen** the app has its title and its favicon, or the logo without one (Decided). It still opens in the browser. An iPhone takes
  no SVG or ICO, so with only such images of the owner's it draws an icon of its own.
- **Tooltips** are the app's own everywhere, in 15 pixels, as the browser's are small, and missing on a phone and from the keyboard (Decided). They
  show under the mouse and on the keyboard's focus. Text that is cut short in the list or on a device's page, also in a field or menu, always has
  one with all of it (Decided), which a tap shows too, unless it is on a button, link, menu or field. A field's shows while it has the focus, until
  somebody types. A tap also shows that of a randomised MAC's icon.
- **Scrollbars** are thin, in the app's colours, and only there if something scrolls (Decided). The page's own covers a part of its empty
  edge, so that nothing moves when it appears and no gap is left without it (Decided).
- **Back to top:** a button at the bottom right, once a page is scrolled, scrolls quickly to its top (Decided).
- **Lists to choose a label or filter from** are the app's own (Decided), with each label in its colour and a device type's icon. "All", solid and
  without a colour, and "No …", dashed as a missing label, come first (Decided). They scroll, and work from the keyboard, also by typing the start of
  a name. The few other menus, such as the page size, are the browser's.
- **Content:** panels with rounded corners and a thin border on a slightly darker page. No shadows or gradients.

## Device list

The home page, from top to bottom:

1. Tiles for total (with how many are unknown, if any), online, offline and new. They follow the search and menus, but not the tabs. A click on one
   does the same as the tab, with total as all (Decided).
2. A row of controls, which wraps in a narrow window: tabs for all, online, offline and new, of which one is chosen at a time, and whose background
   slides to the next; search, in the name, MACs, IPs, DNS names and vendor only (Decided); and menus for device type, owner, room and scan target.
   They only offer what some device has, and one with a single choice beside "All" isn't shown, and filters nothing (Decided): the only network, or
   "No owner" if no device has one. Several values can be chosen in each, which shows devices with any of them (Decided). While the search or a menu
   is in use, a yellow **Clear filters** after them empties them all (Decided), but leaves the tab. Then **Add device**. On a phone the search, the
   menus and **Clear filters** are hidden until a **Filter** button beside the tabs is pressed, which also shows how many of them are in use, and
   **Add device** is a plus sign on the same line. On a narrow phone **Filter** is only its icon. **Clear filters** never moves the table when it
   appears (Decided): where it would need another line, **Add device** is a plus sign, or the search and menus always have a line of their own.
3. The table. The **Device Name** column holds the device type's icon, the name (or the DNS name, cut short if it is long, or "Unnamed device"), a
   "New" badge and the MAC in small monospaced text ("+1" if there are more, and an icon if it is [randomised](#randomised-macs)). Then device type,
   owner and room as coloured pills (Decided), IP, with
   the DNS name above it if there is one, both as links (Decided), vendor, status as a pill with a dot, last seen as relative time, with the exact
   time on hover, and uptime as a bar for each of the last 24 hours. Every row is as high, with and without a name or badge. Clicking a row opens the
   device, and clicking an IP or DNS name opens it in the browser. Clicking a device type, owner or room filters the list by it instead (Decided).
   That replaces what its menu had chosen, and leaves the other menus, the search and the tabs. It does nothing if every device has that label, as
   there is no menu then. A scanned DNS name that ends in `.local` comes from mDNS, which the network's DNS doesn't know, so it isn't above the IP,
   here or on the device's page (Decided). It is still the name of an unnamed device, and found by the search. A typed one is always a link.

4. Below it, only if what the filters leave doesn't fit on one page (Decided): how many a page has (10, 25, 50 or 100, and 25 at first), which ones
   these are, and buttons for the pages before and after. Once a page of 50 or 100 has them all, only that size stays, to go back. The browser
   remembers the size, like the filters, the sorting and the columns. Another search, filter, sorting or size starts at the first page. The server
   still sends every device, as the search, tiles and sorting need them all: pages only limit what the browser draws.

The address has the search, the tab and what the menus chose (Decided), such as `/?show=offline&room=2`, so that a view can be bookmarked or shared.
It wins over what the browser remembers. Labels are in it by their ID, and one that no longer exists filters nothing. Filtering adds no step to the
browser's history, and going back in it restores what was filtered then. The sorting, columns and pages aren't in it.

The table's header stays at the top of the window while the page scrolls past the table (Decided).

Dragging a column's header with a mouse moves the column. Dragging the header's right edge, which only shows under the mouse (Decided), or Shift and
an arrow key on it, changes the width, which the browser remembers, and a double click on the edge resets it (Decided). The headers
have no tooltips for this (Decided). A menu at the right end of
the header, which stays there while the table scrolls, shows, hides and moves columns, also from the keyboard, and resets them. The device type,
owner or room column is hidden while no device at all has one, whatever the filters show, unless somebody ticks it there (Decided). The device column
can't be hidden. A hidden IP or vendor is still searched.

The **Open ports** column is hidden in the same way until a [port scan](devices.md#network-tools) finds one on any device (Decided). It has them as
links on one line, which is cut short, "None" if none was open, and nothing if the device was never scanned. Three or more neighbours are joined to a
range without a link, such as "8000–8059", also on the device page (Decided). On hover it shows the first 50 ports or ranges, and how many more there
are (Decided), with the range and time of the last scan. The device page puts more than 50 of them in a box that scrolls, with all of them (Decided).
As a device can have thousands, a cell draws only 20 links and the device page 1000, with the others as text. It sorts by how many there are. While it
shows, long labels and vendors are cut a little shorter in a window of 1280 pixels, so that every column still fits.

The **Inventory** column (Decided) has the name of each device's [inventory](devices.md#inventory) item, as a link to it in the tool, or "Open in
Homebox" if the item was never read, as after a restore. It is hidden in the same way until a device has an item, and isn't in the menu without
`INVENTORY_TOOL`. It is on one line, which is cut short. The search doesn't look in it. With both this and the open ports, labels are cut shorter
still at 1280 pixels.

"New" means that nobody has confirmed the device yet. Clicking the badge does, and removes it. Ticking rows shows a bar with **Merge** and **Delete**,
which only ever act on ticked rows that the filters show. These can be on other pages too, which the bar counts. The box in the header ticks one page.
The bar floats at the bottom of the window, so that it never moves the table. **Escape** unticks everything, unless it closes a dialog or menu, or is
pressed in the search, which it empties. **Shift** and a click on a box does the same to every row from the last box that was clicked, on that page.
**Ctrl** or **Cmd** and a click on a row, or a middle click, opens the device in a new tab, as on a link.
**/** goes to the search, except in a field, dialog or menu. The list has no other shortcuts (Decided).

**Add device** asks for a MAC and a name. The MAC's field only takes its 12 digits, and adds the colons and capitals itself, also to one that is
pasted (Decided). A faint example shows the digits that are still
to be typed, also after the first ones (Decided). **Add** is disabled until it has them all.

The table takes the whole width of the window. No column is wider than its longest text, and the uptime gets all that is left (Decided). All columns
fit from 1280 pixels, for which the vendor is the first to be cut short, with the whole one on hover (Decided). An IP is smaller there, also one
without a DNS name above it. In a narrower window it scrolls inside its panel. The columns are as wide as the longest text of all devices needs, also
of those that are filtered out or on another page. They only change when somebody resizes them, the table is opened again, or the window's size does
(Decided), and not with a page, a filter or a refresh: what got longer meanwhile wraps or is cut short. One invisible row does that, whose cells have
the few widest texts of their column. A phone has the same columns and menu, and the page itself never scrolls sideways. As the
status is out of sight there, a dot before the name shows it (Decided): green, a grey ring, or a dotted one if it is unknown, with the word on a
tap.

## Device page

It opens with a short animation, except where the browser asks for reduced motion.

1. A header panel: icon, name, and on the same line status, "New" or "Known", device type, owner and room (Decided), with small boxes for IP, MAC,
   vendor, last seen or how long it is online, and 30-day uptime. The vendor is the typed one, with the scanned one small below it (Decided), or
   otherwise each different one of its MACs, or "Unknown". Before the icon is an arrow back to the device list (Decided), to where it was scrolled if
   the device was opened from there. A button copies the IP and another the MAC that is shown, and is a tick for 2 seconds (Decided).
2. Panels below, all on one page without tabs: **Uptime** (percentages, which choose the period of the bars below them. The bars differ in height, but
   their legend only in colour (Decided). It has only what the bars show (Decided), and unknown is a gap), **Addresses** (each MAC with its IP on each
   target, DNS name if it has one, first and last seen, and **Split**. Only for a device with several IPs, or several MACs, which could otherwise not
   be split (Decided)), **Network Tools** (**Wake on LAN**, with only its button, and **Port Scan** beside it, or below it in a narrow window
   (Decided). It shows the saved open ports, with the range and time of the last scan), and **Notes** (with "Add notes" if there are none, which a
   viewer doesn't see) and the [inventory](devices.md#inventory), titled with the tool's name (only with `INVENTORY_TOOL`, and for a viewer only if
   the device has an item: its name as a link, when it was read, the chosen fields, the photos, which open in a dialog with arrows, and the documents.
   A click on its title collapses it, which the browser remembers for all devices (Decided), with an animation like the sidebar's (Decided), except
   where the browser asks for reduced motion. A linked device has no **Notes** panel (Decided)). Below
   the boxes in the header is the hint about a [randomised MAC](#randomised-macs), if it has one.
3. There is no edit mode (Decided): each field is edited where it is and saved by itself, without a dialog, and nothing moves meanwhile (Decided). A
   click on the name, vendor or notes, or on the pencil beside them or the IP address (for the DNS name), makes that text a field, on a faint ground
   with a line below. The pencil is then a save icon (Decided). It, **Enter** (but in the notes, where it is another line) or leaving the field saves
   it, and **Escape** doesn't. The focus then returns to the pencil, without a ring until the next key (Decided). Another window or tab doesn't count
   as leaving it. Nothing is sent if nothing was changed. If it can't be saved, the field stays open with what was typed. A click on a label opens its
   list, and what is chosen there is saved. A missing label is always there for who may edit, as a grey, dashed "Device type", "Owner" or "Room"
   (Decided), as no real label is dashed. The blue "Known" (not green, as "Online" beside it is (Decided)) turns to "New" and back, and after the
   labels **Notifications** is green with a bell, or red with a crossed-out one if the device is muted. That one is left out without an Apprise
   address. The status can't be changed. The empty name field shows what the device is called without one. The empty vendor field shows the scanned
   one. So does the one of the DNS name, which is above the IP, or beside the box's label if there is none yet. The boxes are all as high as the one
   with the most lines, and none is kept free, but on a phone, with one on each line, each is only as high as it needs (Decided). A green "Saved"
   beside **Delete** fades after 10 seconds (Decided). A viewer sees none of the pencils or missing labels.
4. **Delete**, a red trash can (Decided), asks without a dialog (Decided): **Confirm**, in the same red, and **Cancel** take its place and that of
   "Saved". **Cancel** covers all of **Delete**, so that a double click deletes nothing. **Confirm** then returns to the list. On a phone they are
   above the name, which can wrap.

## Randomised MACs

- They are explained, and nothing else about the device changes: the vendor stays empty or "Unknown", as "private" there would sound like a maker
  (Decided). It is about the MAC shown, where there are several.
- **While the device is new**, its row in the list has a violet bar at the left edge and a violet icon beside the MAC, whose tooltip has the text,
  also with a tap. In a narrow window with every column, the icon is on the corner of the device type's. The device's page
  has the same text beside a violet bar (Decided).
- **Once it is known**, the bar in the list is gone, and the icon and the text are grey (Decided), as somebody has looked at it. The text is then only
  its first sentence, without the advice to merge (Decided). So it is for a viewer, who can't.
- **Merge with…** beside the text opens a dialog to search and choose the other device, and then which one stays: a known one, unless somebody chooses
  otherwise. It opens the page of the one that stayed. The app suggests no device (Decided), as it can't tell reliably which one it is.
  The device's own name is violet in the title (Decided). The list scrolls, and has pages of 25. Each device has its IP and one MAC, with "+1" if
  there are more, as in the device list.

## Labels page

A panel each for device types, owners and rooms. **Delete** asks in its place, as for a [device](#device-page), and **Confirm** says on hover how
many devices use the label (Decided). A panel with more than 25 has pages of 25 and a search, by name or by a device type's icon (Decided).

## API page

Swagger UI shows every request of the [API](api-security.md#api), and sends them from the page, as the user who is signed in and with real effects
(Decided). It is a page of its own, `/swagger-ui`, in a frame inside the app, so that its styles and the app's don't mix. It has the app's dark or
light mode and panel colour, and is hidden until it has them and the requests, as it would flash white. It then opens with the animation of the other
pages. Above the requests are only the title and the link to `openapi.json`, without a description (Decided). The frame fills the window below the
title and scrolls inside. Only administrators have this page. With a sign-in, a lock marks each request that needs a login. Swagger UI's own dialog
for that is left out (Decided): it would ask for the session's cookie, which no page can set, and the browser sends it anyway.

## Settings page

- It has a form for the notifications, with the test; one for the scan interval, as a number with a unit or as a cron schedule, above the scan targets
  with the state of the last scan; a port scan of all devices, with its progress and **Stop**, which goes on while other pages of the app are open;
  with `INVENTORY_TOOL`, which [inventory](devices.md#inventory) fields to show; **Export** and **Import** for a backup; and, with a sign-in, the API
  key: masked, with **Show**, **Copy** and a red **Regenerate**, which asks first (Decided). It has no explanations, and doesn't name the environment
  variables (Decided). A message that something worked, such as "Saved", fades after 10 seconds, and a failure stays (Decided). Without an Apprise
  address the other notification settings are disabled. Each **Save** is disabled until something differs from what is saved (Decided). Only an
  administrator sees this page.
- The notification events and the inventory's fields can be many, so each list is collapsed until somebody opens it (Decided), with how many are chosen
  beside its title. It opens as the inventory's panel does. The fields scroll in a box of their own once they are higher than 480 pixels, or 60% of a
  low window. At most 500 custom ones are offered.
- It never shows an address or secret of PostgreSQL or OIDC. It shows the Apprise address, as it is typed there.
- There is no About page (Decided): the sidebar has the version and the link to the repository, and the README has the credits.

## Times

Exact times follow the browser's language, but always with 24 hours (Decided).

## Colours and type

The colours are the logo's slate and sky. The theme follows the browser's light or dark setting, until the button in
the top bar switches to the other one (Decided). The browser remembers that. Switching back follows its setting again.
The page fades to the other theme (Decided), except where the browser asks for reduced motion.

| Use | Dark | Light |
| --- | ---- | ----- |
| Page | `#0f172a` | `#f1f5f9` |
| Panel | `#1e293b` | `#ffffff` |
| Border | `#334155` | `#e2e8f0` |
| Text | `#f1f5f9` | `#0f172a` |
| Quieter text | `#94a3b8` | `#475569` |
| Accent: links, selected item | `#38bdf8` | `#0369a1` |
| Main button | `#38bdf8` with `#0f172a` text | `#0369a1` with white text |
| Online, and what a form did | `#4ade80` | `#166534` |
| New | `#fbbf24` | `#92400e` |
| New with a randomised MAC | `#c4b5fd` | `#5b21b6` |
| Partly online, in the bars of the last day | `#fbbf24` | `#c08400` |
| Failed scan, in the bars | `#f87171` | `#dc2626` |
| Errors, delete | `#fca5a5` | `#b91c1c` |

- **Proposed:** offline is the quieter text colour, not red. A phone or laptop being off is normal at home, so red is kept for problems.
- Pills are rectangles with slightly rounded corners, always one line, and a label too long for that is cut short. Pills use their colour as text on a
  faint tint of it. The presets are readable in both themes. A custom
  colour keeps its hue, and is drawn lighter in the dark theme or darker in the light one as far as reading it needs. Colour is never the
  only sign: every status also has a word.
- The font is Chivo, with Chivo Mono for addresses, so the app looks the same on every device. Every zero has a slash, to tell it from an O.
  Both are built in: all Latin letters in weights 400 to 700, about 85 KB. Other scripts use the system's font. `generate_fonts.sh` makes the
  files, as the ready-made web versions have no slashed zero.
- Everything works from the keyboard with a visible focus outline, and text meets WCAG AA contrast. A tap shows no highlight of the browser's own
  (Decided).
