# Interface

## Layout

- **Sidebar**, on the left: logo and title, a bar showing how many devices are online, then **Devices**, **Labels** (device types, owners and
  rooms), **Settings** and **API**. The logo and title lead to the devices. The version is at the bottom, with
  GitHub's logo, and leads to the repository. After it, only for administrators, an arrow leads to a newer release, if the
  [update check](notifications.md#update-check) found one. The sidebar is at first as narrow as it can be
  (Decided). Its edge can be dragged, or moved with the arrow keys, to make it wider. A small arrow at the bottom collapses it to its icons, and
  turns around (Decided): the names are then tooltips, the network is only the count above its bar, and the arrow of a newer release is above
  GitHub's logo. The browser remembers both. On a phone it is hidden behind a menu button instead.
- **Top bar:** devices online out of the total, a "new" count, **Scan now**, a button for dark or light mode, and the signed-in user with a
  sign-out menu. On a narrow phone **Scan now** is only its icon. A failed scan shows below it on every page. So does a server that can't be
  reached, with a countdown to the next try: the refresh of every minute, or 5 seconds later while the app is starting (Decided).
- **Content:** panels with rounded corners and a thin border on a slightly darker page. No shadows or gradients.

## Device list

The home page, from top to bottom:

1. Tiles for total (with how many are unknown, if any), online, offline and new. They follow the search and menus, but not the tabs.
2. A row of controls, which wraps in a narrow window: tabs for all, online, offline and new, of which one is chosen at a time; search; and menus for
   device type, owner, room and scan target. A menu with only one choice beside "All" isn't shown, and filters nothing
   (Decided): the only network, or "No owner" without any owners. Then **Add device**. On a phone the search and menus are hidden until a
   **Filter** button beside the tabs is pressed, which also shows how many of them are in use, and **Add device** is a plus sign on the same
   line. On a narrow phone **Filter** is only its icon.
3. The table. The **device** column holds the device type's icon, the name, a "New" badge and the MAC in small monospaced text ("+1" if there are more).
   Then device type, owner and room as coloured pills (Decided), IP, vendor, status as a pill with a dot, uptime as a bar for each of
   the last 24 hours, and last seen as relative time, with the exact time
   on hover. Clicking a row opens the device, and clicking an IP opens it in the browser.

4. Below it, if there are more than 10 devices: how many a page has (10, 25, 50 or 100, and 25 at first), which ones these are, and buttons for the
   pages before and after (Decided). The browser remembers the size, like the filters, the sorting and the columns. Another search, filter,
   sorting or size starts at the first page. The server still sends every device, as the search, tiles and sorting need them all: pages only
   limit what the browser draws.

Dragging a column's header with a mouse moves the column. A menu at the right end of the header, which stays there while the table scrolls, shows,
hides and moves columns, also from the keyboard, and resets them. The device column can't be hidden. Hidden columns are still searched.

"New" means that nobody has confirmed the device yet. Clicking the badge does, and removes it. Ticking rows shows a bar with **Merge** and
**Delete**, which only ever act on ticked rows that the filters show. These can be on other pages too, which the bar counts. The box in the header
ticks one page. The table takes the whole width of the window. All columns fit from 1280 pixels, for which the vendor is
the first to be cut short, with the whole one on hover (Decided). In a narrower window it scrolls inside its panel. The columns are as wide as
all devices need, also those that are filtered out or on another page, so neither changes the widths. One invisible row does
that, whose cells have the few longest texts of their column. A phone has the same columns and menu, and the page itself never scrolls sideways.

## Device page

It opens with a short animation, except where the browser asks for reduced motion.

1. A header panel: icon, name with status and "New" beside it, and device type, owner and room below it (Decided), with small boxes for IP, MAC,
   vendor, last seen or how long it is online, and 30-day uptime. The vendor is the typed one, with the scanned one small below it (Decided), or
   otherwise each different one of its MACs, or "Unknown". There is no back arrow (Decided): the browser's own and the sidebar do that.
2. Panels below, all on one page without tabs: **Uptime** (percentages, which choose the period of the bars below them. The bars differ in height, but
   their legend only in colour (Decided). Unknown is a gap, and not in the legend (Decided)), **Addresses** (each MAC with its IP on each target, DNS
   name if it has one, first and last seen, and **Split**. Only for a device with several IPs, or several MACs, which could otherwise not be split
   (Decided)), **Network Tools** (**Wake on LAN**, with only its button, and **Port Scan** below it (Decided)), and **Notes** (only if there are any,
   or while editing).
3. **Edit**, in the header, makes the details editable where they are, without a dialog, and the header looks the same and moves nothing (Decided):
   the name and the vendor are typed in their place, and a click on a label opens its menu. A missing label is a grey, dashed "Device type", "Owner"
   or "Room", as no real label is dashed. The status stays, and can't be changed. Beside it, only while editing, a green "Known" turns to "New" and
   back, and **Notifications** is green with a bell, or red with a crossed-out one if the device is muted. That one is left out without
   an Apprise address. No field is selected at first (Decided). The empty vendor field shows the scanned one. **Edit** and **Delete** become
   **Save**, in the main button's colour, and **Cancel**, in the same place. On a phone they are above the name, which can wrap. A MAC can't be
   split off meanwhile.
4. **Delete**, next to it, asks without a dialog (Decided): **Edit** and **Delete** become **Confirm**, in the colour of **Delete**, and **Cancel**.
   **Cancel** is exactly where **Delete** was, so that a double click deletes nothing. **Confirm** then returns to the list.

## API page

Swagger UI shows every request of the [API](api-security.md#api), and sends them from the page, as the user who is signed in and with real effects
(Decided). It is a page of its own, `/swagger-ui`, in a frame inside the app, so that its styles and the app's don't mix. It has the app's dark or
light mode and panel colour, and is hidden until it has them, as it would flash white. Above the requests are only the title and the link to
`openapi.json`, without a description (Decided). The frame fills the window below the title and scrolls inside. Only
administrators have this page. With a sign-in, a lock marks each request that needs a login. Swagger UI's own dialog for that is left out (Decided):
it would ask for the session's cookie, which no page can set, and the browser sends it anyway.

## Settings page

- It has a form for the notifications, with the test; one for the scan interval, as a number with a unit or as a cron schedule, above the
  scan targets with the state of the last scan; **Export** and **Import** for a backup; and, with a sign-in, the API
  key: masked, with **Show**, **Copy** and a red **Regenerate**, which asks first (Decided). It has no explanations, and doesn't name the
  environment variables (Decided). A message that something worked, such as "Saved", fades after 10 seconds, and a failure stays (Decided).
  Without an Apprise address the other notification settings are disabled. Each **Save** is disabled until something differs from what is saved
  (Decided). Only an administrator sees this page.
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
- Everything works from the keyboard with a visible focus outline, and text meets WCAG AA contrast.
