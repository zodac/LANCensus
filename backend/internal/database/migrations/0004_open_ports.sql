-- What the port scans of a device found. A scan only replaces the open ports in its own range, so some can be from an earlier one
-- ports_scanned_at, ports_from, ports_to: when the last one ended, and its range. Null: there was none
ALTER TABLE device
    ADD COLUMN open_ports       integer[]   NOT NULL DEFAULT '{}',
    ADD COLUMN ports_scanned_at timestamptz,
    ADD COLUMN ports_from       integer,
    ADD COLUMN ports_to         integer,
    ADD CHECK ((ports_scanned_at IS NULL) = (ports_from IS NULL) AND (ports_from IS NULL) = (ports_to IS NULL));
