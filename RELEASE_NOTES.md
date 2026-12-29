## Device List

- The table no longer moves down when a device is selected, and the **Merge**, **Delete** and **Clear** options are now in a bar at the bottom of the window
- The MAC address of a new device now only accepts valid characters
- The result of **Scan now** appears sooner

## Miscellaneous

- The sidebar no longer shows a horizontal scrollbar while it opens, closes, or is resized
- The browser tab now has the name of the Labels, Settings or API page

## Keyboard Shortcuts

- The **ESC** key now unselects every device, or empties the search while typing in it
- The **ESC** key now closes the user menu
- The **/** key now goes to the search
- **Shift** and a click now selects every device between two checkboxes
- **CTRL** and a click, or a middle click, on a row now opens the device in a new tab

## Security

- The Apprise address must now end with `/notify/` and a key, such as `http://apprise.example.com:8000/notify/key`
- A failed test notification now only gives its reason in the logs
- Only one backup can now be restored at a time
- At most 5 failed OIDC logins are now logged in a minute
