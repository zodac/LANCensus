-- An invented home for the README's screenshots, in place of whatever the app has found. Times are relative to now, so that the
-- pictures look the same on any day.
BEGIN;

DELETE FROM device;
DELETE FROM coverage;

-- 80 days of scanning, with an outage of a day and a half
INSERT INTO coverage VALUES
    ('eth0:192.168.1.0/24', now() - interval '80 days', now() - interval '13 days'),
    ('eth0:192.168.1.0/24', now() - interval '11 days 12 hours', now());

-- For the first half of it the scans failed, and then there were none
INSERT INTO failure VALUES ('eth0:192.168.1.0/24', now() - interval '13 days', now() - interval '12 days 6 hours');

CREATE TEMP TABLE demo (name text, device_type text, owner text, room text, known boolean, notes text) ON COMMIT DROP;
INSERT INTO demo VALUES
    ('Router', 'Network', NULL, 'Hallway', true, ''),
    ('Wi-Fi upstairs', 'Network', NULL, 'Landing', true, ''),
    ('NAS', 'Server', NULL, 'Office', true, ''),
    ('Raspberry Pi', 'Server', 'Ben', 'Office', true, ''),
    ('Alice''s laptop', 'Laptop', 'Alice', NULL, true, E'Work laptop, back to the office in June.\nThe docking station has the Ethernet port.'),
    ('Ben''s desktop', 'Desktop', 'Ben', 'Office', true, ''),
    ('Alice''s phone', 'Phone', 'Alice', NULL, true, ''),
    ('Ben''s phone', 'Phone', 'Ben', NULL, true, ''),
    ('Living room TV', 'TV', NULL, 'Living room', true, ''),
    ('Printer', 'Printer', NULL, 'Office', true, ''),
    ('Thermostat', 'Smart home', NULL, 'Hallway', true, ''),
    ('ESP-3F21A9', NULL, NULL, NULL, false, '');

-- habit: when it is on. online: it is on now
CREATE TEMP TABLE demo_mac (device text, mac macaddr, vendor text, dns_name text, ip inet, habit text, online boolean) ON COMMIT DROP;
INSERT INTO demo_mac VALUES
    ('Router', '9c:05:d6:10:20:01', 'Ubiquiti Inc', 'router.lan', '192.168.1.1', 'always', true),
    ('Wi-Fi upstairs', '9c:05:d6:10:20:02', 'Ubiquiti Inc', 'ap-upstairs.lan', '192.168.1.2', 'always', true),
    ('NAS', '00:11:32:44:a1:7e', 'Synology Incorporated', 'nas.lan', '192.168.1.10', 'always', true),
    ('Raspberry Pi', 'dc:a6:32:5b:0c:91', 'Raspberry Pi Trading Ltd', 'pi.lan', '192.168.1.11', 'always', true),
    ('Alice''s laptop', 'f0:18:98:2a:6d:33', 'Apple, Inc.', 'alices-laptop.lan', '192.168.1.42', 'evening', true),
    ('Alice''s laptop', '00:e0:4c:68:01:9f', 'Realtek Semiconductor Corp.', 'alices-laptop.lan', '192.168.1.43', 'workday', false),
    ('Ben''s desktop', '2c:f0:5d:7e:44:10', 'Micro-Star Intl Co., Ltd.', 'bens-desktop.lan', '192.168.1.50', 'evening', false),
    ('Alice''s phone', 'a4:83:e7:91:5c:08', 'Apple, Inc.', 'alices-phone.lan', '192.168.1.60', 'evening', true),
    ('Ben''s phone', '58:cb:52:3d:e2:77', 'Google, Inc.', 'bens-phone.lan', '192.168.1.61', 'evening', false),
    ('Living room TV', '64:1c:ae:0f:b3:52', 'Samsung Electronics Co.,Ltd', 'tv.lan', '192.168.1.70', 'evening', false),
    ('Printer', '3c:2a:f4:88:12:6b', 'Brother Industries, LTD.', 'printer.lan', '192.168.1.80', 'workday', false),
    ('Thermostat', '18:b4:30:c7:55:e4', 'Nest Labs Inc.', 'thermostat.lan', '192.168.1.90', 'always', true),
    ('ESP-3F21A9', '24:6f:28:3f:21:a9', 'Espressif Inc.', 'ESP-3F21A9', '192.168.1.134', 'new', true);

INSERT INTO device (name, device_type_id, owner_id, room_id, known, notes)
SELECT d.name, c.id, o.id, r.id, d.known, d.notes FROM demo d LEFT JOIN device_type c ON c.name = d.device_type LEFT JOIN owner o ON o.name = d.owner
LEFT JOIN room r ON r.name = d.room;

INSERT INTO device_mac (mac, device_id, vendor, dns_name, first_seen, last_seen, tracked_from)
SELECT m.mac, d.id, m.vendor, m.dns_name, t.first_seen, t.first_seen, t.first_seen
FROM demo_mac m JOIN device d ON d.name = m.device
CROSS JOIN LATERAL (SELECT now() - CASE m.habit WHEN 'new' THEN interval '25 minutes' ELSE interval '80 days' END AS first_seen) t;

INSERT INTO presence
SELECT mac, first_seen, NULL FROM device_mac JOIN demo_mac USING (mac) WHERE habit IN ('always', 'new');

-- The habits, a little different each day, up to some hours ago
INSERT INTO presence
SELECT m.mac, t.online_from, t.online_from + t.length
FROM demo_mac m CROSS JOIN generate_series(1, 79) AS ago
CROSS JOIN LATERAL (
    SELECT now() - ago * interval '1 day' - (ago * 7 % 5) * interval '19 minutes' AS online_from,
        CASE m.habit WHEN 'workday' THEN interval '8 hours' ELSE interval '13 hours' END + (ago * 3 % 7) * interval '23 minutes' AS length
) t
WHERE m.habit = 'evening' OR (m.habit = 'workday' AND ago % 7 NOT IN (2, 3));

INSERT INTO presence
SELECT mac, now() - interval '3 hours 10 minutes', NULL FROM demo_mac WHERE habit NOT IN ('always', 'new') AND online;

UPDATE device_mac m SET last_seen = coalesce(p.online_until, now())
FROM (SELECT DISTINCT ON (mac) mac, online_until FROM presence ORDER BY mac, online_from DESC) p WHERE p.mac = m.mac;

INSERT INTO mac_address (mac, target, ip, last_seen, missed)
SELECT m.mac, 'eth0:192.168.1.0/24', d.ip, m.last_seen, CASE WHEN d.online THEN 0 ELSE 3 END FROM device_mac m JOIN demo_mac d USING (mac);

UPDATE notification SET url = 'http://127.0.0.1:8000/notify/lancensus';

COMMIT;
