# Interface

## Layout

- **Sidebar**, on the left: logo and title, a bar showing how many devices are online, then **Devices**, **Labels** (device types, owners and rooms),
  and **Settings**. The logo and title lead to the devices. **API** is at the bottom (Decided), above the version with GitHub's logo, which leads to
  the repository. After it, only for administrators, an arrow leads to a newer release, if the [update check](notifications.md#update-check) found
  one. The sidebar is only as wide as its longest row, and can't be resized (Decided). A long `APP_TITLE` makes it wider, up to 400 pixels or a third
  of the window, and is cut short beyond that. A small tab on its edge, halfway down, collapses it to its icons, and its arrow turns around (Decided):
  the names are then tooltips, the network is only the count above its bar, and the arrow of a newer release is still beside GitHub's logo. Nothing in
  it moves up or down (Decided). Its width changes gradually then (Decided). The browser remembers the width and whether it is collapsed. On a phone
  it is hidden behind a menu button instead, which stays above the open sidebar, beside the logo, to close it again. Its icon turns by a quarter,
  clockwise to open and back to close (Decided), except where the browser asks for reduced motion.
- **Top bar:** devices online out of the total, a "new" count, **Scan now**, a button for dark or light mode, and the signed-in user with a sign-out
  menu, which **Escape** closes. On a narrow phone **Scan now** is only its icon. Beside it, what a scan that was asked for found, such as "30
  devices answered, 1 new", fades after 10 seconds. On a phone it takes the place of the counts meanwhile, so that nothing moves (Decided). A failed
  scan shows below it on every page. So does a server that can't be reached, with a countdown to the next try: the request of every minute, or 5
  seconds later while the app is starting (Decided). It scrolls away with the page (Decided).
- **Moving between pages:** the devices, labels, settings and API open with the animation of a [device's page](device-page.md), but shorter (Decided).
- **The browser's title** is the app's, after the device's name or that of the labels, settings or API page. For the list it has the number of new
  devices instead.
- **On a phone's home screen** the app has its title and its favicon, or the logo without one (Decided). It still opens in the browser. An iPhone takes
  no SVG or ICO, so with only such images of the owner's it draws an icon of its own.
- **Tooltips** are the app's own everywhere, in 15 pixels, as the browser's are small, and missing on a phone and from the keyboard (Decided). They
  show under the mouse and on the keyboard's focus. The link to the repository and the tab that collapses the sidebar have none, and the title only
  while it is cut short or hidden (Decided). Text that is cut short, also in a field or menu or by zooming in, always has one with all of it
  (Decided), which a tap shows too, unless it is on a button, link, menu or field. A field's shows while it has the focus, until somebody types. A
  tap also shows that of a randomised MAC's icon.
- **Scrollbars** are thin, in the app's colours, and only there if something scrolls (Decided). The page's own covers a part of its empty
  edge, so that nothing moves when it appears and no gap is left without it (Decided).
- **Back to top:** a button at the bottom right, once a page is scrolled, scrolls quickly to its top (Decided).
- **Lists to choose a label or filter from** are the app's own (Decided), with each label in its colour and a device type's icon. "All", solid and
  without a colour, and "No …", dashed as a missing label, come first (Decided). They scroll, and work from the keyboard, also by typing the start of
  a name. The few other menus, such as the page size, are the browser's.
- **Content:** panels with rounded corners and a thin border on a slightly darker page. No shadows or gradients.

## Labels page

A panel each for device types, owners and rooms. **Delete** asks in its place, as for a [device](device-page.md), and **Confirm** says on hover how
many devices use the label (Decided). A panel with more than 25 has pages of 25 and a search, by name or by a device type's icon (Decided).

## API page

Swagger UI shows every request of the [API](api-security.md#api), and sends them from the page, as the user who is signed in and with real effects
(Decided). It is a page of its own, `/swagger-ui`, in a frame inside the app, so that its styles and the app's don't mix. It has the app's dark or
light mode and panel colour, and is hidden until it has them and the requests, as it would flash white. It then opens with the animation of the other
pages. Above the requests are only the title and the link to `openapi.json`, without a description (Decided). The frame fills the window below the
title and scrolls inside. Only administrators have this page. With a sign-in, a lock marks each request that needs a login. Swagger UI's own dialog
for that is left out (Decided): it would ask for the session's cookie, which no page can set, and the browser sends it anyway.

## Settings page

- It has the notifications, with the test; the scan interval, as a number with a unit or as a cron schedule, above the scan targets with the state of
  the last scan, whose time is in a box beside the interval (Decided); a port scan of all devices, with its progress and **Stop**, which goes on
  without the page; with `INVENTORY_TOOL`, which [inventory](inventory.md) fields to show; **Export** and **Import** for a backup; and, with a
  sign-in, the two API keys: masked, and joined with an icon each to copy, show or hide, regenerate and delete (Decided). The last two are red, and
  ask with **Confirm** and **Cancel** in place of the icons, with what it means in the line below (Decided). Nothing else is explained than what each
  key can do, and no environment variable is named (Decided). A message that something worked, such as "Saved", fades after 10 seconds, and a failure
  stays (Decided). Without an Apprise address the other notification settings are disabled. Only an administrator sees this page.
- It has no **Save** buttons (Decided): the address, hours, tag and interval are boxes that are [edited in place](device-page.md) as on a device's
  page, and a checkbox or a moved field is saved at once, and undone if that fails. The address's box has all the width that the hours and the tag
  don't need (Decided). The interval's number and unit are saved together, once somebody leaves both (Decided), so that no interval that nobody meant
  starts on the way. The outcome is beside the section's title, where it moves nothing that somebody is about to click.
- The notification events and the inventory's fields can be many, so each list is collapsed until somebody opens it (Decided), with how many are chosen
  beside its title. It opens as the inventory's panel does. The fields scroll in a box of their own once they are higher than 480 pixels, or 60% of a
  low window. At most 500 custom ones are offered.
- It never shows an address or secret of PostgreSQL or OIDC. It shows the Apprise address, as it was typed there.
- There is no About page (Decided): the sidebar has the version and the link to the repository, and the README has the credits.

## Times

Exact times follow the browser's language, but always with 24 hours (Decided).

## Colours and type

The colours are the logo's slate and sky. The theme follows the browser's light or dark setting, until the button in
the top bar switches to the other one (Decided). The browser remembers that. Switching back follows its setting again.
The page fades to the other theme (Decided), except where the browser asks for reduced motion.

`frontend/src/styles/base.css` names every colour, for both themes. Only `swagger-ui.css` has copies of a few.

- **Proposed:** offline is the quieter text colour, not red. A phone or laptop being off is normal at home, so red is kept for problems.
- Pills are rectangles with slightly rounded corners, always one line, and a label too long for that is cut short. Pills use their colour as text on a
  faint tint of it. The presets are readable in both themes. A custom
  colour keeps its hue, and is drawn lighter in the dark theme or darker in the light one as far as reading it needs. Colour is never the
  only sign: every status also has a word.
- The font is Chivo, with Chivo Mono for addresses, so the app looks the same on every device. Every zero has a slash, to tell it from an O.
  Both are built in: all Latin letters in weights 400 to 700, about 85 KB. Other scripts use the system's font. `generate_fonts.sh` makes the
  files, as the ready-made web versions have no slashed zero.
- Everything works from the keyboard with a visible focus outline (what was clicked has none until a key other than Shift and the like), and text
  meets WCAG AA contrast. A tap shows no highlight of the browser's own (Decided).
