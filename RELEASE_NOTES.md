- `APP_URL` must start with `https://` if OIDC is enabled, so LANCensus must be behind a reverse proxy or similar. LANCensus otherwise doesn't start.
- Notifications are now set under **Settings > Notifications**. `APPRISE_URL`, `APPRISE_TAG` and the new `NOTIFY_EVENTS` and `NOTIFY_OFFLINE_HOURS` are read
  once, at the first start of this version, and do nothing after that.
- The switch **Notify when it goes offline or returns** of each device is gone. Instead, every known device that is offline for 24 hours is told about,
  unless you tick **Notifications off** for it.
