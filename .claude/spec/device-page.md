# Device page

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
   viewer doesn't see) and the [inventory](inventory.md), titled with the tool's name (only with `INVENTORY_TOOL`, and for a viewer only if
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
   beside **Delete**, or for the notes beside their title, fades after 10 seconds (Decided). A viewer sees none of the pencils or missing labels.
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
