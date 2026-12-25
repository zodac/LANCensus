-- Where notifications go and what they are about. APPRISE_URL, APPRISE_TAG, NOTIFY_EVENTS and NOTIFY_OFFLINE_HOURS only fill it once
CREATE TABLE notification (
    once          boolean PRIMARY KEY DEFAULT true CHECK (once),
    url           text    NOT NULL, -- empty: notifications are off
    tag           text    NOT NULL,
    events        text[]  NOT NULL,
    offline_hours integer NOT NULL CHECK (offline_hours > 0)
);

-- muted: no notification is ever about this device. It replaces alerts, which chose the devices to tell about
ALTER TABLE device ADD COLUMN muted boolean NOT NULL DEFAULT false;

-- What became of the notification that the device is offline. skipped: there was a reason not to send it, so its return isn't told either
ALTER TABLE device ADD COLUMN offline_alert text NOT NULL DEFAULT 'none' CHECK (offline_alert IN ('none', 'skipped', 'sent'));

-- Devices that were offline long before this version aren't news
UPDATE device d SET offline_alert = 'skipped' WHERE NOT EXISTS (
    SELECT FROM device_mac m WHERE m.device_id = d.id AND (m.last_seen > now() - interval '1 day'
        OR EXISTS (SELECT FROM presence p WHERE p.mac = m.mac AND p.online_until IS NULL)));

ALTER TABLE device DROP COLUMN alerts;
ALTER TABLE device DROP COLUMN alerted_offline;
