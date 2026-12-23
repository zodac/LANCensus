-- When the scans here first saw the MAC. Uptime counts from then: first_seen can come from a backup, which has no presence
ALTER TABLE device_mac ADD COLUMN tracked_from timestamptz;
UPDATE device_mac m SET tracked_from = (SELECT min(p.online_from) FROM presence p WHERE p.mac = m.mac);

-- alerts: send a notification when the device goes offline or returns. alerted_offline: the last one was that it is offline
ALTER TABLE device ADD COLUMN alerts boolean NOT NULL DEFAULT false;
ALTER TABLE device ADD COLUMN alerted_offline boolean NOT NULL DEFAULT false;
