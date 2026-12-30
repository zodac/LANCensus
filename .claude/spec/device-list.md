# Device list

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
   "New" badge and the MAC in small monospaced text ("+1" if there are more, and an icon if it is [randomised](device-page.md#randomised-macs)).
   Then device type, owner and room as coloured pills (Decided), IP, with the DNS name above it if there is one, both as links (Decided), vendor,
   status as a pill with a dot, last seen as relative time, with the exact time on hover, and uptime as a bar for each of the last 24 hours. Every
   row is as high, with and without a name or badge. Clicking a row opens the device, and clicking an IP or DNS name opens it in the browser.
   Clicking a device type, owner or room filters the list by it instead (Decided). That replaces what its menu had chosen, and leaves the other
   menus, the search and the tabs. It does nothing if every device has that label, as there is no menu then. A scanned DNS name that ends in
   `.local` comes from mDNS, which the network's DNS doesn't know, so it isn't above the IP, here or on the device's page (Decided). It is still the
   name of an unnamed device, and found by the search. A typed one is always a link.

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

The **Inventory** column (Decided) has the name of each device's [inventory](inventory.md) item, as a link to it in the tool, or "Open in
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
