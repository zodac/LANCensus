-- A large home for .github/scripts/benchmark.sh: 250 devices with a year of history, which is about 550,000 rows of presence.
-- The app has made the tables, and one scan, whose target these devices are on. The same numbers each time
SELECT setseed(0.5);

INSERT INTO owner (name, colour) VALUES ('Alice', 'sky'), ('Ben', 'amber'), ('Somebody with a long name', 'green');

INSERT INTO device (name, known, notes, owner_id, device_type_id)
SELECT 'Device ' || n, true, 'Some notes about it',
    (SELECT id FROM owner ORDER BY id OFFSET n % 3 LIMIT 1), (SELECT min(id) + n % count(*) FROM device_type)
FROM generate_series(1, 250) n;

CREATE TEMPORARY TABLE added AS
SELECT ('02:00:00:00:00:' || lpad(to_hex(row_number() OVER (ORDER BY id)), 2, '0'))::macaddr AS mac, id,
    row_number() OVER (ORDER BY id) AS n
FROM device WHERE name LIKE 'Device %';

INSERT INTO device_mac (mac, device_id, vendor, dns_name, first_seen, last_seen, tracked_from)
SELECT mac, id, 'Some Vendor Inc.', 'host' || n || '.lan', now() - interval '365 days', now(), now() - interval '365 days' FROM added;

INSERT INTO mac_address (mac, target, ip, last_seen)
SELECT mac, (SELECT target FROM coverage LIMIT 1), ('10.213.81.' || n)::inet, now() FROM added;

-- Online for one to three hours in every four, and now
INSERT INTO presence (mac, online_from, online_until)
SELECT mac, start + random() * interval '1 hour', start + interval '1 hour' + random() * interval '2 hours'
FROM added, generate_series(now() - interval '365 days', now() - interval '4 hours', interval '4 hours') start;
INSERT INTO presence (mac, online_from) SELECT mac, now() - interval '30 minutes' FROM added;

-- Twice a day the scanner stopped for 10 minutes
INSERT INTO coverage (target, covered_from, covered_until)
SELECT (SELECT target FROM coverage LIMIT 1), start, start + interval '11 hours 50 minutes'
FROM generate_series(now() - interval '365 days', now() - interval '12 hours', interval '12 hours') start;

VACUUM ANALYZE;
CREATE EXTENSION pg_stat_statements;
