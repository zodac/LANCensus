# Notifications, log and update check

## Notifications

- One HTTP request to the owner's own [Apprise API](https://github.com/caronc/apprise-api) server. The program holds no service credentials.
- Each event has a switch, for all devices together (Decided). The only choice for one device is to mute it, which stops everything about it.

  | Event | Sent when | Default |
  | ----- | --------- | ------- |
  | `new` | A scan finds a MAC that isn't in the list | On |
  | `deleted` | Somebody deletes a device, with who did | On |
  | `offline` | A device that isn't new was last seen `NOTIFY_OFFLINE_HOURS` ago or longer | On |
  | `returned` | A device is online again after an `offline` notification was sent. Otherwise its return isn't news | On |
  | `scanning` | A target begins to fail, or works again. Not when only the reason changes. A restart forgets it, so one that still fails is sent again | On |
  | `ip-changed` | A MAC that is in the list already answers from another IP on the same target. It is never a new device | Off |

- `offline` also needs `OFFLINE_AFTER_MISSED_SCANS` missed scans, even just after an outage of the scanner. "Unknown" sends none. What was sent is
  stored, so a restart neither repeats a notification nor loses the change. A device that goes offline while there is a reason not to tell (unknown,
  muted, or the event or all notifications off) is remembered as skipped, so that a changed setting doesn't bring up old news. So is one that was
  just split off or restored.
- What one scan finds goes in one message for each event, and so do devices that are deleted within a few seconds. A message names at most 10 devices,
  with their IP, MAC and other details. New devices, changed addresses and what is sent as offline or returned are also logged.
- A new device with a randomised MAC has the detail "MAC type: Randomised". The log has `randomisedMac` for each new device.
- **Format:** Markdown, with Apprise's type `info`, `success`, `warning` or `failure`. With `?format=markdown` on Apprise's Discord address this gives
  an embed (Decided): the type is its colour, and each device a field. Apprise shows a field as code, so nothing in one is escaped, and the links are
  above them: to the app, and from each MAC to its device's page (Decided), unless the device was deleted. Names, DNS names and
  vendors are untrusted, so characters that could make a link or mention somebody are replaced.
- Sent outside the scan loop, with a timeout and a few retries. A stopped Apprise never delays a scan.
- **Not sent again once Apprise may have passed it on** (Decided): when it answers 424, as that also means that only one of its services failed, or
  not in time. The other services would otherwise repeat the message. So a service that fails for a moment misses it, and the log says so.
- An `offline` message that certainly reached nobody is sent again after an hour, or at the next start, if the device is still offline (Decided).
  Until then `returned` waits too. Other messages are lost after the last try.
- A test button on the Settings page reports whether Apprise accepted the message. It tries the address and tag as they are on the page,
  also while one is being edited. If it fails, the page only says so, and the log says why (Decided): the reason tells which services the server can
  reach.
- **The address can be changed in the app** (Decided), and is stored in the database, as it is. It must end with `/notify/` and a key, below any path,
  without a query, encoded characters or `..`, and redirects aren't followed (Decided). An administrator, who is anybody without a sign-in, could
  otherwise make the server send requests to its other services. An address that was saved before this rule is still used, but has to be changed with
  the next change of these settings. It can hold a password, so only administrators see it (Decided), and no log line or backup ever has it. Saving it
  empty turns notifications off.

## Log

- **Error and warning:** something that failed or that the owner should fix. What stays wrong is logged once, not at every scan: a failing target when
  it begins, when its reason changes and when it works again, a database that doesn't answer likewise, and too many wrong passwords once.
- **Info:** the start and stop, what a round of scans finds, signing in and out, and everything that a person does in the app, with who did it if
  there is a sign-in. The first round begins only once the app can be reached (Decided). Rounds are logged only if they are the first (`startup`) or
  asked for (`manual`). Each new device is logged as soon as its own name lookup ends (Decided), and the round's end after the last lookup, but the
  next round doesn't wait. An AI agent that connects is logged, but the tools that it uses only for debugging (Decided). A test notification that
  fails is an error.
- **Debug:** what repeats, such as each `scheduled` round (Decided) and each target's scan, and what anybody can cause, such as refused requests. Also
  the groups and claims of somebody who signed in with the provider but is in neither group. Ordinary requests aren't logged.
- No password or secret is ever logged. The notification address is, only at the start and without its password (Decided).

## Update check

Off by default (Decided), as in diurnal, and turned on with `APP_UPDATE_CHECK_ENABLED`, since GitHub then learns the machine's public address and that
it runs LANCensus.

- One anonymous request to GitHub's list of releases at each start, in the background and with a timeout. It is never repeated, so what it found can
  be out of date. A failure is one warning in the log, and nothing is shown.
- The highest version among the newest 30 releases counts, pre-releases included. Tags that aren't a version, such as `readme-assets`, don't.
- The server tells only administrators of a newer version. Without a sign-in, that is everybody.
